//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	commerceadapter "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	adapter "dreamecho.local/core/internal/interaction/adapters/postgres"
	"dreamecho.local/core/internal/interaction/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func iid(kind, suffix string) string { return "de_" + kind + "_" + strings.Repeat(suffix, 26) }
func ihash(suffix string) string     { return "sha256:" + strings.Repeat(suffix, 64) }
func fixture(t *testing.T, suffix string, reserved ...uint64) (*platform.Manager, *facade.Service, platform.Scope, facade.Scope, facade.Admission) {
	t.Helper()
	dsn := os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("disposable real PostgreSQL required")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var database string
	if err = pool.QueryRow(context.Background(), "SELECT current_database()").Scan(&database); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(database, "dreamecho_d1_") && !strings.HasPrefix(database, "dreamecho_d0_test_") {
		t.Fatal("refusing non-disposable database")
	}
	m, err := platform.NewManager(pool, platform.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	s := platform.Scope{TenantID: iid("tenant", suffix), PrincipalID: iid("principal", suffix), Region: "interaction-" + suffix, InstanceID: iid("instance", suffix), BranchID: iid("branch", suffix)}
	f := facade.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}
	service := facade.NewService(adapter.NewRepository())
	a := facade.Admission{Identity: facade.Identity{TurnID: iid("turn", suffix), RunID: iid("run", suffix), CommitKey: iid("commit", suffix), InputFingerprint: ihash("a")}, OperationID: iid("operation", suffix), ClientMessageID: iid("clientmsg", suffix), IdempotencyKey: "original-" + suffix, Locale: "en", AuthorityGeneration: 1, Fence: 1}
	_, err = m.Within(context.Background(), s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		for _, q := range []string{"INSERT INTO dreamecho_identity.principals(tenant_id,principal_id,region) VALUES($1,$2,$3)", "INSERT INTO dreamecho_world.instances(tenant_id,principal_id,region,instance_id) VALUES($1,$2,$3,$4)", "INSERT INTO dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id) VALUES($1,$2,$3,$4,$5)"} {
			args := []any{s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID}
			n := 5
			if strings.Contains(q, "principals(") {
				n = 3
			} else if strings.Contains(q, "instances(") {
				n = 4
			}
			if _, e := tx.Exec(ctx, q, args[:n]...); e != nil {
				return e
			}
		}
		billing := commerce.New(commerceadapter.New())
		cs := commerce.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}
		if len(reserved) > 0 && reserved[0] > 0 {
			a.ReservedUnits = reserved[0]
			now := time.Now().UTC()
			quote, e := billing.QuoteAction(ctx, cs, commerce.ActionBinding{ActionType: "TURN", TargetID: s.BranchID, ActionFingerprint: a.Identity.InputFingerprint}, commerce.PinnedPrice{Currency: "CRD", Version: ihash("f"), Units: commerce.CreditUnits(a.ReservedUnits), ExpiresAt: now.Add(time.Hour)}, now)
			if e != nil {
				return e
			}
			a.QuoteID = quote.ID
			if _, e = billing.SeedDevelopmentCredits(ctx, cs, "CRD", "interaction-paid-"+suffix, commerce.CreditUnits(a.ReservedUnits)); e != nil {
				return e
			}
		}
		_, e := service.Accept(ctx, f, a)
		if e != nil {
			return e
		}
		if a.ReservedUnits > 0 {
			if _, e = billing.Reserve(ctx, cs, a.Identity.TurnID, a.Identity.RunID, []string{a.QuoteID}, commerce.CreditUnits(a.ReservedUnits)); e != nil {
				return e
			}
		}
		_, e = tx.Exec(ctx, "UPDATE dreamecho_world.branches SET active_turn_id=$6 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, a.Identity.TurnID)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	return m, service, s, f, a
}
func within(t *testing.T, m *platform.Manager, s platform.Scope, fn func(context.Context) error) {
	t.Helper()
	_, e := m.Within(context.Background(), s, fn)
	if e != nil {
		t.Fatal(e)
	}
}
func prepared(t *testing.T, m *platform.Manager, svc *facade.Service, s platform.Scope, f facade.Scope, a facade.Admission, suffix string) facade.PreparedCandidate {
	t.Helper()
	p := facade.PreparedCandidate{Identity: a.Identity, CommitAttemptID: iid("commitattempt", suffix), ProposalDigest: ihash("b"), CandidateRef: iid("candidate", suffix), CandidateContentHash: ihash("c"), SourceManifestID: iid("manifest", suffix), SourceManifestHash: ihash("d"), ContextReceiptID: iid("context", suffix), PlanRevision: 1, ExpectedRevision: 0, Fence: 1, AuthorityGeneration: 1}
	within(t, m, s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, "INSERT INTO dreamecho_memory.manifests(tenant_id,principal_id,region,instance_id,branch_id,manifest_id,turn_id,run_id,context_hash,sealed) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,true)", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, p.SourceManifestID, a.Identity.TurnID, a.Identity.RunID, p.SourceManifestHash)
		if e != nil {
			return e
		}
		_, e = svc.Prepare(ctx, f, p)
		return e
	})
	return p
}
func TestAdmissionOriginalIdentityAndMissingReceiptAreReadOnly(t *testing.T) {
	m, svc, s, f, a := fixture(t, "5")
	if _, e := svc.LockTurn(context.Background(), f, a.Identity); e == nil {
		t.Fatal("adapter escaped transaction session")
	}
	within(t, m, s, func(ctx context.Context) error {
		before, e := svc.LockTurn(ctx, f, a.Identity)
		if e != nil {
			return e
		}
		r, e := svc.ReadReceipt(ctx, f, a.Identity)
		if e != nil {
			return e
		}
		if r != nil {
			t.Fatal("missing receipt fabricated commit")
		}
		retry := a
		retry.Identity.TurnID = iid("turn", "z")
		retry.Fence = 99
		retry.AuthorityGeneration = 99
		got, e := svc.Accept(ctx, f, retry)
		if e != nil {
			return e
		}
		if got.Identity != a.Identity || got.OperationID != a.OperationID {
			t.Fatal("retry allocated a new operation")
		}
		after, e := svc.LockTurn(ctx, f, a.Identity)
		if e != nil {
			return e
		}
		if after.ControlVersion != before.ControlVersion || after.BusinessOutcome != "OPEN" {
			t.Fatal("read mutated turn")
		}
		_, e = svc.FindOriginal(ctx, f, a.IdempotencyKey, ihash("e"))
		if !errors.Is(e, facade.ErrOriginConflict) {
			t.Fatalf("conflicting fingerprint accepted: %v", e)
		}
		return nil
	})
}

