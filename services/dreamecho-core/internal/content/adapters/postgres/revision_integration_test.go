//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/content/domain"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func insertRevisionSQL(ctx context.Context, f *draftFixture, h content.DraftHead, label, etag, previousTag string, receipt, advance bool) error {
	tx, _ := platform.Session(ctx)
	m := h.Metadata
	op := f.id("operation", label)
	if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.draft_revisions(tenant_id,principal_id,region,package_id,draft_id,revision,operation_id,operation_kind,content_hash,etag,locale)VALUES($1,$2,$3,$4,$5,2,$6,'package.update',$7,$8,$9)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, m.PackageID, m.DraftID, op, m.ContentHash, etag, m.Locale); e != nil {
		return e
	}
	if receipt {
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.draft_update_receipts(tenant_id,principal_id,region,operation_id,operation_kind,idempotency_key,request_fingerprint,package_id,draft_id,previous_revision,previous_content_hash,previous_etag,previous_locale,revision,content_hash,etag,locale,accepted_session_epoch,accepted_authorization_version)VALUES($1,$2,$3,$4,'package.update',$5,$6,$7,$8,1,$9,$10,$11,2,$9,$12,$11,0,1)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, op, "direct_revision_"+label, "sha256:"+strings.Repeat("a", 64), m.PackageID, m.DraftID, m.ContentHash, previousTag, m.Locale, etag); e != nil {
			return e
		}
	}
	if advance {
		_, e := tx.Exec(ctx, `UPDATE dreamecho_content.draft_heads SET head_revision=2,head_operation_id=$5 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND package_id=$4`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, m.PackageID, op)
		return e
	}
	return nil
}

func TestPrivateDraftRevisionDirectSQLCannotForgeETag(t *testing.T) {
	f := newDraftFixture(t)
	c := f.command("forge_base", "en-US")
	f.create(c)
	h := f.head(c.PackageID)
	k, e := f.within(context.Background(), func(ctx context.Context) error {
		return insertRevisionSQL(ctx, f, h, "forged_tag", `"de-draft-`+strings.Repeat("A", 43)+`"`, h.Metadata.ETag, true, true)
	})
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatal("forged but internally consistent ETag committed", k, e)
	}
	if f.head(c.PackageID).Metadata.Revision != 1 {
		t.Fatal("forged ETag advanced head")
	}
}

func (f *draftFixture) head(id string) content.DraftHead {
	f.t.Helper()
	var h content.DraftHead
	f.tx(func(ctx context.Context) error { var e error; h, e = f.service.GetHead(ctx, f.scope, id); return e })
	return h
}
func (f *draftFixture) updateCommand(label, id, tag, title, locale string) content.UpdateCommand {
	var request map[string]any
	json.Unmarshal(f.command(label, locale).RequestJSON, &request)
	request["definition"].(map[string]any)["title"] = title
	raw, _ := json.Marshal(request)
	return content.UpdateCommand{OperationID: f.id("operation", "update_"+label), PackageID: id, IdempotencyKey: "draft_update_original_" + label, IfMatch: tag, RequestJSON: raw, SessionEpoch: 0, AuthorizationVersion: 1}
}
func (f *draftFixture) update(c content.UpdateCommand) content.Update {
	f.t.Helper()
	var u content.Update
	f.tx(func(ctx context.Context) error { var e error; u, e = f.service.Update(ctx, f.scope, c); return e })
	return u
}

