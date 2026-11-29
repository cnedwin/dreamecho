//go:build integration

package postgres_test

import (
	"context"
	"crypto/rand"
	adapter "dreamecho.local/core/internal/memory/adapters/postgres"
	codec "dreamecho.local/core/internal/memory/adapters/preference"
	"dreamecho.local/core/internal/memory/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/base32"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func preferencePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("actual disposable PostgreSQL required")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func prefID(kind string) string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		panic(err)
	}
	return "de_" + kind + "_" + base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(raw[:])
}

type addressFixture struct {
	pool    *pgxpool.Pool
	manager *platform.Manager
	service *facade.PreferenceService
	legacy  *facade.Service
	scope   platform.Scope
	account facade.AccountScope
}

func newAddressFixture(t *testing.T) *addressFixture {
	t.Helper()
	pool := preferencePool(t)
	manager, err := platform.NewManager(pool, platform.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	validator, err := wire.NewValidator(raw)
	if err != nil {
		t.Fatal(err)
	}
	repository := adapter.NewRepository(validator)
	scope := platform.Scope{TenantID: prefID("tenant"), PrincipalID: prefID("principal"), Region: "address-test"}
	f := &addressFixture{pool: pool, manager: manager, service: facade.NewPreferenceService(repository, codec.NewDecoder(validator)), legacy: facade.NewService(repository), scope: scope, account: facade.AccountScope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}}
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.principals(tenant_id,principal_id,region) VALUES($1,$2,$3)`, scope.TenantID, scope.PrincipalID, scope.Region)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}
func (f *addressFixture) tx(fn func(context.Context) error) error {
	_, err := f.manager.Within(context.Background(), f.scope, fn)
	return err
}
func addressCommand(text string, revision uint64, key string) facade.AddressPreferenceCommand {
	raw, _ := json.Marshal(map[string]any{"facet": "address", "value": map[string]string{"kind": "text", "text": text}, "expectedProfileRevision": revision})
	return facade.AddressPreferenceCommand{OperationID: prefID("operation"), ProfileID: prefID("profile"), FactID: prefID("fact"), SourceID: prefID("source"), SuppressionID: prefID("suppression"), IdempotencyKey: key, RequestJSON: raw, SessionEpoch: 1, AuthorizationVersion: 1}
}
func (f *addressFixture) set(c facade.AddressPreferenceCommand) (facade.PreferenceWriteResult, error) {
	var out facade.PreferenceWriteResult
	err := f.tx(func(ctx context.Context) error {
		var err error
		out, err = f.service.SetAddressPreference(ctx, f.account, c)
		return err
	})
	return out, err
}
func (f *addressFixture) current() (facade.CurrentPreference, error) {
	var out facade.CurrentPreference
	err := f.tx(func(ctx context.Context) error {
		var err error
		out, err = f.service.CurrentPreference(ctx, f.account)
		return err
	})
	return out, err
}

func TestAccountAddressPreferenceCreatesReadsAndPreservesOriginalMetadata(t *testing.T) {
	f := newAddressFixture(t)
	initial, err := f.current()
	if err != nil || initial.Availability != "not_initialized" || initial.ProfileRevision != 0 || initial.Fact != nil || initial.Watermark.CutoffAt.IsZero() {
		t.Fatal("not exact proven absence", initial, err)
	}
	c := addressCommand("  莉莉😀  ", 0, "dreamecho_address_original_01")
	written, err := f.set(c)
	if err != nil {
		t.Fatal(err)
	}
	if written.Replayed || written.Receipt.ProfileRevision != 1 || written.Receipt.OperationID != c.OperationID || len(written.Receipt.SuppressionIDs) != 0 || written.Receipt.CreatedAt.IsZero() {
		t.Fatal("wrong original receipt", written)
	}
	current, err := f.current()
	if err != nil {
		t.Fatal(err)
	}
	if current.Availability != "available" || current.Fact == nil || current.Fact.Text != "  莉莉😀  " || current.Fact.Revision != 1 || current.Watermark.SourceSequence != 1 || current.GovernanceRevision.ScopeRevision != 1 || current.GovernanceRevision.SourceEpoch != 1 || current.GovernanceRevision.DeletionEpoch != 0 || current.GovernanceRevision.SuppressionEpoch != 0 || current.Fact.RecordedAt != written.Receipt.CreatedAt {
		t.Fatal("wrong current clock/fact", current)
	}
	q := facade.PreferenceSourceQuery{FactID: current.Fact.FactID, Source: current.Fact.Source}
	err = f.tx(func(ctx context.Context) error {
		source, e := f.service.ReadPreferenceSource(ctx, f.account, q)
		if e == nil && (source.Availability != "available" || source.Text != current.Fact.Text || source.RecordedAt != current.Fact.RecordedAt) {
			t.Fatal("wrong exact source", source)
		}
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	replay, err := f.set(c)
	if err != nil || !replay.Replayed || !reflect.DeepEqual(written.Receipt, replay.Receipt) {
		t.Fatal("original changed", replay, err)
	}
}

func TestAccountAddressPreferenceTwentySameKeyAndTwoDeviceCAS(t *testing.T) {
	f := newAddressFixture(t)
	c := addressCommand("Alice", 0, "dreamecho_address_parallel_01")
	var group sync.WaitGroup
	results := make(chan facade.PreferenceWriteResult, 20)
	errs := make(chan error, 20)
	for range 20 {
		group.Add(1)
		go func() { defer group.Done(); out, e := f.set(c); results <- out; errs <- e }()
	}
	group.Wait()
	close(results)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	for out := range results {
		if out.Receipt.OperationID != c.OperationID || out.Receipt.ProfileRevision != 1 {
			t.Fatal("duplicate original", out)
		}
	}
	a, b := addressCommand("Alice two", 1, "dreamecho_address_device_01"), addressCommand("Alice other", 1, "dreamecho_address_device_02")
	status := make(chan error, 2)
	for _, command := range []facade.AddressPreferenceCommand{a, b} {
		group.Add(1)
		go func(command facade.AddressPreferenceCommand) { defer group.Done(); _, e := f.set(command); status <- e }(command)
	}
	group.Wait()
	close(status)
	wins, conflicts := 0, 0
	for e := range status {
		if e == nil {
			wins++
		} else if errors.Is(e, facade.ErrPreferenceRevisionConflict) {
			conflicts++
		} else {
			t.Fatal(e)
		}
	}
	if wins != 1 || conflicts != 1 {
		t.Fatal("CAS", wins, conflicts)
	}
	old, err := f.set(c)
	if err != nil || !old.Replayed || old.Receipt.ProfileRevision != 1 {
		t.Fatal("replay lost to current CAS", old, err)
	}
}

func TestAccountAddressPreferenceCorrectionErasesBothBodiesAndAllowsNewSameTextSource(t *testing.T) {
	f := newAddressFixture(t)
	first := addressCommand("Alice", 0, "dreamecho_address_first_01")
	original, err := f.set(first)
	if err != nil {
		t.Fatal(err)
	}
	current, _ := f.current()
	old := facade.PreferenceSourceQuery{FactID: current.Fact.FactID, Source: current.Fact.Source}
	second := addressCommand("Bob", 1, "dreamecho_address_second_01")
	if _, err = f.set(second); err != nil {
		t.Fatal(err)
	}
	var privateBody, factText *string
	if err = f.pool.QueryRow(context.Background(), `SELECT s.private_body,f.text_value FROM dreamecho_memory.account_sources s JOIN dreamecho_memory.account_preference_facts f USING(tenant_id,principal_id,region,source_id) WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.source_id=$4`, f.account.TenantID, f.account.PrincipalID, f.account.Region, first.SourceID).Scan(&privateBody, &factText); err != nil {
		t.Fatal(err)
	}
	if privateBody != nil || factText != nil {
		t.Fatal("old source or derived fact body survived correction")
	}
	err = f.tx(func(ctx context.Context) error {
		value, e := f.service.ReadPreferenceSource(ctx, f.account, old)
		if e == nil && (value.Availability != "unavailable" || value.Text != "") {
			t.Fatal("old source leaked", value)
		}
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	third := addressCommand("Alice", 2, "dreamecho_address_third_01")
	if _, err = f.set(third); err != nil {
		t.Fatal(err)
	}
	now, err := f.current()
	if err != nil || now.Fact.Text != "Alice" || now.Fact.Source.SourceID == old.Source.SourceID || now.Fact.Source.ContentHash != old.Source.ContentHash {
		t.Fatal("fresh same-text declaration suppressed", now, err)
	}
	decoded, _ := f.service.DecodeAddress(first.RequestJSON)
	err = f.tx(func(ctx context.Context) error {
		receipt, e := f.service.InspectPreference(ctx, f.account, facade.PreferenceSetOperation, first.IdempotencyKey, decoded.RequestFingerprint)
		if e == nil && !reflect.DeepEqual(receipt.Receipt, original.Receipt) {
			t.Fatal("correction rewrote original metadata")
		}
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAccountAddressPreferenceProvablyEmptyGovernanceCanInitialize(t *testing.T) {
	f := newAddressFixture(t)
	if err := f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_governance(tenant_id,principal_id,region,learning_enabled,read_ready) VALUES($1,$2,$3,true,true)`, f.account.TenantID, f.account.PrincipalID, f.account.Region)
		return e
	}); err != nil {
		t.Fatal(err)
	}
	current, err := f.current()
	if err != nil || current.Availability != "not_initialized" || current.Fact != nil || current.ProfileRevision != 0 {
		t.Fatal("provably empty account was falsely treated as unproven", current, err)
	}
	if _, err = f.set(addressCommand("Alice", 0, "dreamecho_address_empty_01")); err != nil {
		t.Fatal(err)
	}
}