func TestNewAdmissionRequiresCanonicalClientIdentityAndExplicitAuthority(t *testing.T) {
	m, svc, s, f, original := fixture(t, "f")
	for _, change := range []struct {
		name   string
		mutate func(*facade.Admission)
	}{
		{"legacy_message_prefix", func(a *facade.Admission) { a.ClientMessageID = iid("message", "f") }},
		{"missing_fence", func(a *facade.Admission) { a.Fence = 0 }},
		{"missing_generation", func(a *facade.Admission) { a.AuthorityGeneration = 0 }},
	} {
		t.Run(change.name, func(t *testing.T) {
			within(t, m, s, func(ctx context.Context) error {
				a := original
				a.IdempotencyKey = "invalid-" + change.name
				a.OperationID = iid("operation", "g")
				a.Identity.TurnID = iid("turn", "g")
				a.Identity.RunID = iid("run", "g")
				a.Identity.CommitKey = iid("commit", "g")
				change.mutate(&a)
				if _, e := svc.Accept(ctx, f, a); !errors.Is(e, facade.ErrInvalid) {
					t.Fatalf("invalid admission accepted: %v", e)
				}
				got, e := svc.FindOriginal(ctx, f, original.IdempotencyKey, original.Identity.InputFingerprint)
				if e != nil {
					return e
				}
				if got.ClientMessageID != original.ClientMessageID {
					t.Fatal("client message identity translated")
				}
				return nil
			})
		})
	}
	_, err := m.Within(context.Background(), s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, "INSERT INTO dreamecho_interaction.turns(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_key,input_fingerprint,idempotency_key,client_message_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'legacy-prefix',$10)", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, iid("turn", "g"), iid("run", "g"), iid("commit", "g"), ihash("a"), iid("message", "f"))
		return e
	})
	var server *pgconn.PgError
	if !errors.As(err, &server) || server.Code != "23514" {
		t.Fatalf("SQL accepted legacy client ID: %v", err)
	}
}
func TestPreparedImmutableAndIncompleteCommitRollsBack(t *testing.T) {
	m, svc, s, f, a := fixture(t, "6")
	p := prepared(t, m, svc, s, f, a, "6")
	within(t, m, s, func(ctx context.Context) error {
		one, e := svc.LockTurn(ctx, f, a.Identity)
		if e != nil {
			return e
		}
		two, e := svc.Prepare(ctx, f, p)
		if e != nil {
			return e
		}
		if one.ControlVersion != two.ControlVersion {
			t.Fatal("identical prepare advanced version")
		}
		changed := p
		changed.CandidateContentHash = ihash("e")
		_, e = svc.Prepare(ctx, f, changed)
		if !errors.Is(e, facade.ErrPreparedImmutable) {
			t.Fatalf("prepared identity mutated: %v", e)
		}
		return nil
	})
	proof := facade.CommitProof{Identity: a.Identity, Prepared: p, ReceiptID: iid("receipt", "6"), SettlementID: iid("settlement", "6"), AuthorityGeneration: 1, WorldRevisionAfter: 1, ReservationVerified: true, WorldVerified: true, SettlementVerified: true}
	_, e := m.Within(context.Background(), s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, "INSERT INTO dreamecho_commerce.user_settlements(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,settlement_id,captured_units,released_units) VALUES($1,$2,$3,$4,$5,$6,$7,$8,0,0)", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, a.Identity.TurnID, a.Identity.RunID, proof.SettlementID); e != nil {
			return e
		}
		_, e := svc.Commit(ctx, f, proof)
		return e
	})
	if e == nil {
		t.Fatal("incomplete cross-module closure committed")
	}
	within(t, m, s, func(ctx context.Context) error {
		snap, e := svc.LockTurn(ctx, f, a.Identity)
		if e != nil {
			return e
		}
		if snap.BusinessOutcome != "OPEN" || snap.Receipt != nil || snap.Prepared == nil {
			t.Fatal("failed closure left partial effects")
		}
		return nil
	})
}
func TestCommitOriginalReceiptBeforeStalePreparedAndNoExternalWrites(t *testing.T) {
	m, svc, s, f, a := fixture(t, "7")
	p := prepared(t, m, svc, s, f, a, "7")
	proof := facade.CommitProof{Identity: a.Identity, Prepared: p, ReceiptID: iid("receipt", "7"), SettlementID: iid("settlement", "7"), AuthorityGeneration: 1, WorldRevisionAfter: 1, ReservationVerified: true, WorldVerified: true, SettlementVerified: true}
	within(t, m, s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		args := []any{s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, a.Identity.TurnID, a.Identity.RunID}
		if _, e := tx.Exec(ctx, "INSERT INTO dreamecho_commerce.user_settlements(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,settlement_id,captured_units,released_units) VALUES($1,$2,$3,$4,$5,$6,$7,$8,0,0)", append(args, proof.SettlementID)...); e != nil {
			return e
		}
		closure, e := svc.Commit(ctx, f, proof)
		if e != nil {
			return e
		}
		if !closure.BranchReleaseRequired || !closure.CommerceClosureRequired || !closure.OutboxRequired {
			t.Fatal("closure lost owning-module obligations")
		}
		var revision uint64
		var active string
		if e = tx.QueryRow(ctx, "SELECT revision,active_turn_id FROM dreamecho_world.branches WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5", args[:5]...).Scan(&revision, &active); e != nil {
			return e
		}
		if revision != 0 || active != a.Identity.TurnID {
			t.Fatal("interaction wrote world")
		}
		if _, e = tx.Exec(ctx, "UPDATE dreamecho_world.branches SET revision=1,active_turn_id=NULL WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5", args[:5]...); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, "INSERT INTO dreamecho_world.events(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,event_id,event_sequence,event_kind,world_revision) VALUES($1,$2,$3,$4,$5,$6,$7,$8,1,'TURN_COMMITTED',1)", append(args, iid("event", "7"))...); e != nil {
			return e
		}
		_, e = tx.Exec(ctx, "INSERT INTO dreamecho_operations.outbox(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,event_id,event_type,schema_version,sequence,attempt) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'dreamecho.world.event_committed.v1',1,1,1)", append(args, iid("event", "7"))...)
		return e
	})
	within(t, m, s, func(ctx context.Context) error {
		retry := proof
		retry.Prepared.Fence = 999
		retry.AuthorityGeneration = 999
		closure, e := svc.Commit(ctx, f, retry)
		if e != nil {
			return e
		}
		if closure.Snapshot.Receipt == nil || closure.Snapshot.Receipt.ReceiptID != proof.ReceiptID || closure.BranchReleaseRequired {
			t.Fatal("terminal replay did not return original receipt")
		}
		return nil
	})
	within(t, m, s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, "SET TRANSACTION READ ONLY"); e != nil {
			return e
		}
		accepted, e := svc.FindByRun(ctx, f, a.Identity.RunID)
		if e != nil {
			return e
		}
		if accepted == nil || accepted.Identity != a.Identity {
			t.Fatal("read-only run lookup lost original identity")
		}
		snap, e := svc.Inspect(ctx, f, accepted.Identity)
		if e != nil {
			return e
		}
		if snap.Receipt == nil || snap.Receipt.ReceiptID != proof.ReceiptID || snap.BusinessOutcome != "COMMITTED" || snap.Accepted.ClientMessageID != a.ClientMessageID {
			t.Fatal("read-only inspection did not return original receipt after branch release")
		}
		return nil
	})
}
func TestAbortRequiresActualCoordinatorEvidenceAndAtomicExternalClosure(t *testing.T) {
	m, svc, s, f, a := fixture(t, "8")
	prepared(t, m, svc, s, f, a, "8")
	var proof facade.NegativeProof
	within(t, m, s, func(ctx context.Context) error {
		snap, e := svc.LockTurn(ctx, f, a.Identity)
		if e != nil {
			return e
		}
		proof = facade.NegativeProof{Identity: a.Identity, DecisionID: iid("decision", "8"), AbortDecisionID: iid("abortdecision", "8"), ReleaseOperationID: iid("operation", "9"), AuthorityEvidenceHash: ihash("e"), AuthorityGeneration: 1, ExpectedControlVersion: snap.ControlVersion, ClosedFence: 1, NextFence: 2}
		_, e = svc.Abort(ctx, f, proof, "CANCELED")
		if !errors.Is(e, facade.ErrProofRequired) {
			t.Fatalf("absence became negative proof: %v", e)
		}
		return nil
	})
	proof.OriginalWriterExcluded = true
	proof.CurrentAuthorityHistoryVerified = true
	proof.NoCommitReceipt = true
	proof.NoCommittedEffects = true
	_, e := m.Within(context.Background(), s, func(ctx context.Context) error { _, e := svc.Abort(ctx, f, proof, "CANCELED"); return e })
	if e == nil {
		t.Fatal("abort committed without branch closure")
	}
	within(t, m, s, func(ctx context.Context) error {
		closure, e := svc.Abort(ctx, f, proof, "CANCELED")
		if e != nil {
			return e
		}
		if closure.Snapshot.Fence != 2 || closure.Snapshot.HeldUnits != 0 {
			t.Fatal("abort did not close old fence")
		}
		tx, _ := platform.Session(ctx)
		_, e = tx.Exec(ctx, "UPDATE dreamecho_world.branches SET active_turn_id=NULL WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND active_turn_id=$6", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, a.Identity.TurnID)
		return e
	})
	within(t, m, s, func(ctx context.Context) error {
		closure, e := svc.Abort(ctx, f, proof, "CANCELED")
		if e != nil {
			return e
		}
		if closure.BranchReleaseRequired || closure.Snapshot.AbortReceipt == nil {
			t.Fatal("abort replay duplicated obligations")
		}
		return nil
	})
	within(t, m, s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, "SET TRANSACTION READ ONLY"); e != nil {
			return e
		}
		snap, e := svc.Inspect(ctx, f, a.Identity)
		if e != nil {
			return e
		}
		if snap.BusinessOutcome != "ABORTED" || snap.AbortReceipt == nil || snap.AbortReceipt.DecisionID != proof.DecisionID || snap.AbortReceipt.ClosedFence != 1 || snap.Fence != 2 {
			t.Fatal("read-only inspection lost original abort evidence")
		}
		return nil
	})
}

