//go:build integration

package postgres_test

import (
	"context"
	"dreamecho.local/core/internal/content/adapters/definition"
	content "dreamecho.local/core/internal/content/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPrivatePlaytestProtectedTables(t *testing.T) {
	p, e := pgxpool.New(context.Background(), os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer p.Close()
	for _, n := range []string{"private_playtest_grants", "private_playtest_revocations", "private_playtest_operation_receipts"} {
		var ok bool
		e = p.QueryRow(context.Background(), `SELECT coalesce((SELECT relrowsecurity AND relforcerowsecurity FROM pg_class WHERE oid=to_regclass($1)),false)`, "dreamecho_content."+n).Scan(&ok)
		if e != nil || !ok {
			t.Fatalf("private playtest table %s absent or not forced RLS: %v", n, e)
		}
	}
}

type grantFixture struct {
	*draftFixture
	viewer  content.Scope
	binding content.PlaytestViewerBinding
	source  content.Creation
}

func newGrantFixture(t *testing.T) *grantFixture {
	childName := isolateGrantDatabase(t)
	f := newDraftFixture(t)
	for _, p := range []*pgxpool.Pool{f.admin, f.pool} {
		var actual string
		if e := p.QueryRow(context.Background(), `SELECT current_database()`).Scan(&actual); e != nil || actual != childName {
			t.Fatal("actual Content business connection escaped owned child", actual, childName, e)
		}
	}
	var actualPairs int
	if e := f.admin.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_identity.playtest_pair_assignments`).Scan(&actualPairs); e != nil || actualPairs != 0 {
		t.Fatal("actual Content business child inherited fixture pairs", actualPairs, e)
	}
	t.Logf("actual Content admin and nonowner business connections use isolated child %s; initial pair registry=0", childName)
	g := &grantFixture{draftFixture: f, viewer: content.Scope{TenantID: f.scope.TenantID, PrincipalID: f.id("principal", "playtest_viewer"), Region: f.scope.Region}}
	hash := "sha256:" + strings.Repeat("a", 64)
	login := f.pool.Config().ConnConfig.User
	for _, scope := range []content.Scope{f.scope, g.viewer} {
		k, e := f.manager.Within(context.Background(), platform.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}, func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			if scope == g.viewer {
				if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.principals VALUES($1,$2,$3)`, scope.TenantID, scope.PrincipalID, scope.Region); e != nil {
					return e
				}
			}
			role, member := "AUTHOR", f.id("membership", "author")
			if scope == g.viewer {
				role, member = "PLAYER", f.id("membership", "viewer")
			}
			if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls VALUES($1,$2,$3,0,1,true)`, scope.TenantID, scope.PrincipalID, scope.Region); e != nil {
				return e
			}
			if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships VALUES($1,$2,$3,$4,$5,1,clock_timestamp()+interval '30 minutes')`, scope.TenantID, scope.PrincipalID, scope.Region, member, role); e != nil {
				return e
			}
			_, e := tx.Exec(ctx, `INSERT INTO dreamecho_operations.authority_continuity(tenant_id,principal_id,region,generation,cluster_identity,database_identity,writer_identity,continuity_class,proof_hash,history_scope_hash,dispatch_budget_scope_hash,proof_expires_at,old_writer_fenced,ready)VALUES($1,$2,$3,1,'private-playtest-content-fixture',current_database(),pg_postmaster_start_time()::text,'SAME_AUTHORITY_CONTINUOUS',$4,$4,$4,clock_timestamp()+interval '30 minutes',true,true)`, scope.TenantID, scope.PrincipalID, scope.Region, hash)
			return e
		})
		if e != nil || k != platform.Committed {
			t.Fatal(k, e)
		}
	}
	tx, e := f.admin.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	if _, e = tx.Exec(context.Background(), `SET LOCAL ROLE dreamecho_migration_owner`); e != nil {
		t.Fatal(e)
	}
	_, e = tx.Exec(context.Background(), `INSERT INTO dreamecho_identity.playtest_pair_assignments(tenant_id,region,author_principal_id,viewer_principal_id,author_membership_id,viewer_membership_id,core_login,configuration_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, f.scope.TenantID, f.scope.Region, f.scope.PrincipalID, g.viewer.PrincipalID, f.id("membership", "author"), f.id("membership", "viewer"), login, hash)
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(context.Background()); e != nil {
		t.Fatal(e)
	}
	for _, scope := range []content.Scope{f.scope, g.viewer} {
		g.txScope(scope, func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			role := "AUTHOR"
			if scope == g.viewer {
				role = "PLAYER"
			}
			_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.playtest_participant_witnesses(tenant_id,principal_id,region,author_principal_id,viewer_principal_id,participant_role)VALUES($1,$2,$3,$4,$5,$6)`, scope.TenantID, scope.PrincipalID, scope.Region, f.scope.PrincipalID, g.viewer.PrincipalID, role)
			return e
		})
	}
	g.binding = content.PlaytestViewerBinding{Pairing: content.PlaytestPairingBinding{TenantID: f.scope.TenantID, Region: f.scope.Region, IssuerPrincipalID: f.scope.PrincipalID, ViewerPrincipalID: g.viewer.PrincipalID, PairingConfigurationHash: hash, CoreLogin: login, IssuerMembershipID: f.id("membership", "author"), ViewerMembershipID: f.id("membership", "viewer")}, Issuer: content.PlaytestParticipantWitness{ControlRevision: 1, AuthorizationVersion: 1, AuthorityGeneration: 1}, Viewer: content.PlaytestParticipantWitness{ControlRevision: 1, AuthorizationVersion: 1, AuthorityGeneration: 1}}
	c := f.command("playtest_source", "en-US")
	var request map[string]any
	json.Unmarshal(c.RequestJSON, &request)
	d := request["definition"].(map[string]any)
	a, b := f.id("character", "a"), f.id("character", "b")
	d["characters"] = []any{map[string]any{"characterId": a, "displayName": "Author role A", "publicDescription": "Public A only", "initialKnowledgeSources": []any{}}, map[string]any{"characterId": b, "displayName": "Author role B", "publicDescription": "Public B only", "initialKnowledgeSources": []any{}}}
	d["scenes"] = []any{map[string]any{"sceneId": f.id("scene", "one"), "title": "Actual private scene", "characterIds": []string{a, b}, "decisionPoints": []any{}}}
	d["compatibilityRequirements"].(map[string]any)["requiredCueKinds"] = []string{"scene", "dialogue"}
	c.RequestJSON, _ = json.Marshal(request)
	g.source = f.create(c)
	return g
}
func (g *grantFixture) txScope(scope content.Scope, fn func(context.Context) error) {
	g.t.Helper()
	k, e := g.manager.Within(context.Background(), platform.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}, fn)
	if e != nil || k != platform.Committed {
		g.t.Fatal("playtest UOW", k, e)
	}
}
func (g *grantFixture) command(label string) content.PlaytestGrantCreateCommand {
	raw, _ := json.Marshal(map[string]any{"revision": g.source.Receipt.Metadata.Revision, "contentHash": g.source.Receipt.Metadata.ContentHash, "viewer": "paired_development_player", "validForSeconds": 600})
	return content.PlaytestGrantCreateCommand{OperationID: g.id("operation", "grant_"+label), GrantID: g.id("playtestgrant", label), WorldVersionID: g.id("worldversion", label), PackageID: g.source.Receipt.Metadata.PackageID, IdempotencyKey: "private_playtest_grant_" + label, RequestJSON: raw, Binding: g.binding}
}
func (g *grantFixture) grant(label string) content.PlaytestGrantWrite {
	g.t.Helper()
	c := g.command(label)
	if e := c.Binding.Validate(); e != nil {
		g.t.Fatal("binding", e, c.Binding)
	}
	if _, e := g.service.DecodePlaytestGrantCreate(c.PackageID, c.RequestJSON); e != nil {
		g.t.Fatal("create decode", e)
	}
	var w content.PlaytestGrantWrite
	g.tx(func(ctx context.Context) error {
		var e error
		w, e = g.service.CreatePlaytestGrant(ctx, g.scope, c)
		return e
	})
	return w
}