func TestPrivateDraftRevisionHeadAndHistoryPreserveOriginalCreate(t *testing.T) {
	f := newDraftFixture(t)
	c := f.command("revision_base", "en-US")
	original := f.create(c)
	h := f.head(c.PackageID)
	if h.Metadata.Revision != 1 || h.HeadOperationID != c.OperationID || !bytes.Equal(h.Snapshot.DefinitionJSON, original.Snapshot.DefinitionJSON) {
		t.Fatal("original revision one not registered")
	}
	u1 := f.updateCommand("two", c.PackageID, h.Metadata.ETag, "Revision two", "ja-JP")
	first := f.update(u1)
	h = f.head(c.PackageID)
	if h.Metadata.Revision != 2 || h.HeadOperationID != u1.OperationID || h.Metadata != first.Receipt.Metadata || first.Receipt.PreviousMetadata.Revision != 1 {
		t.Fatal("head did not advance exact original update")
	}
	u2 := f.updateCommand("three", c.PackageID, h.Metadata.ETag, "Revision three", "ko-KR")
	second := f.update(u2)
	replay := f.update(u1)
	if !replay.Replayed || replay.Receipt != first.Receipt || replay.Snapshot.Metadata.Revision != 2 || f.head(c.PackageID).Metadata.Revision != 3 {
		t.Fatal("stale original update replay used/changed latest head")
	}
	for _, want := range []content.Update{first, second} {
		f.tx(func(ctx context.Context) error {
			got, e := f.service.ReadRevision(ctx, f.scope, c.PackageID, want.Receipt.Metadata.Revision)
			if e == nil && !bytes.Equal(got.DefinitionJSON, want.Snapshot.DefinitionJSON) {
				t.Fatal("historical revision changed")
			}
			return e
		})
	}
	if got := f.create(c); got.Receipt != original.Receipt || !bytes.Equal(got.Snapshot.DefinitionJSON, original.Snapshot.DefinitionJSON) {
		t.Fatal("editing changed original creation receipt")
	}
}

func TestPrivateDraftRevisionConcurrentSameKeyIsOneUpdate(t *testing.T) {
	f := newDraftFixture(t)
	c := f.command("concurrent_base", "en-US")
	f.create(c)
	h := f.head(c.PackageID)
	base := f.updateCommand("same", c.PackageID, h.Metadata.ETag, "Concurrent revision", "en-US")
	type result struct {
		update content.Update
		err    error
	}
	done := make(chan result, 20)
	var wg sync.WaitGroup
	for n := 0; n < 20; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			cmd := base
			cmd.OperationID = f.id("operation", fmt.Sprintf("competitor_%d", n))
			var u content.Update
			k, e := f.within(context.Background(), func(ctx context.Context) error { var e error; u, e = f.service.Update(ctx, f.scope, cmd); return e })
			if e == nil && k != platform.Committed {
				e = fmt.Errorf("commit %s", k)
			}
			done <- result{u, e}
		}(n)
	}
	wg.Wait()
	close(done)
	var receipt *content.UpdateReceipt
	for r := range done {
		if r.err != nil {
			t.Fatal(r.err)
		}
		if receipt == nil {
			v := r.update.Receipt
			receipt = &v
		}
		if r.update.Receipt != *receipt {
			t.Fatal("duplicate original update receipt")
		}
	}
	if f.head(c.PackageID).Metadata.Revision != 2 {
		t.Fatal("same key advanced head repeatedly")
	}
}

func TestPrivateDraftRevisionDifferentKeysHaveOneCASWinner(t *testing.T) {
	f := newDraftFixture(t)
	c := f.command("cas_base", "en-US")
	f.create(c)
	h := f.head(c.PackageID)
	start := make(chan struct{})
	done := make(chan error, 2)
	for n := 0; n < 2; n++ {
		go func(n int) {
			<-start
			cmd := f.updateCommand(fmt.Sprintf("cas_%d", n), c.PackageID, h.Metadata.ETag, fmt.Sprintf("Candidate %d", n), "en-US")
			_, e := f.within(context.Background(), func(ctx context.Context) error { _, e := f.service.Update(ctx, f.scope, cmd); return e })
			done <- e
		}(n)
	}
	close(start)
	winners, conflicts := 0, 0
	for n := 0; n < 2; n++ {
		e := <-done
		if e == nil {
			winners++
		} else if errors.Is(e, content.ErrETagConflict) {
			conflicts++
		} else {
			t.Fatal(e)
		}
	}
	if winners != 1 || conflicts != 1 || f.head(c.PackageID).Metadata.Revision != 2 {
		t.Fatal("CAS lost/duplicated an update", winners, conflicts)
	}
}