func TestInteractionMetadataIsForcedScopedTypedAndAppendOnly(t *testing.T) {
	m, svc, s, f, a := fixture(t, "a")
	within(t, m, s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		for _, table := range []string{"turn_admissions", "prepared_evidence", "commit_evidence", "abort_evidence"} {
			var forced, enabled bool
			if e := tx.QueryRow(ctx, "SELECT relforcerowsecurity,relrowsecurity FROM pg_class WHERE oid=('dreamecho_interaction.'||$1)::regclass", table).Scan(&forced, &enabled); e != nil {
				return e
			}
			if !forced || !enabled {
				t.Fatalf("%s does not force RLS", table)
			}
			var bodies uint64
			if e := tx.QueryRow(ctx, "SELECT count(*) FROM information_schema.columns WHERE table_schema='dreamecho_interaction' AND table_name=$1 AND (data_type IN ('json','jsonb') OR column_name IN ('body','input_text','result_text'))", table).Scan(&bodies); e != nil {
				return e
			}
			if bodies != 0 {
				t.Fatalf("%s copied ungoverned bodies", table)
			}
		}
		return nil
	})
	_, err := m.Within(context.Background(), s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, "UPDATE dreamecho_interaction.turn_admissions SET locale='fr' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID)
		return e
	})
	if err == nil {
		t.Fatal("immutable acceptance metadata changed")
	}
	for _, dimension := range []string{"tenant", "principal", "region", "instance", "branch"} {
		t.Run(dimension, func(t *testing.T) {
			other := s
			switch dimension {
			case "tenant":
				other.TenantID = iid("tenant", "b")
			case "principal":
				other.PrincipalID = iid("principal", "b")
			case "region":
				other.Region = "other-region"
			case "instance":
				other.InstanceID = iid("instance", "b")
			case "branch":
				other.BranchID = iid("branch", "b")
			}
			within(t, m, other, func(ctx context.Context) error {
				if _, e := svc.LockTurn(ctx, f, a.Identity); !errors.Is(e, facade.ErrNotFound) {
					t.Fatalf("borrowed another %s turn: %v", dimension, e)
				}
				original, e := svc.FindOriginal(ctx, f, a.IdempotencyKey, a.Identity.InputFingerprint)
				if e != nil {
					return e
				}
				if original != nil {
					t.Fatalf("borrowed another %s original", dimension)
				}
				byRun, e := svc.FindByRun(ctx, f, a.Identity.RunID)
				if e != nil {
					return e
				}
				if byRun != nil {
					t.Fatalf("read-only lookup borrowed another %s run", dimension)
				}
				if _, e = svc.Inspect(ctx, f, a.Identity); !errors.Is(e, facade.ErrNotFound) {
					t.Fatalf("read-only inspection borrowed another %s turn: %v", dimension, e)
				}
				return nil
			})
		})
	}
}