func TestAccountAddressPreferencePrimitiveMetadataNeverAppearsEmptyOrPollutesReadyHead(t *testing.T) {
	f := newAddressFixture(t)
	err := f.tx(func(ctx context.Context) error {
		return f.legacy.SetAccountPreference(ctx, f.account, facade.AccountPreference{FactID: prefID("fact"), SourceID: prefID("source"), SourceKind: "EXPLICIT_SETTING", Text: "Old primitive", BodyHash: hash("Old primitive"), Facet: "address", Purpose: facade.PreferencePurpose, ValueKind: "TEXT", TextValue: "Old primitive", EvidenceStatus: "EXPLICIT_SETTING"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.current(); !errors.Is(err, facade.ErrPreferenceUnmigrated) {
		t.Fatal("unproven primitive was hidden as no preference", err)
	}
	if _, err = f.set(addressCommand("Replacement", 0, "dreamecho_address_unproven_01")); !errors.Is(err, facade.ErrPreferenceUnmigrated) {
		t.Fatal("unproven data was silently overwritten", err)
	}
	ready := newAddressFixture(t)
	first := addressCommand("Ready", 0, "dreamecho_address_ready_01")
	if _, err = ready.set(first); err != nil {
		t.Fatal(err)
	}
	err = ready.tx(func(ctx context.Context) error {
		return ready.legacy.SetAccountPreference(ctx, ready.account, facade.AccountPreference{FactID: prefID("fact"), SourceID: prefID("source"), SourceKind: "EXPLICIT_SETTING", Text: "Untracked", BodyHash: hash("Untracked"), Facet: "address", Purpose: facade.PreferencePurpose, ValueKind: "TEXT", TextValue: "Untracked", EvidenceStatus: "EXPLICIT_SETTING"})
	})
	if err == nil {
		t.Fatal("old primitive committed untracked fact into proven public account")
	}
	current, err := ready.current()
	if err != nil || current.Fact.Text != "Ready" || current.ProfileRevision != 1 {
		t.Fatal("rolled-back primitive changed proven state", current, err)
	}
}

func correctionCommand(fact string, revision uint64, text, key string) facade.CorrectAddressPreferenceCommand {
	c := addressCommand(text, revision, key)
	raw, _ := json.Marshal(map[string]any{"factId": fact, "expectedProfileRevision": revision, "replacementValue": map[string]string{"kind": "text", "text": text}, "reason": "inaccurate"})
	c.RequestJSON = raw
	return facade.CorrectAddressPreferenceCommand(c)
}
func (f *addressFixture) correct(c facade.CorrectAddressPreferenceCommand) (facade.PreferenceWriteResult, error) {
	var out facade.PreferenceWriteResult
	err := f.tx(func(ctx context.Context) error {
		var err error
		out, err = f.service.CorrectAddressPreference(ctx, f.account, c)
		return err
	})
	return out, err
}

func TestAccountAddressPreferenceCorrectionBindsFactKindAndOriginalBeforeCAS(t *testing.T) {
	f := newAddressFixture(t)
	first := addressCommand("Before", 0, "dreamecho_address_shared_kind_01")
	original, e := f.set(first)
	if e != nil {
		t.Fatal(e)
	}
	wrong := correctionCommand(prefID("fact"), 1, "Wrong target", "dreamecho_address_wrong_fact_01")
	if _, e = f.correct(wrong); !errors.Is(e, facade.ErrPreferenceFactNotActive) {
		t.Fatal("wrong fact changed current account", e)
	}
	c := correctionCommand(first.FactID, 1, "After", first.IdempotencyKey)
	out, e := f.correct(c)
	if e != nil {
		t.Fatal(e)
	}
	if out.Receipt.OperationType != facade.PreferenceCorrectionOperation || out.Receipt.ProfileRevision != 2 || len(out.Receipt.SuppressionIDs) != 1 || out.Receipt.SuppressionIDs[0] != c.SuppressionID || out.Receipt.SupersededFactIDs[0] != first.FactID {
		t.Fatal("correction identity", out)
	}
	if _, e = f.set(addressCommand("Later", 2, "dreamecho_address_later_01")); e != nil {
		t.Fatal(e)
	}
	replay, e := f.correct(c)
	if e != nil || !replay.Replayed || !reflect.DeepEqual(out.Receipt, replay.Receipt) {
		t.Fatal("original correction was replaced by latest head", replay, e)
	}
	setReplay, e := f.set(first)
	if e != nil || !reflect.DeepEqual(original.Receipt, setReplay.Receipt) {
		t.Fatal("operation kind borrowed another original", setReplay, e)
	}
}

func TestAccountAddressPreferenceAccountRLSResidencyAndSourceDoNotLeak(t *testing.T) {
	a, b := newAddressFixture(t), newAddressFixture(t)
	c := addressCommand("Private A", 0, "dreamecho_address_rls_01")
	if _, e := a.set(c); e != nil {
		t.Fatal(e)
	}
	current, e := a.current()
	if e != nil {
		t.Fatal(e)
	}
	q := facade.PreferenceSourceQuery{FactID: current.Fact.FactID, Source: current.Fact.Source}
	e = b.tx(func(ctx context.Context) error {
		out, err := b.service.ReadPreferenceSource(ctx, b.account, q)
		if err == nil && (out.Availability != "unavailable" || out.Text != "") {
			t.Fatal("foreign source was exposed", out)
		}
		return err
	})
	if e != nil {
		t.Fatal(e)
	}
	e = b.tx(func(ctx context.Context) error { _, err := b.service.CurrentPreference(ctx, a.account); return err })
	if !errors.Is(e, facade.ErrBlocked) {
		t.Fatal("DTO could override transaction scope", e)
	}
	otherScope := a.scope
	otherScope.Region = "other-address"
	otherAccount := a.account
	otherAccount.Region = otherScope.Region
	_, e = a.manager.Within(context.Background(), otherScope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, err := tx.Exec(ctx, `INSERT INTO dreamecho_identity.principals(tenant_id,principal_id,region) VALUES($1,$2,$3)`, otherScope.TenantID, otherScope.PrincipalID, otherScope.Region); err != nil {
			return err
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	_, e = a.manager.Within(context.Background(), otherScope, func(ctx context.Context) error { _, err := a.service.CurrentPreference(ctx, otherAccount); return err })
	if !errors.Is(e, facade.ErrPreferenceRegionMismatch) {
		t.Fatal("RLS invisibility became fake initialization", e)
	}
	_, e = a.manager.Within(context.Background(), otherScope, func(ctx context.Context) error {
		value, err := a.service.ReadPreferenceSource(ctx, otherAccount, q)
		if err == nil && (value.Availability != "unavailable" || value.Text != "") {
			t.Fatal("other region source leaked")
		}
		return err
	})
	if e != nil {
		t.Fatal(e)
	}
	e = a.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var who string
		var bypass, super bool
		if err := tx.QueryRow(ctx, `SELECT current_user,rolbypassrls,rolsuper FROM pg_roles WHERE rolname=current_user`).Scan(&who, &bypass, &super); err != nil {
			return err
		}
		if who != "dreamecho_core" || bypass || super {
			t.Fatal("test is not running under actual restricted Core role", who, bypass, super)
		}
		var foreign int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.account_preference_commands WHERE tenant_id=$1 AND principal_id=$2`, b.account.TenantID, b.account.PrincipalID).Scan(&foreign); err != nil {
			return err
		}
		if foreign != 0 {
			t.Fatal("foreign metadata bypassed RLS")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}

func TestAccountAddressPreferenceUncontrolledSuppressionRaceRollsBack(t *testing.T) {
	f := newAddressFixture(t)
	first := addressCommand("Before", 0, "dreamecho_address_race_first_01")
	if _, e := f.set(first); e != nil {
		t.Fatal(e)
	}
	gate := make(chan struct{})
	done := make(chan error, 2)
	go func() {
		<-gate
		_, e := f.correct(correctionCommand(first.FactID, 1, "Corrected", "dreamecho_address_race_correct_01"))
		done <- e
	}()
	go func() {
		<-gate
		e := f.tx(func(ctx context.Context) error {
			return f.legacy.SuppressAccountPreference(ctx, f.account, facade.AccountSuppression{SuppressionID: prefID("operation"), Facet: "address", Purpose: facade.PreferencePurpose, SourceID: first.SourceID})
		})
		if e == nil {
			done <- errors.New("untracked suppression committed")
		} else {
			done <- nil
		}
	}()
	close(gate)
	for range 2 {
		if e := <-done; e != nil {
			t.Fatal(e)
		}
	}
	current, e := f.current()
	if e != nil || current.Fact.Text != "Corrected" || current.ProfileRevision != 2 || current.GovernanceRevision.SuppressionEpoch != 1 {
		t.Fatal("suppression race corrupted current state", current, e)
	}
}

func TestAccountAddressPreferenceDirectSQLCannotOrphanForgeRestoreOrAttachProof(t *testing.T) {
	f := newAddressFixture(t)
	c := addressCommand("Initial", 0, "dreamecho_address_direct_01")
	if _, e := f.set(c); e != nil {
		t.Fatal(e)
	}
	for name, fn := range map[string]func(context.Context) error{
		"untracked_source": func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_sources(tenant_id,principal_id,region,source_id,source_kind,content_hash,private_body) VALUES($1,$2,$3,$4,'EXPLICIT_SETTING',$5,'untracked')`, f.account.TenantID, f.account.PrincipalID, f.account.Region, prefID("source"), hash("untracked"))
			return e
		},
		"untracked_projection": func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_preference_views(tenant_id,principal_id,region,view_id,purpose,suppression_epoch,profile_revision) VALUES($1,$2,$3,$4,'profile_personalization',0,1)`, f.account.TenantID, f.account.PrincipalID, f.account.Region, prefID("profile"))
			return e
		},
		"head_jump": func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, e := tx.Exec(ctx, `UPDATE dreamecho_memory.account_preference_heads SET profile_revision=3 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.account.TenantID, f.account.PrincipalID, f.account.Region)
			return e
		},
		"body_rewrite": func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, e := tx.Exec(ctx, `UPDATE dreamecho_memory.account_sources SET private_body='changed' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND source_id=$4`, f.account.TenantID, f.account.PrincipalID, f.account.Region, c.SourceID)
			return e
		},
		"erase_current_without_receipt": func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, e := tx.Exec(ctx, `UPDATE dreamecho_memory.account_sources SET lifecycle='ERASED' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND source_id=$4`, f.account.TenantID, f.account.PrincipalID, f.account.Region, c.SourceID)
			return e
		},
		"direct_constraint_call": func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, e := tx.Exec(ctx, `SELECT dreamecho_memory.account_preference_closure()`)
			return e
		},
		"constraint_on_other_table": func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			if _, e := tx.Exec(ctx, `CREATE TEMP TABLE dreamecho_untrusted_probe(tenant_id text,principal_id text,region text)`); e != nil {
				return e
			}
			_, e := tx.Exec(ctx, `CREATE TRIGGER untrusted AFTER INSERT ON dreamecho_untrusted_probe FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.account_preference_closure()`)
			return e
		},
	} {
		t.Run(name, func(t *testing.T) {
			if e := f.tx(fn); e == nil {
				t.Fatal("forged or orphan account state committed")
			}
		})
	}
	current, e := f.current()
	if e != nil || current.ProfileRevision != 1 || current.Fact.Text != "Initial" {
		t.Fatal("negative transaction changed original", current, e)
	}
}