func TestPrivatePlaytestGrantOriginalRevocationAndOpaqueProjection(t *testing.T) {
	g := newGrantFixture(t)
	first := g.grant("original")
	again := g.grant("original")
	if first.Replayed || !again.Replayed || first.Receipt != again.Receipt {
		t.Fatal("unstable original metadata")
	}
	var admission content.PlaytestAdmission
	g.txScope(g.viewer, func(ctx context.Context) error {
		var e error
		admission, e = g.service.AdmitPrivatePlaytest(ctx, g.viewer, first.Receipt.Metadata.GrantID, g.binding)
		if e != nil {
			return e
		}
		p, e := g.service.ReadPrivatePlaytestProjection(ctx, g.viewer, admission)
		if e == nil && (!strings.Contains(string(p.Projection.JSON), "Author role A") || len(p.Projection.CharacterIDs) != 2 || p.Owner.PrincipalID != g.scope.PrincipalID) {
			t.Fatal("not exact source projection")
		}
		return e
	})
	g.txScope(g.viewer, func(ctx context.Context) error {
		_, e := g.service.ReadPrivatePlaytestProjection(ctx, g.viewer, admission)
		if !errors.Is(e, content.ErrInvalid) {
			t.Fatal("capability survived its transaction", e)
		}
		return nil
	})
	revoke := content.PlaytestGrantRevokeCommand{OperationID: g.id("operation", "revoke"), GrantID: first.Receipt.Metadata.GrantID, IdempotencyKey: "private_playtest_revoke_original", IfMatch: first.Receipt.ETag, RequestJSON: []byte(`{"reason":"owner_requested"}`)}
	var revoked content.PlaytestGrantWrite
	g.tx(func(ctx context.Context) error {
		var e error
		revoked, e = g.service.RevokePlaytestGrant(ctx, g.scope, revoke)
		return e
	})
	g.tx(func(ctx context.Context) error {
		r, e := g.service.RevokePlaytestGrant(ctx, g.scope, revoke)
		if e == nil && (!r.Replayed || r.Receipt != revoked.Receipt || r.Receipt.IfMatch != first.Receipt.ETag) {
			t.Fatal("original replay ran current CAS")
		}
		return e
	})
	g.txScope(g.viewer, func(ctx context.Context) error {
		_, e := g.service.AdmitPrivatePlaytest(ctx, g.viewer, first.Receipt.Metadata.GrantID, g.binding)
		if !errors.Is(e, content.ErrPlaytestUnavailable) {
			t.Fatal("revocation did not close body", e)
		}
		return nil
	})
	g.tx(func(ctx context.Context) error {
		d, e := g.service.DecodePlaytestGrantCreate(g.source.Receipt.Metadata.PackageID, g.command("original").RequestJSON)
		if e != nil {
			return e
		}
		r, e := g.service.InspectPlaytestGrantOperation(ctx, g.scope, content.PlaytestGrantCreate, g.source.Receipt.Metadata.PackageID, g.command("original").IdempotencyKey, d.RequestFingerprint)
		if e == nil && r != first.Receipt {
			t.Fatal("revoke changed create receipt")
		}
		return e
	})
}