func TestOriginalIdempotencyCannotAllocateAnotherRegion(t *testing.T) {
	m, svc, s, _, a := fixture(t, "b")
	other := s
	other.Region = "relocated-interaction"
	f := facade.Scope{TenantID: other.TenantID, PrincipalID: other.PrincipalID, Region: other.Region, InstanceID: other.InstanceID, BranchID: other.BranchID}
	_, err := m.Within(context.Background(), other, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, "INSERT INTO dreamecho_identity.principals VALUES($1,$2,$3)", s.TenantID, s.PrincipalID, other.Region); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, "INSERT INTO dreamecho_world.instances(tenant_id,principal_id,region,instance_id) VALUES($1,$2,$3,$4)", s.TenantID, s.PrincipalID, other.Region, s.InstanceID); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, "INSERT INTO dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id) VALUES($1,$2,$3,$4,$5)", s.TenantID, s.PrincipalID, other.Region, s.InstanceID, s.BranchID); e != nil {
			return e
		}
		a.Identity.TurnID = iid("turn", "c")
		a.Identity.RunID = iid("run", "c")
		a.Identity.CommitKey = iid("commit", "c")
		a.OperationID = iid("operation", "c")
		_, e := svc.Accept(ctx, f, a)
		return e
	})
	if !errors.Is(err, facade.ErrOriginConflict) {
		t.Fatalf("region relocation allocated a second original: %v", err)
	}
}