func TestAccountAddressPreferenceCanceledGovernanceReadPreservesDatabaseFailure(t *testing.T) {
	f := newAddressFixture(t)
	if _, err := f.set(addressCommand("Private", 0, "dreamecho_address_cancel_01")); err != nil {
		t.Fatal(err)
	}
	locker, err := f.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer locker.Rollback(context.Background())
	if _, err = locker.Exec(context.Background(), `UPDATE dreamecho_memory.account_governance SET read_ready=read_ready WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.account.TenantID, f.account.PrincipalID, f.account.Region); err != nil {
		t.Fatal(err)
	}
	pid := make(chan uint32, 1)
	cancelReader := make(chan context.CancelFunc, 1)
	done := make(chan error, 1)
	go func() {
		done <- f.tx(func(txctx context.Context) error {
			session, _ := platform.Session(txctx)
			var backend uint32
			if err := session.QueryRow(txctx, `SELECT pg_backend_pid()`).Scan(&backend); err != nil {
				return err
			}
			readctx, cancel := context.WithCancel(txctx)
			defer cancel()
			cancelReader <- cancel
			pid <- backend
			_, err := f.service.CurrentPreference(readctx, f.account)
			return err
		})
	}()
	backend, cancel := <-pid, <-cancelReader
	waiting := false
	until := time.Now().Add(2 * time.Second)
	for time.Now().Before(until) {
		if err = f.pool.QueryRow(context.Background(), `SELECT coalesce(wait_event_type='Lock',false) FROM pg_stat_activity WHERE pid=$1`, backend).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !waiting {
		cancel()
		t.Fatal("actual account governance lock barrier was not reached")
	}
	cancel()
	select {
	case err = <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("DB cancellation was converted into metadata denial: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("canceled database read did not finish")
	}
}

func TestAccountAddressPreferenceProofFunctionsHaveNoCallableOrBroadPrivilege(t *testing.T) {
	f := newAddressFixture(t)
	var proofs, scoped, callable int
	err := f.pool.QueryRow(context.Background(), `SELECT count(*),count(*) FILTER(WHERE p.prosecdef AND NOT r.rolcanlogin AND NOT r.rolbypassrls AND NOT r.rolsuper AND p.proconfig @> ARRAY['search_path=pg_catalog']),count(*) FILTER(WHERE has_function_privilege('dreamecho_core',p.oid,'EXECUTE') OR has_function_privilege('dreamecho_runtime',p.oid,'EXECUTE') OR has_function_privilege('dreamecho_job_discovery',p.oid,'EXECUTE')) FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace JOIN pg_roles r ON r.oid=p.proowner WHERE n.nspname='dreamecho_memory' AND p.proname IN('account_preference_governance_intake','account_preference_command_guard','account_preference_closure','account_preference_provably_empty','account_preference_residency_guard')`).Scan(&proofs, &scoped, &callable)
	if err != nil || proofs != 5 || scoped != 5 || callable != 0 {
		t.Fatal("constraint proof acquired callable or bypass authority", proofs, scoped, callable, err)
	}
	var leaked int
	err = f.pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='dreamecho_memory' AND c.relname IN('account_preference_residencies','account_preference_heads','account_preference_commands','account_sources','account_preference_facts') AND (has_table_privilege('dreamecho_runtime',c.oid,'SELECT') OR has_table_privilege('dreamecho_runtime',c.oid,'INSERT') OR has_table_privilege('dreamecho_job_discovery',c.oid,'SELECT') OR has_table_privilege('dreamecho_job_discovery',c.oid,'INSERT'))`).Scan(&leaked)
	if err != nil || leaked != 0 {
		t.Fatal("Runtime or discovery acquired account data rights", leaked, err)
	}
}