func TestPrivatePlaytestWitnessInvalidationAndSourceErasureAreImmediate(t *testing.T) {
	g := newGrantFixture(t)
	w := g.grant("witness")
	g.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `DELETE FROM dreamecho_identity.memberships WHERE membership_id=$1`, g.binding.Pairing.IssuerMembershipID)
		return e
	})
	g.txScope(g.viewer, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var n int
		e := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_content.private_playtest_grants WHERE grant_id=$1`, w.Receipt.Metadata.GrantID).Scan(&n)
		if e == nil && n != 0 {
			t.Fatal("raw PLAYER SELECT retained invalidated projection while cleanup paused")
		}
		return e
	})
	g.txScope(g.viewer, func(ctx context.Context) error {
		_, e := g.service.AdmitPrivatePlaytest(ctx, g.viewer, w.Receipt.Metadata.GrantID, g.binding)
		if !errors.Is(e, content.ErrPlaytestUnavailable) {
			t.Fatal("revoked author left body gate open", e)
		}
		return nil
	})
	g.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships VALUES($1,$2,$3,$4,'AUTHOR',1,clock_timestamp()+interval '30 minutes')`, g.scope.TenantID, g.scope.PrincipalID, g.scope.Region, g.binding.Pairing.IssuerMembershipID)
		return e
	})
	g.txScope(g.viewer, func(ctx context.Context) error {
		_, e := g.service.AdmitPrivatePlaytest(ctx, g.viewer, w.Receipt.Metadata.GrantID, g.binding)
		if !errors.Is(e, content.ErrPlaytestUnavailable) {
			t.Fatal("same-version regrant revived old grant", e)
		}
		return nil
	})
	g.tx(func(ctx context.Context) error {
		_, e := g.service.EraseRevision(ctx, g.scope, content.RevisionErasureCommand{PackageID: g.source.Receipt.Metadata.PackageID, Revision: 1, ErasureID: g.id("erasure", "body")})
		return e
	})
	g.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var body *string
		var n int
		e := tx.QueryRow(ctx, `SELECT projection_json,(SELECT count(*) FROM dreamecho_content.private_playtest_revocations z WHERE z.grant_id=g.grant_id) FROM dreamecho_content.private_playtest_grants g WHERE grant_id=$1`, w.Receipt.Metadata.GrantID).Scan(&body, &n)
		if e == nil && (body != nil || n < 1) {
			t.Fatal("source marker and NULL copy were not atomic")
		}
		return e
	})
}