func TestPrivateDraftRevisionWrongQueryTargetHasTypedMismatch(t *testing.T) {
	f := newDraftFixture(t)
	c := f.command("target_base", "en-US")
	f.create(c)
	h := f.head(c.PackageID)
	cmd := f.updateCommand("target_update", c.PackageID, h.Metadata.ETag, "Updated private content", "en-US")
	u := f.update(cmd)
	for _, tc := range []struct {
		id, fp string
		want   error
	}{{f.id("package", "other"), u.Receipt.RequestFingerprint, content.ErrUpdateTargetMismatch}, {c.PackageID, "sha256:" + strings.Repeat("a", 64), content.ErrConflict}} {
		_, e := f.within(context.Background(), func(ctx context.Context) error {
			got, e := f.service.InspectUpdate(ctx, f.scope, tc.id, cmd.IdempotencyKey, tc.fp)
			if got.Receipt.OperationID != "" {
				t.Fatal("mismatched query returned foreign original metadata")
			}
			return e
		})
		if !errors.Is(e, tc.want) || !errors.Is(e, content.ErrConflict) {
			t.Fatal("target/fingerprint mismatch not distinguishable", tc.want, e)
		}
	}
}

func TestPrivateDraftRevisionOrphanForgedPredecessorAndHeadAreRejected(t *testing.T) {
	f := newDraftFixture(t)
	c := f.command("constraints_base", "en-US")
	f.create(c)
	h := f.head(c.PackageID)
	next := h.Metadata
	next.Revision = 2
	next.ETag = domain.RevisionETag(next)
	for _, tc := range []struct {
		name, previous   string
		receipt, advance bool
	}{{"missing_receipt", h.Metadata.ETag, false, true}, {"orphan_revision", h.Metadata.ETag, true, false}, {"forged_previous", `"de-draft-` + strings.Repeat("B", 43) + `"`, true, true}} {
		t.Run(tc.name, func(t *testing.T) {
			k, e := f.within(context.Background(), func(ctx context.Context) error {
				return insertRevisionSQL(ctx, f, h, tc.name, next.ETag, tc.previous, tc.receipt, tc.advance)
			})
			if e == nil || k != platform.KnownNotCommitted {
				t.Fatal("invalid revision closure committed", k, e)
			}
			if f.head(c.PackageID).Metadata.Revision != 1 {
				t.Fatal("failed closure advanced head")
			}
		})
	}
	for _, n := range []uint64{3, domain.MaxRevision + 1} {
		k, e := f.within(context.Background(), func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, e := tx.Exec(ctx, `UPDATE dreamecho_content.draft_heads SET head_revision=$5,head_operation_id=$6 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND package_id=$4`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.PackageID, n, f.id("operation", "jump"))
			return e
		})
		if e == nil || k != platform.KnownNotCommitted {
			t.Fatal("skipped/overflowed head accepted", n, k, e)
		}
	}
}

func TestPrivateDraftRevisionChangedOriginalInputsConflictBeforeCAS(t *testing.T) {
	f := newDraftFixture(t)
	c := f.command("changes_base", "en-US")
	f.create(c)
	h := f.head(c.PackageID)
	cmd := f.updateCommand("original", c.PackageID, h.Metadata.ETag, "First update", "en-US")
	u := f.update(cmd)
	another := f.command("other_package", "en-US")
	f.create(another)
	for _, change := range []func(*content.UpdateCommand){func(v *content.UpdateCommand) { v.IfMatch = u.Receipt.Metadata.ETag }, func(v *content.UpdateCommand) { v.PackageID = another.PackageID }, func(v *content.UpdateCommand) {
		v.RequestJSON = bytes.Replace(v.RequestJSON, []byte("First update"), []byte("Changed update"), 1)
	}, func(v *content.UpdateCommand) {
		v.RequestJSON = bytes.Replace(v.RequestJSON, []byte("en-US"), []byte("ja-JP"), 1)
	}} {
		v := cmd
		change(&v)
		k, e := f.within(context.Background(), func(ctx context.Context) error { _, e := f.service.Update(ctx, f.scope, v); return e })
		if !errors.Is(e, content.ErrConflict) || k != platform.KnownNotCommitted {
			t.Fatal("same original identity changed target/body/locale/tag", k, e)
		}
	}
	if f.head(c.PackageID).Metadata.Revision != 2 || f.head(another.PackageID).Metadata.Revision != 1 {
		t.Fatal("original input conflict changed head")
	}
}