func TestAccountAddressPreferenceErasedMetadataCannotRestoreEitherBody(t *testing.T) {
	a, b := newAddressFixture(t), newAddressFixture(t)
	first := addressCommand("Old private", 0, "dreamecho_address_retire_01")
	if _, err := a.set(first); err != nil {
		t.Fatal(err)
	}
	if _, err := a.set(addressCommand("Current private", 1, "dreamecho_address_retire_02")); err != nil {
		t.Fatal(err)
	}
	err := a.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var body *string
		if e := tx.QueryRow(ctx, `SELECT private_body FROM dreamecho_memory.account_sources WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND source_id=$4`, a.account.TenantID, a.account.PrincipalID, a.account.Region, first.SourceID).Scan(&body); e != nil {
			return e
		}
		if body != nil {
			t.Fatal("Core could read erased private body")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, assignment := range []string{"lifecycle='ACTIVE'", "private_body='restore attempt'"} {
		if e := a.tx(func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, e := tx.Exec(ctx, `UPDATE dreamecho_memory.account_sources SET `+assignment+` WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND source_id=$4`, a.account.TenantID, a.account.PrincipalID, a.account.Region, first.SourceID)
			return e
		}); e == nil {
			t.Fatal("erased source restoration was accepted")
		}
	}
	err = b.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var count int
		if e := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.account_sources WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND source_id=$4`, a.account.TenantID, a.account.PrincipalID, a.account.Region, first.SourceID).Scan(&count); e != nil {
			return e
		}
		if count != 0 {
			t.Fatal("erased metadata escaped owner scope")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	err = a.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		result, e := tx.Exec(ctx, `UPDATE dreamecho_memory.account_preference_facts SET text_value='restore attempt',body_state='ACTIVE' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND fact_id=$4`, a.account.TenantID, a.account.PrincipalID, a.account.Region, first.FactID)
		if e == nil && result.RowsAffected() != 0 {
			t.Fatal("retired fact became visible for resurrection")
		}
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	var sourceBody, factBody *string
	if err = a.pool.QueryRow(context.Background(), `SELECT s.private_body,f.text_value FROM dreamecho_memory.account_sources s JOIN dreamecho_memory.account_preference_facts f USING(tenant_id,principal_id,region,source_id) WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.source_id=$4`, a.account.TenantID, a.account.PrincipalID, a.account.Region, first.SourceID).Scan(&sourceBody, &factBody); err != nil || sourceBody != nil || factBody != nil {
		t.Fatal("resurrection changed physical redaction", err)
	}
}

func TestAccountAddressPreferenceSchemaHasProtectedMetadata(t *testing.T) {
	pool := preferencePool(t)
	var tables, protected int
	err := pool.QueryRow(context.Background(), `SELECT count(*),count(*) FILTER(WHERE c.relrowsecurity AND c.relforcerowsecurity) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='dreamecho_memory' AND c.relname IN('account_preference_heads','account_preference_commands') AND c.relkind='r'`).Scan(&tables, &protected)
	if err != nil {
		t.Fatal(err)
	}
	if tables != 2 || protected != 2 {
		t.Fatalf("actual account metadata tables/RLS=%d/%d want2/2", tables, protected)
	}
}