func TestPrivatePlaytestConcurrentOriginalAndQuotaRemainBounded(t *testing.T) {
	g := newGrantFixture(t)
	base := g.command("race")
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	receipts := make(chan content.PlaytestGrantReceipt, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c := base
			c.OperationID = g.id("operation", fmt.Sprint(i))
			c.GrantID = g.id("playtestgrant", fmt.Sprint(i))
			c.WorldVersionID = g.id("worldversion", fmt.Sprint(i))
			var w content.PlaytestGrantWrite
			k, e := g.within(context.Background(), func(ctx context.Context) error {
				var e error
				w, e = g.service.CreatePlaytestGrant(ctx, g.scope, c)
				return e
			})
			if e == nil && k != platform.Committed {
				e = fmt.Errorf("unconfirmed %s", k)
			}
			errs <- e
			receipts <- w.Receipt
		}(i)
	}
	wg.Wait()
	close(errs)
	close(receipts)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var first *content.PlaytestGrantReceipt
	for r := range receipts {
		if first == nil {
			x := r
			first = &x
		}
		if r != *first {
			t.Fatal("same original raced into duplicate grants")
		}
	}
	for i := 0; i < 7; i++ {
		g.grant(fmt.Sprintf("quota_%d", i))
	}
	k, e := g.within(context.Background(), func(ctx context.Context) error {
		_, e := g.service.CreatePlaytestGrant(ctx, g.scope, g.command("ninth"))
		return e
	})
	if k != platform.KnownNotCommitted || !errors.Is(e, content.ErrPlaytestBudget) {
		t.Fatal("ninth active/unfinished grant escaped revision budget", k, e)
	}
}

func TestPrivatePlaytestScopesCannotReadAuthorBodiesOrMutateForeignGrant(t *testing.T) {
	g := newGrantFixture(t)
	w := g.grant("rls")
	g.txScope(g.viewer, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var n int
		if e := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_content.private_definition_bodies`).Scan(&n); e != nil {
			return e
		}
		if n != 0 {
			t.Fatal("PLAYER acquired author's draft body")
		}
		return nil
	})
	k, e := g.manager.Within(context.Background(), platform.Scope{TenantID: g.viewer.TenantID, PrincipalID: g.viewer.PrincipalID, Region: g.viewer.Region}, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_content.private_playtest_grants SET projection_json=NULL WHERE grant_id=$1`, w.Receipt.Metadata.GrantID)
		return e
	})
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatal("PLAYER foreign UPDATE accepted", k, e)
	}
	for _, role := range []string{"dreamecho_runtime", "dreamecho_job_discovery"} {
		for _, table := range []string{"private_playtest_grants", "private_playtest_revocations", "private_playtest_operation_receipts"} {
			var ok bool
			if e := g.admin.QueryRow(context.Background(), `SELECT has_table_privilege($1,$2,'SELECT')`, role, "dreamecho_content."+table).Scan(&ok); e != nil || ok {
				t.Fatal("nonCore grant body access", role, table, e)
			}
		}
	}
}