func TestPrivateDraftRevisionHistoricalHashErasureKeepsOtherVersionsAndOriginalMeaning(t *testing.T) {
	f := newDraftFixture(t)
	c := f.command("history_base", "en-US")
	original := f.create(c)
	h := f.head(c.PackageID)
	a := f.updateCommand("hash_a", c.PackageID, h.Metadata.ETag, "Shared historical text", "ja-JP")
	ua := f.update(a)
	b := f.updateCommand("hash_b", c.PackageID, ua.Receipt.Metadata.ETag, "Other independent text", "en-US")
	ub := f.update(b)
	again := f.updateCommand("hash_a_again", c.PackageID, ub.Receipt.Metadata.ETag, "Shared historical text", "ko-KR")
	last := f.update(again)
	f.tx(func(ctx context.Context) error {
		_, e := f.service.EraseRevision(ctx, f.scope, content.RevisionErasureCommand{PackageID: c.PackageID, Revision: 2, ErasureID: f.id("erasure", "history_hash")})
		return e
	})
	for _, rev := range []uint64{1, 2, 3, 4} {
		f.tx(func(ctx context.Context) error {
			r, e := f.service.ReadRevision(ctx, f.scope, c.PackageID, rev)
			if e != nil {
				return e
			}
			erased := rev == 2 || rev == 4
			if erased != (r.Availability == "erased") || erased && len(r.DefinitionJSON) != 0 {
				t.Fatal("erasure crossed/missed exact historical hash", rev, r.Availability)
			}
			return nil
		})
	}
	if h = f.head(c.PackageID); h.Metadata != last.Receipt.Metadata || h.Snapshot.Availability != "erased" {
		t.Fatal("erasure changed head metadata or revived body")
	}
	if replay := f.update(a); replay.Receipt != ua.Receipt || replay.Snapshot.Availability != "erased" {
		t.Fatal("old successful update lost its original erased proof")
	}
	blocked := f.updateCommand("resurrection", c.PackageID, last.Receipt.Metadata.ETag, "Shared historical text", "en-GB")
	k, e := f.within(context.Background(), func(ctx context.Context) error { _, e := f.service.Update(ctx, f.scope, blocked); return e })
	if !errors.Is(e, content.ErrSuppressed) || k != platform.KnownNotCommitted {
		t.Fatal("new locale/key revived historical erased hash", k, e)
	}
	f.tx(func(ctx context.Context) error {
		_, e := f.service.EraseSnapshot(ctx, f.scope, content.ErasureCommand{PackageID: c.PackageID, ErasureID: f.id("erasure", "original_only")})
		return e
	})
	if got := f.create(c); got.Receipt != original.Receipt || got.Snapshot.Availability != "erased" {
		t.Fatal("original creation erasure followed edited head")
	}
	f.tx(func(ctx context.Context) error {
		r, e := f.service.ReadRevision(ctx, f.scope, c.PackageID, 3)
		if e == nil && r.Availability != "available" {
			t.Fatal("original erasure changed unrelated revision3")
		}
		return e
	})
}

func TestPrivateDraftRevisionAccountRLSAndPoolReuse(t *testing.T) {
	f := newDraftFixture(t)
	c := f.command("rls_base", "en-US")
	f.create(c)
	u := f.update(f.updateCommand("rls_update", c.PackageID, f.head(c.PackageID).Metadata.ETag, "RLS private text", "en-US"))
	other := content.Scope{TenantID: f.scope.TenantID, PrincipalID: f.id("principal", "foreign"), Region: f.scope.Region}
	for _, s := range []content.Scope{other, {TenantID: f.id("tenant", "foreign"), PrincipalID: other.PrincipalID, Region: other.Region}, {TenantID: f.scope.TenantID, PrincipalID: f.scope.PrincipalID, Region: "foreign-region"}} {
		k, e := f.manager.Within(context.Background(), platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}, func(ctx context.Context) error {
			if h, e := f.service.GetHead(ctx, s, c.PackageID); !errors.Is(e, content.ErrNotFound) || h.Metadata.PackageID != "" {
				t.Fatal("foreign head exposed", h, e)
			}
			if r, e := f.service.ReadRevision(ctx, s, c.PackageID, 2); !errors.Is(e, content.ErrNotFound) || r.Metadata.PackageID != "" {
				t.Fatal("foreign revision exposed", r, e)
			}
			if r, e := f.service.InspectUpdate(ctx, s, c.PackageID, u.Receipt.IdempotencyKey, u.Receipt.RequestFingerprint); !errors.Is(e, content.ErrNotFound) || r.Receipt.OperationID != "" {
				t.Fatal("foreign update receipt exposed", r, e)
			}
			tx, _ := platform.Session(ctx)
			for _, table := range []string{"draft_heads", "draft_revisions", "draft_update_receipts"} {
				var count int
				if e := tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_content."+table).Scan(&count); e != nil {
					return e
				}
				if count != 0 {
					t.Fatal("RLS failed", table, count)
				}
			}
			return nil
		})
		if e != nil || k != platform.Committed {
			t.Fatal(k, e)
		}
	}
	if h := f.head(c.PackageID); h.Metadata != u.Receipt.Metadata {
		t.Fatal("pool retained foreign scope")
	}
}