func TestLockedWriterExcludesCompetingTurnTransition(t *testing.T) {
	m, svc, s, f, a := fixture(t, "d")
	locked := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, e := m.Within(context.Background(), s, func(ctx context.Context) error {
			if _, e := svc.LockTurn(ctx, f, a.Identity); e != nil {
				return e
			}
			close(locked)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
		done <- e
	}()
	select {
	case <-locked:
	case e := <-done:
		t.Fatalf("writer failed before lock: %v", e)
	case <-time.After(time.Second):
		t.Fatal("writer did not lock")
	}
	// A plain inspection must succeed while the competing writer retains the
	// original row lock. READ ONLY also rejects hidden FOR UPDATE or updates.
	_, inspectErr := m.Within(context.Background(), s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, "SET TRANSACTION READ ONLY"); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, "SELECT set_config('statement_timeout','100ms',true)"); e != nil {
			return e
		}
		accepted, e := svc.FindByRun(ctx, f, a.Identity.RunID)
		if e != nil {
			return e
		}
		if accepted == nil {
			return errors.New("read-only run lookup missed original")
		}
		snap, e := svc.Inspect(ctx, f, a.Identity)
		if e != nil {
			return e
		}
		if snap.BusinessOutcome != "OPEN" || snap.ControlVersion != 1 || snap.HeldUnits != a.ReservedUnits {
			return errors.New("read-only inspection changed state")
		}
		return nil
	})
	if inspectErr != nil {
		close(release)
		<-done
		t.Fatalf("read-only inspection waited for or changed writer row: %v", inspectErr)
	}
	_, err := m.Within(context.Background(), s, func(ctx context.Context) error { _, e := svc.LockTurn(ctx, f, a.Identity); return e })
	close(release)
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	var server *pgconn.PgError
	if !errors.As(err, &server) || server.Code != "55P03" {
		t.Fatalf("competing writer bypassed lock: %v", err)
	}
	within(t, m, s, func(ctx context.Context) error {
		snap, e := svc.Inspect(ctx, f, a.Identity)
		if e != nil {
			return e
		}
		if snap.BusinessOutcome != "OPEN" || snap.ControlVersion != 1 || snap.HeldUnits != a.ReservedUnits {
			t.Fatal("lock timeout terminalized original")
		}
		return nil
	})
}