func TestPrivatePlaytestWorldOwnerHashBucketCoversIndependentPackagesAndRetainsRevokeQuota(t *testing.T) {
	g := newGrantFixture(t)
	var first content.PlaytestGrantWrite
	for p := 0; p < 4; p++ {
		if p > 0 {
			c := g.commandForDefinition(fmt.Sprintf("same_body_%d", p), g.source.Snapshot.DefinitionJSON)
			g.source = g.create(c)
		}
		for n := 0; n < 8; n++ {
			w := g.grant(fmt.Sprintf("body_%d_%d", p, n))
			if p == 0 && n == 0 {
				first = w
			}
		}
	}
	g.tx(func(ctx context.Context) error {
		_, e := g.service.RevokePlaytestGrant(ctx, g.scope, content.PlaytestGrantRevokeCommand{OperationID: g.id("operation", "bucket_revoke"), GrantID: first.Receipt.Metadata.GrantID, IdempotencyKey: "private_bucket_revoke_original", IfMatch: first.Receipt.ETag, RequestJSON: []byte(`{"reason":"owner_requested"}`)})
		return e
	})
	g.source = g.create(g.commandForDefinition("same_body_fifth", g.source.Snapshot.DefinitionJSON))
	k, e := g.within(context.Background(), func(ctx context.Context) error {
		_, e := g.service.CreatePlaytestGrant(ctx, g.scope, g.command("body_33"))
		return e
	})
	var budget content.PlaytestBudgetError
	if k != platform.KnownNotCommitted || !errors.As(e, &budget) || budget.Limit != "world_owner_hash_grants" || budget.Max != 32 {
		t.Fatal("world body fanout escaped across independent logical packages or revoke freed uncleaned quota", k, e)
	}
}
func (g *grantFixture) commandForDefinition(label string, body []byte) content.CreateCommand {
	c := g.draftFixture.command(label, "en-US")
	c.RequestJSON, _ = json.Marshal(map[string]any{"locale": "en-US", "definition": json.RawMessage(body)})
	return c
}

func TestPrivatePlaytestCharacterHashBucketAndLogicalSameByteIsolation(t *testing.T) {
	g := newGrantFixture(t)
	svc := characterService(g.draftFixture)
	var role content.CharacterWrite
	g.tx(func(ctx context.Context) error {
		var e error
		role, e = svc.Create(ctx, g.scope, characterCommand(g.draftFixture, "lineage"))
		return e
	})
	var actor map[string]any
	json.Unmarshal(role.Snapshot.DefinitionJSON, &actor)
	var d map[string]any
	json.Unmarshal(g.source.Snapshot.DefinitionJSON, &d)
	slot := d["characters"].([]any)[0].(map[string]any)
	slot["displayName"], slot["publicDescription"] = actor["displayName"], actor["publicDescription"]
	d["characterReferences"] = []any{map[string]any{"characterId": slot["characterId"], "characterAssetId": role.Receipt.Metadata.CharacterAssetID, "revision": role.Receipt.Metadata.Revision, "contentHash": role.Receipt.Metadata.ContentHash}}
	var inherited content.PlaytestGrantWrite
	for p := 0; p < 4; p++ {
		d["title"] = fmt.Sprintf("Different world hash with shared character %d", p)
		body, _ := json.Marshal(d)
		g.source = g.create(g.commandForDefinition(fmt.Sprintf("char_body_%d", p), body))
		for n := 0; n < 8; n++ {
			w := g.grant(fmt.Sprintf("char_%d_%d", p, n))
			if p == 0 && n == 0 {
				inherited = w
			}
		}
	}
	d["title"] = "Fifth different world hash"
	body, _ := json.Marshal(d)
	g.source = g.create(g.commandForDefinition("char_body_fifth", body))
	k, e := g.within(context.Background(), func(ctx context.Context) error {
		_, e := g.service.CreatePlaytestGrant(ctx, g.scope, g.command("char_33"))
		return e
	})
	var budget content.PlaytestBudgetError
	if k != platform.KnownNotCommitted || !errors.As(e, &budget) || budget.Limit != "character_owner_hash_grants" {
		t.Fatal("character owner/hash bucket split by world or asset identities", k, e)
	}
	// A separate no-reference original with identical final bytes is not a source
	// descendant. Its grant survives the role's exact logical erasure.
	delete(d, "characterReferences")
	d["title"] = "Independent same byte target"
	body, _ = json.Marshal(d)
	independent := g.create(g.commandForDefinition("independent_bytes", body))
	g.source = independent
	separate := g.grant("independent_grant")
	// Detach a previously adopted reference; 0025 still retains the full ancestor.
	sourcePackage := inherited.Receipt.Metadata.Version.ContentRevision.PackageID
	updateRaw, _ := json.Marshal(map[string]any{"locale": "en-US", "definition": d})
	var update content.Update
	g.tx(func(ctx context.Context) error {
		var e error
		update, e = g.service.Update(ctx, g.scope, content.UpdateCommand{OperationID: g.id("operation", "detach_lineage"), PackageID: sourcePackage, IdempotencyKey: "private_detach_lineage_original", IfMatch: inherited.Receipt.Metadata.Version.ContentRevision.ETag, RequestJSON: updateRaw, AuthorizationVersion: 1})
		return e
	})
	if update.Receipt.Metadata.ContentHash != independent.Receipt.Metadata.ContentHash {
		t.Fatal("fixture does not compare identical source bytes")
	}
	g.tx(func(ctx context.Context) error {
		_, e := svc.EraseVersion(ctx, g.scope, content.CharacterErasureCommand{CharacterAssetID: role.Receipt.Metadata.CharacterAssetID, Revision: 1, ErasureID: g.id("erasure", "role")})
		return e
	})
	g.txScope(g.viewer, func(ctx context.Context) error {
		_, e := g.service.AdmitPrivatePlaytest(ctx, g.viewer, inherited.Receipt.Metadata.GrantID, g.binding)
		if !errors.Is(e, content.ErrPlaytestUnavailable) {
			t.Fatal("character erase left dependent grant readable", e)
		}
		a, e := g.service.AdmitPrivatePlaytest(ctx, g.viewer, separate.Receipt.Metadata.GrantID, g.binding)
		if e != nil {
			return e
		}
		p, e := g.service.ReadPrivatePlaytestProjection(ctx, g.viewer, a)
		if e == nil && len(p.Ancestors) != 0 {
			t.Fatal("shared bytes fabricated character lineage")
		}
		return e
	})
}