func TestPrivateDraftRevisionEraseRaceCannotAdmitSuppressedSuccessor(t *testing.T) {
	f := newDraftFixture(t)
	c := f.command("race_base", "en-US")
	f.create(c)
	u := f.update(f.updateCommand("race_two", c.PackageID, f.head(c.PackageID).Metadata.ETag, "Race private text", "en-US"))
	locked := make(chan struct{})
	release := make(chan struct{})
	erased := make(chan error, 1)
	go func() {
		_, e := f.within(context.Background(), func(ctx context.Context) error {
			_, e := f.service.EraseRevision(ctx, f.scope, content.RevisionErasureCommand{PackageID: c.PackageID, Revision: 2, ErasureID: f.id("erasure", "race_revision")})
			if e != nil {
				return e
			}
			close(locked)
			<-release
			return nil
		})
		erased <- e
	}()
	<-locked
	pid := make(chan int, 1)
	done := make(chan error, 1)
	go func() {
		_, e := f.within(context.Background(), func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			var p int
			if e := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&p); e != nil {
				return e
			}
			pid <- p
			_, e := f.service.Update(ctx, f.scope, f.updateCommand("race_new_key", c.PackageID, u.Receipt.Metadata.ETag, "Race private text", "ko-KR"))
			return e
		})
		done <- e
	}()
	backend := <-pid
	waiting := false
	until := time.Now().Add(time.Second)
	for time.Now().Before(until) {
		if e := f.admin.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE pid=$1 AND wait_event='advisory')`, backend).Scan(&waiting); e != nil {
			t.Fatal(e)
		}
		if waiting {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(release)
	if e := <-erased; e != nil {
		t.Fatal(e)
	}
	if e := <-done; !errors.Is(e, content.ErrSuppressed) {
		t.Fatal("erasure admitted a new reference", e)
	}
	if !waiting || f.head(c.PackageID).Metadata.Revision != 2 {
		t.Fatal("erasure race did not preserve original head")
	}
}

func TestPrivateDraftRevisionContextExpiryDuringHeadLockLeavesNoChanges(t *testing.T) {
	f := newDraftFixture(t)
	c := f.command("deadline_base", "en-US")
	f.create(c)
	h := f.head(c.PackageID)
	locker, e := f.admin.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer locker.Rollback(context.Background())
	if _, e = locker.Exec(context.Background(), `SELECT 1 FROM dreamecho_content.draft_heads WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND package_id=$4 FOR UPDATE`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.PackageID); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	k, e := f.within(ctx, func(ctx context.Context) error {
		_, e := f.service.Update(ctx, f.scope, f.updateCommand("deadline_update", c.PackageID, h.Metadata.ETag, "Must roll back", "en-US"))
		return e
	})
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatal("expired head wait became committed/unknown", k, e)
	}
	if e = locker.Rollback(context.Background()); e != nil {
		t.Fatal(e)
	}
	if f.head(c.PackageID).Metadata != h.Metadata {
		t.Fatal("expired request changed head")
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var count int
		e := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_content.draft_update_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&count)
		if e == nil && count != 0 {
			t.Fatal("expired update left a receipt")
		}
		return e
	})
}

func TestPrivateDraftRevisionSchemaHasProtectedTables(t *testing.T) {
	f := newDraftFixture(t)
	for _, name := range []string{"draft_heads", "draft_revisions", "draft_update_receipts"} {
		var protected bool
		err := f.admin.QueryRow(context.Background(), `SELECT coalesce((SELECT relrowsecurity AND relforcerowsecurity FROM pg_class WHERE oid=to_regclass($1)),false)`, "dreamecho_content."+name).Scan(&protected)
		if err != nil || !protected {
			t.Fatalf("revision table %s missing forced RLS: %v", name, err)
		}
	}
}