func TestPaidCommitPreservesExactCreditUnitsAcrossOwningFacades(t *testing.T) {
	// Credit units intentionally exceed JavaScript's exact integer range while
	// remaining within the frozen exact integer credit domain.
	const reserved uint64 = 9007199254740993
	const captured uint64 = 9007199254740992
	m, svc, s, f, a := fixture(t, "e", reserved)
	p := prepared(t, m, svc, s, f, a, "e")
	billing := commerce.New(commerceadapter.New())
	cs := commerce.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}
	within(t, m, s, func(ctx context.Context) error {
		if _, e := svc.LockTurn(ctx, f, a.Identity); e != nil {
			return e
		}
		settlement, e := billing.Settle(ctx, cs, a.Identity.TurnID, a.Identity.RunID, commerce.CreditUnits(captured))
		if e != nil {
			return e
		}
		closure, e := svc.Commit(ctx, f, facade.CommitProof{Identity: a.Identity, Prepared: p, ReceiptID: iid("receipt", "e"), SettlementID: settlement.ID, AuthorityGeneration: 1, WorldRevisionAfter: 1, CapturedUnits: captured, ReservationVerified: true, WorldVerified: true, SettlementVerified: true})
		if e != nil {
			return e
		}
		if closure.Snapshot.CapturedUnits != captured || closure.Snapshot.ReleasedUnits != 1 || closure.Snapshot.HeldUnits != 0 {
			t.Fatal("interaction rounded exact credits")
		}
		tx, _ := platform.Session(ctx)
		args := []any{s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, a.Identity.TurnID, a.Identity.RunID}
		if _, e = tx.Exec(ctx, "UPDATE dreamecho_world.branches SET revision=1,active_turn_id=NULL WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5", args[:5]...); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, "INSERT INTO dreamecho_world.events(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,event_id,event_sequence,event_kind,world_revision) VALUES($1,$2,$3,$4,$5,$6,$7,$8,1,'TURN_COMMITTED',1)", append(args, iid("event", "e"))...); e != nil {
			return e
		}
		_, e = tx.Exec(ctx, "INSERT INTO dreamecho_operations.outbox(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,event_id,event_type,schema_version,sequence,attempt) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'dreamecho.world.event_committed.v1',1,1,1)", append(args, iid("event", "e"))...)
		return e
	})
	within(t, m, s, func(ctx context.Context) error {
		snap, e := svc.LockTurn(ctx, f, a.Identity)
		if e != nil {
			return e
		}
		if snap.ReservedUnits != reserved || snap.CapturedUnits != captured || snap.ReleasedUnits != 1 || snap.Receipt.CapturedUnits != captured {
			t.Fatal("persisted exact credit closure changed")
		}
		wallet, e := billing.Wallet(ctx, cs, "CRD")
		if e != nil {
			return e
		}
		if wallet.Balance != 1 || wallet.Held != 0 || wallet.Available != 1 {
			t.Fatal("owning commerce facade did not match interaction receipt")
		}
		return nil
	})
}