func TestPrivatePlaytestDeferredClosureRejectsGrantWithoutReceipt(t *testing.T) {
	g := newGrantFixture(t)
	original := g.grant("closure")
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	codec := definition.NewDecoder(v)
	projection, e := codec.CompilePrivatePlaytest(g.source.Snapshot.DefinitionJSON)
	if e != nil {
		t.Fatal(e)
	}
	m := original.Receipt.Metadata
	m.GrantID = g.id("playtestgrant", "no_receipt")
	m.Version, e = codec.SealPlaytestVersion(content.PlaytestContentOwner{TenantID: g.scope.TenantID, PrincipalID: g.scope.PrincipalID, Region: g.scope.Region}, g.id("worldversion", "no_receipt"), m.Version.ContentRevision, projection)
	if e != nil {
		t.Fatal(e)
	}
	tag, e := codec.PlaytestGrantETag(content.PlaytestContentOwner{TenantID: g.scope.TenantID, PrincipalID: g.scope.PrincipalID, Region: g.scope.Region}, g.binding, m, 1)
	if e != nil {
		t.Fatal(e)
	}
	updates, _ := json.Marshal(map[string]any{"grant_id": m.GrantID, "world_version_id": m.Version.WorldVersionID, "content_version": m.Version.ContentVersion, "grant_metadata": m, "grant_etag": tag, "create_operation_id": g.id("operation", "no_receipt")})
	k, e := g.within(context.Background(), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.private_playtest_grants SELECT (jsonb_populate_record(NULL::dreamecho_content.private_playtest_grants,to_jsonb(g)||$2::jsonb)).* FROM dreamecho_content.private_playtest_grants g WHERE g.grant_id=$1`, original.Receipt.Metadata.GrantID, updates)
		return e
	})
	if e == nil || k != platform.KnownNotCommitted || !strings.Contains(e.Error(), "exact original metadata receipt") {
		t.Fatal("valid standalone grant escaped deferred operation closure", k, e)
	}
}

func TestPrivatePlaytestTailRechecksDatabaseClockAfterGrantLockWait(t *testing.T) {
	g := newGrantFixture(t)
	g.txScope(g.viewer, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()+interval '900 milliseconds' WHERE membership_id=$1`, g.binding.Pairing.ViewerMembershipID)
		return e
	})
	g.binding.Viewer.ControlRevision++
	w := g.grant("expiry_wait")
	locked, release := make(chan struct{}), make(chan struct{})
	holder := make(chan error, 1)
	done := make(chan error, 1)
	go func() {
		_, e := g.within(context.Background(), func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			var id string
			if e := tx.QueryRow(ctx, `SELECT grant_id FROM dreamecho_content.private_playtest_grants WHERE grant_id=$1 FOR UPDATE`, w.Receipt.Metadata.GrantID).Scan(&id); e != nil {
				return e
			}
			close(locked)
			<-release
			return nil
		})
		holder <- e
	}()
	select {
	case <-locked:
	case e := <-holder:
		t.Fatal(e)
	}
	go func() {
		_, e := g.manager.Within(context.Background(), platform.Scope{TenantID: g.viewer.TenantID, PrincipalID: g.viewer.PrincipalID, Region: g.viewer.Region}, func(ctx context.Context) error {
			_, e := g.service.AdmitPrivatePlaytest(ctx, g.viewer, w.Receipt.Metadata.GrantID, g.binding)
			return e
		})
		done <- e
	}()
	select {
	case e := <-done:
		close(release)
		<-holder
		t.Fatal("admission did not wait for grant lock", e)
	case <-time.After(time.Second):
	}
	close(release)
	if e := <-holder; e != nil {
		t.Fatal(e)
	}
	if e := <-done; !errors.Is(e, content.ErrPlaytestUnavailable) {
		t.Fatal("passive expiry survived grant FOR SHARE lock wait", e)
	}
	g.txScope(g.viewer, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var n int
		e := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_content.private_playtest_grants WHERE grant_id=$1`, w.Receipt.Metadata.GrantID).Scan(&n)
		if e == nil && n != 0 {
			t.Fatal("raw PLAYER SELECT retained expired projection")
		}
		return e
	})
}

func TestPrivatePlaytestCompleteInheritedAncestorBudgetRejectsSixteenthRole(t *testing.T) {
	g := newGrantFixture(t)
	svc := characterService(g.draftFixture)
	var d map[string]any
	json.Unmarshal(g.source.Snapshot.DefinitionJSON, &d)
	var current content.RevisionMetadata
	for n := 0; n < 16; n++ {
		var a content.CharacterWrite
		g.tx(func(ctx context.Context) error {
			var e error
			a, e = svc.Create(ctx, g.scope, characterCommand(g.draftFixture, fmt.Sprintf("ancestor_%d", n)))
			return e
		})
		var role map[string]any
		json.Unmarshal(a.Snapshot.DefinitionJSON, &role)
		actor := d["characters"].([]any)[0].(map[string]any)
		actor["displayName"], actor["publicDescription"] = role["displayName"], role["publicDescription"]
		d["characterReferences"] = []any{map[string]any{"characterId": actor["characterId"], "characterAssetId": a.Receipt.Metadata.CharacterAssetID, "revision": 1, "contentHash": a.Receipt.Metadata.ContentHash}}
		if n == 0 {
			body, _ := json.Marshal(d)
			created := g.create(g.commandForDefinition("ancestor_chain", body))
			m := created.Receipt.Metadata
			current = content.RevisionMetadata{PackageID: m.PackageID, DraftID: m.DraftID, Revision: m.Revision, ContentHash: m.ContentHash, ETag: m.ETag, Locale: m.Locale}
		} else {
			raw, _ := json.Marshal(map[string]any{"locale": "en-US", "definition": d})
			g.tx(func(ctx context.Context) error {
				u, e := g.service.Update(ctx, g.scope, content.UpdateCommand{OperationID: g.id("operation", fmt.Sprintf("ancestor_update_%d", n)), PackageID: current.PackageID, IdempotencyKey: fmt.Sprintf("ancestor_update_original_%d", n), IfMatch: current.ETag, RequestJSON: raw, AuthorizationVersion: 1})
				if e == nil {
					current = u.Receipt.Metadata
				}
				return e
			})
		}
		if n == 14 || n == 15 {
			c := g.command(fmt.Sprintf("ancestor_grant_%d", n))
			c.PackageID = current.PackageID
			c.RequestJSON, _ = json.Marshal(map[string]any{"revision": current.Revision, "contentHash": current.ContentHash, "viewer": "paired_development_player", "validForSeconds": 600})
			k, e := g.within(context.Background(), func(ctx context.Context) error { _, e := g.service.CreatePlaytestGrant(ctx, g.scope, c); return e })
			if n == 14 && (e != nil || k != platform.Committed) {
				t.Fatal("15 roles plus one world root should fit complete16", k, e)
			}
			if n == 15 {
				var budget content.PlaytestBudgetError
				if k != platform.KnownNotCommitted || !errors.As(e, &budget) || budget.Limit != "content_ancestors" || budget.Max != 16 {
					t.Fatal("visible reference replacement lost inherited ancestors or allowed17 total", k, e)
				}
			}
		}
	}
}
