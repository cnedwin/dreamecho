//go:build integration

package postgres_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"dreamecho.local/core/internal/memory/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

func lineageID(kind, key string) string {
	digest := sha256.Sum256([]byte(key))
	return "de_" + kind + "_" + hex.EncodeToString(digest[:])[:26]
}

type lineageFixture struct {
	t        *testing.T
	manager  *platform.Manager
	service  *facade.Service
	scope    platform.Scope
	owner    facade.Scope
	identity facade.LineagePlanIdentity
}

func newLineageFixture(t *testing.T) *lineageFixture {
	t.Helper()
	manager, service, scope, owner := memoryFixture(t, "lineage-"+hash(t.Name())[7:23], platform.Options{LockTimeout: 3 * time.Second, StatementTimeout: 30 * time.Second, TransactionTimeout: 40 * time.Second})
	i := facade.LineagePlanIdentity{TurnID: lineageID("turn", t.Name()), RunID: lineageID("run", t.Name()), CommitKey: lineageID("commit", t.Name()), Fence: 1, AuthorityGeneration: 1, PlanRevision: 1}
	f := &lineageFixture{t, manager, service, scope, owner, i}
	f.within(func(ctx context.Context) error { return seedRun(ctx, owner, i.TurnID, i.RunID) })
	return f
}

func (f *lineageFixture) within(fn func(context.Context) error) {
	f.t.Helper()
	k, err := f.manager.Within(context.Background(), f.scope, fn)
	if err != nil || k != platform.Committed {
		f.t.Fatalf("lineage transaction %s: %v", k, err)
	}
}

func (f *lineageFixture) source(ctx context.Context, label string) (facade.SourceRef, error) {
	return f.service.CreateInputSource(ctx, f.owner, facade.InputSource{SourceID: lineageID("source", label), Kind: "message", Text: label, BodyHash: hash(label)})
}

func (f *lineageFixture) plan(ctx context.Context, root string) (facade.LineagePlan, error) {
	ref, err := f.service.ReadSource(ctx, f.owner, root)
	return facade.LineagePlan{Identity: f.identity, CandidateSourceID: lineageID("source", "candidate"), DeliverySourceID: lineageID("source", "delivery"), ContextBindingHash: hash("all-actor-contexts"), Sources: []facade.SourceRef{ref}}, err
}

func (f *lineageFixture) add(ctx context.Context, parent, child string) error {
	return f.service.AddDependency(ctx, f.owner, parent, child)
}

func TestLineageReservationBoundaryGuardsRealPostgres(t *testing.T) {
	for _, dimension := range []string{"nodes", "edges", "fanout", "depth"} {
		for _, allowed := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/allowed=%t", dimension, allowed), func(t *testing.T) {
				f := newLineageFixture(t)
				var plan facade.LineagePlan
				f.within(func(ctx context.Context) error {
					root := ""
					switch dimension {
					case "nodes":
						for n := range 254 {
							if _, e := f.source(ctx, fmt.Sprintf("node-%d", n)); e != nil {
								return e
							}
						}
						for n := range 127 {
							if e := f.add(ctx, lineageID("source", fmt.Sprintf("node-%d", 2*n)), lineageID("source", fmt.Sprintf("node-%d", 2*n+1))); e != nil {
								return e
							}
						}
						root = lineageID("source", "node-0")
						if !allowed {
							ref, e := f.source(ctx, "one-more-node")
							if e != nil {
								return e
							}
							if e = f.add(ctx, root, ref.SourceID); e != nil {
								return e
							}
						}
					case "edges":
						for n := range 64 {
							if _, e := f.source(ctx, fmt.Sprintf("edge-node-%d", n)); e != nil {
								return e
							}
						}
						count := 1021
						if !allowed {
							count++
						}
						for n := range count {
							if e := f.add(ctx, lineageID("source", fmt.Sprintf("edge-node-%d", n/32)), lineageID("source", fmt.Sprintf("edge-node-%d", 32+n%32))); e != nil {
								return e
							}
						}
						root = lineageID("source", "edge-node-32")
					case "fanout":
						ref, e := f.source(ctx, "fanout-root")
						if e != nil {
							return e
						}
						root = ref.SourceID
						count := 30
						if !allowed {
							count++
						}
						for n := range count {
							child, e := f.source(ctx, fmt.Sprintf("fanout-child-%d", n))
							if e != nil {
								return e
							}
							if e = f.add(ctx, root, child.SourceID); e != nil {
								return e
							}
						}
					case "depth":
						count := 30
						if !allowed {
							count++
						}
						for n := 0; n <= count; n++ {
							if _, e := f.source(ctx, fmt.Sprintf("depth-%d", n)); e != nil {
								return e
							}
							if n > 0 {
								if e := f.add(ctx, lineageID("source", fmt.Sprintf("depth-%d", n-1)), lineageID("source", fmt.Sprintf("depth-%d", n))); e != nil {
									return e
								}
							}
						}
						root = lineageID("source", fmt.Sprintf("depth-%d", count))
					}
					var e error
					plan, e = f.plan(ctx, root)
					return e
				})
				var result facade.LineageReservation
				_, err := f.manager.Within(context.Background(), f.scope, func(ctx context.Context) error {
					var e error
					result, e = f.service.ReserveLineage(ctx, f.owner, plan)
					return e
				})
				if allowed {
					if err != nil || result.State != "ACTIVE" {
						t.Fatalf("exact boundary rejected: %+v %v", result, err)
					}
				} else if !errors.Is(err, facade.ErrLineageCapacity) {
					t.Fatalf("over-capacity plan was not rejected: %+v %v", result, err)
				}
			})
		}
	}
}

func simpleLineagePlan(f *lineageFixture) facade.LineagePlan {
	f.t.Helper()
	var plan facade.LineagePlan
	f.within(func(ctx context.Context) error {
		ref, err := f.source(ctx, "root")
		if err != nil {
			return err
		}
		plan, err = f.plan(ctx, ref.SourceID)
		return err
	})
	return plan
}

func TestLineageReservationProtectsCapacityFromDirectSQLAndMaterializesIdempotently(t *testing.T) {
	f := newLineageFixture(t)
	plan := simpleLineagePlan(f)
	root := plan.Sources[0].SourceID
	f.within(func(ctx context.Context) error {
		for n := range 30 {
			child, e := f.source(ctx, fmt.Sprintf("prior-%d", n))
			if e != nil {
				return e
			}
			if e = f.add(ctx, root, child.SourceID); e != nil {
				return e
			}
		}
		_, e := f.source(ctx, "outsider")
		return e
	})
	f.within(func(ctx context.Context) error {
		var e error
		plan, e = f.plan(ctx, root)
		if e != nil {
			return e
		}
		_, e = f.service.ReserveLineage(ctx, f.owner, plan)
		return e
	})
	f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var count int
		if e := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.sources WHERE source_id IN($1,$2)`, plan.CandidateSourceID, plan.DeliverySourceID).Scan(&count); e != nil {
			return e
		}
		if count != 0 {
			t.Fatal("reservation fabricated generated Source/hash/body")
		}
		return nil
	})
	_, err := f.manager.Within(context.Background(), f.scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.dependencies VALUES($1,$2,$3,$4,$5,$6,$7)`, f.owner.TenantID, f.owner.PrincipalID, f.owner.Region, f.owner.InstanceID, f.owner.BranchID, root, lineageID("source", "outsider"))
		return e
	})
	var dbError *pgconn.PgError
	if !errors.As(err, &dbError) || dbError.ConstraintName != "dreamecho_lineage_capacity" {
		t.Fatalf("direct SQL stole reserved fanout capacity: %v", err)
	}
	_, err = f.manager.Within(context.Background(), f.scope, func(ctx context.Context) error { return f.add(ctx, root, lineageID("source", "outsider")) })
	if !errors.Is(err, facade.ErrLineageCapacity) {
		t.Fatalf("async memory writer stole reserved capacity: %v", err)
	}
	f.within(func(ctx context.Context) error {
		for _, artifact := range []struct{ id, kind, text string }{{plan.CandidateSourceID, "context", "actual candidate"}, {plan.DeliverySourceID, "delivery", "actual delivery"}} {
			if _, e := f.service.CreateInputSource(ctx, f.owner, facade.InputSource{SourceID: artifact.id, Kind: artifact.kind, Text: artifact.text, BodyHash: hash(artifact.text)}); e != nil {
				return e
			}
		}
		for _, edge := range [][2]string{{root, plan.CandidateSourceID}, {root, plan.DeliverySourceID}, {plan.CandidateSourceID, plan.DeliverySourceID}} {
			for range 2 {
				if e := f.add(ctx, edge[0], edge[1]); e != nil {
					return e
				}
			}
		}
		replay, e := f.service.ReserveLineage(ctx, f.owner, plan)
		if e != nil {
			return e
		}
		if replay.CandidateSourceID != plan.CandidateSourceID || replay.ContextBindingHash != plan.ContextBindingHash || len(replay.Sources) != 1 || replay.Sources[0] != plan.Sources[0] {
			t.Fatal("original frozen source certificates changed")
		}
		tx, _ := platform.Session(ctx)
		var edges int
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.dependencies`).Scan(&edges); e != nil {
			return e
		}
		if edges != 33 {
			t.Fatalf("materialization duplicated or lost lineage: %d", edges)
		}
		return nil
	})
}

func TestLineageReservationRejectsChangedPlanAndClosureWithoutOriginalReceipt(t *testing.T) {
	f := newLineageFixture(t)
	plan := simpleLineagePlan(f)
	f.within(func(ctx context.Context) error { _, e := f.service.ReserveLineage(ctx, f.owner, plan); return e })
	for _, field := range []string{"context", "candidate", "delivery", "fence", "generation"} {
		t.Run(field, func(t *testing.T) {
			changed := plan
			switch field {
			case "context":
				changed.ContextBindingHash = hash("other-context")
			case "candidate":
				changed.CandidateSourceID = lineageID("source", "other-candidate")
			case "delivery":
				changed.DeliverySourceID = lineageID("source", "other-delivery")
			case "fence":
				changed.Identity.Fence++
			case "generation":
				changed.Identity.AuthorityGeneration++
			}
			_, e := f.manager.Within(context.Background(), f.scope, func(ctx context.Context) error { _, e := f.service.ReserveLineage(ctx, f.owner, changed); return e })
			if !errors.Is(e, facade.ErrConflict) {
				t.Fatalf("changed %s borrowed original capacity: %v", field, e)
			}
		})
	}
	for _, outcome := range []string{"COMMITTED", "ABORTED"} {
		_, e := f.manager.Within(context.Background(), f.scope, func(ctx context.Context) error {
			return f.service.CloseLineage(ctx, f.owner, facade.LineageCloseCommand{Identity: plan.Identity, Outcome: outcome})
		})
		if !errors.Is(e, facade.ErrConflict) {
			t.Fatalf("%s closed without durable original receipt: %v", outcome, e)
		}
	}
	_, e := f.manager.Within(context.Background(), f.scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_memory.lineage_plans SET state='ABORTED'`)
		return e
	})
	var dbError *pgconn.PgError
	if !errors.As(e, &dbError) || dbError.Code != "23514" {
		t.Fatalf("direct SQL closed live reservation: %v", e)
	}
	f.within(func(ctx context.Context) error {
		r, e := f.service.InspectLineage(ctx, f.owner, plan.Identity)
		if e == nil && r.State != "ACTIVE" {
			t.Fatal("rejected closure changed reservation")
		}
		return e
	})
}

func TestLineageReservationMetadataSurvivesSourceErasureAndRLS(t *testing.T) {
	f := newLineageFixture(t)
	plan := simpleLineagePlan(f)
	f.within(func(ctx context.Context) error {
		if _, e := f.service.ReserveLineage(ctx, f.owner, plan); e != nil {
			return e
		}
		if e := f.service.EraseSource(ctx, f.owner, plan.Sources[0].SourceID); e != nil {
			return e
		}
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_memory.governance_controls SET read_ready=false,generation_ready=false`)
		return e
	})
	f.within(func(ctx context.Context) error {
		r, e := f.service.InspectLineage(ctx, f.owner, plan.Identity)
		if e != nil {
			return e
		}
		if r.State != "ACTIVE" || len(r.Sources) != 1 {
			t.Fatal("erasure destroyed immutable metadata")
		}
		return nil
	})
	_, e := f.manager.Within(context.Background(), f.scope, func(ctx context.Context) error {
		return f.service.CloseLineage(ctx, f.owner, facade.LineageCloseCommand{Identity: plan.Identity, Outcome: "ABORTED"})
	})
	if !errors.Is(e, facade.ErrConflict) || errors.Is(e, facade.ErrBlocked) {
		t.Fatalf("closure used governed body authorization instead of terminal metadata: %v", e)
	}
	foreign := f.scope
	foreign.PrincipalID = alternate("principal")
	_, e = f.manager.Within(context.Background(), foreign, func(ctx context.Context) error {
		_, e := f.service.InspectLineage(ctx, f.owner, plan.Identity)
		return e
	})
	if !errors.Is(e, facade.ErrNotFound) {
		t.Fatalf("foreign principal read original plan: %v", e)
	}
	_, e = f.manager.Within(context.Background(), f.scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `SET LOCAL ROLE dreamecho_runtime`); e != nil {
			return e
		}
		var count int
		return tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.lineage_plans`).Scan(&count)
	})
	var dbError *pgconn.PgError
	if !errors.As(e, &dbError) || dbError.Code != "42501" {
		t.Fatalf("runtime read private reservation metadata: %v", e)
	}
}

func TestLineageReservationConcurrentSamePlanUsesOneDurableGraph(t *testing.T) {
	f := newLineageFixture(t)
	plan := simpleLineagePlan(f)
	start := make(chan struct{})
	results := make(chan error, 8)
	var group sync.WaitGroup
	for range 8 {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			_, e := f.manager.Within(context.Background(), f.scope, func(ctx context.Context) error { _, e := f.service.ReserveLineage(ctx, f.owner, plan); return e })
			results <- e
		}()
	}
	close(start)
	group.Wait()
	close(results)
	for e := range results {
		if e != nil {
			t.Fatal(e)
		}
	}
	f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var plans, edges int
		if e := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.lineage_plans`).Scan(&plans); e != nil {
			return e
		}
		if e := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.lineage_graph($1,$2,$3,$4,$5)`, f.owner.TenantID, f.owner.PrincipalID, f.owner.Region, f.owner.InstanceID, f.owner.BranchID).Scan(&edges); e != nil {
			return e
		}
		if plans != 1 || edges != 3 {
			t.Fatalf("same operation oversubscribed graph: plans=%d edges=%d", plans, edges)
		}
		return nil
	})
}

func TestLineageDependencyWriterLocksBranchBeforeAnySourceRow(t *testing.T) {
	f := newLineageFixture(t)
	plan := simpleLineagePlan(f)
	f.within(func(ctx context.Context) error { _, e := f.source(ctx, "concurrent-child"); return e })
	pid := make(chan int, 1)
	done := make(chan error, 1)
	f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `SELECT dreamecho_memory.lock_lineage_scope($1,$2,$3,$4,$5)`, f.owner.TenantID, f.owner.PrincipalID, f.owner.Region, f.owner.InstanceID, f.owner.BranchID); e != nil {
			return e
		}
		go func() {
			_, e := f.manager.Within(context.Background(), f.scope, func(worker context.Context) error {
				session, _ := platform.Session(worker)
				var backend int
				if e := session.QueryRow(worker, `SELECT pg_backend_pid()`).Scan(&backend); e != nil {
					return e
				}
				pid <- backend
				return f.add(worker, plan.Sources[0].SourceID, lineageID("source", "concurrent-child"))
			})
			done <- e
		}()
		backend := <-pid
		deadline := time.Now().Add(2 * time.Second)
		blocked := false
		for time.Now().Before(deadline) {
			if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_locks WHERE pid=$1 AND NOT granted)`, backend).Scan(&blocked); e != nil {
				return e
			}
			if blocked {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		if !blocked {
			t.Fatal("concurrent dependency writer did not serialize on scope")
		}
		// If the writer grabbed Source first, this lock upgrade would fail NOWAIT.
		_, e := tx.Exec(ctx, `SELECT source_id FROM dreamecho_memory.sources WHERE source_id=$1 FOR UPDATE NOWAIT`, plan.Sources[0].SourceID)
		return e
	})
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("lineage writer deadlocked after branch release")
	}
}

// Storage fixture for a free, known aborted turn. PostgreSQL's existing closure
// constraints still validate the atomic original receipt, fence and run state;
// Core's independent authority/ledger decisions are tested in operations.
func persistLineageStorageAbort(ctx context.Context, f *lineageFixture) error {
	tx, _ := platform.Session(ctx)
	if _, e := tx.Exec(ctx, `UPDATE dreamecho_interaction.turn_controls SET business_outcome='ABORTED',execution_fence=2 WHERE turn_id=$1`, f.identity.TurnID); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `UPDATE dreamecho_interaction.runs SET execution_status='FAILED' WHERE turn_id=$1`, f.identity.TurnID); e != nil {
		return e
	}
	_, e := tx.Exec(ctx, `INSERT INTO dreamecho_interaction.abort_decision_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,abort_decision_id,commit_key,reason,release_operation_id,closed_fence) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'FAILED',$10,2)`, f.owner.TenantID, f.owner.PrincipalID, f.owner.Region, f.owner.InstanceID, f.owner.BranchID, f.identity.TurnID, f.identity.RunID, lineageID("abortdecision", f.t.Name()), f.identity.CommitKey, lineageID("operation", f.t.Name()))
	return e
}

func TestLineageAbortClosureIsAtomicAndSurvivesBlockedBodyReads(t *testing.T) {
	f := newLineageFixture(t)
	plan := simpleLineagePlan(f)
	f.within(func(ctx context.Context) error {
		if _, e := f.service.ReserveLineage(ctx, f.owner, plan); e != nil {
			return e
		}
		if _, e := f.service.CreateInputSource(ctx, f.owner, facade.InputSource{SourceID: plan.CandidateSourceID, Kind: "context", Text: "real partial candidate", BodyHash: hash("real partial candidate")}); e != nil {
			return e
		}
		return f.add(ctx, plan.Sources[0].SourceID, plan.CandidateSourceID)
	})
	knowledge, err := f.manager.Within(context.Background(), f.scope, func(ctx context.Context) error { return persistLineageStorageAbort(ctx, f) })
	var dbError *pgconn.PgError
	if knowledge != platform.KnownNotCommitted || !errors.As(err, &dbError) || dbError.Code != "23514" {
		t.Fatalf("terminal turn committed without closing original capacity: %s %v", knowledge, err)
	}
	f.within(func(ctx context.Context) error {
		r, e := f.service.InspectLineage(ctx, f.owner, plan.Identity)
		if e != nil {
			return e
		}
		if r.State != "ACTIVE" {
			t.Fatal("failed terminal transaction released capacity")
		}
		if e = f.service.EraseSource(ctx, f.owner, plan.Sources[0].SourceID); e != nil {
			return e
		}
		tx, _ := platform.Session(ctx)
		_, e = tx.Exec(ctx, `UPDATE dreamecho_memory.governance_controls SET read_ready=false,generation_ready=false`)
		return e
	})
	f.within(func(ctx context.Context) error {
		if e := persistLineageStorageAbort(ctx, f); e != nil {
			return e
		}
		for range 2 {
			if e := f.service.CloseLineage(ctx, f.owner, facade.LineageCloseCommand{Identity: plan.Identity, Outcome: "ABORTED"}); e != nil {
				return e
			}
		}
		return nil
	})
	f.within(func(ctx context.Context) error {
		r, e := f.service.InspectLineage(ctx, f.owner, plan.Identity)
		if e != nil {
			return e
		}
		if r.State != "ABORTED" || len(r.Sources) != 1 {
			t.Fatal("original abort lost immutable certificates")
		}
		tx, _ := platform.Session(ctx)
		var actual, virtual int
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.dependencies`).Scan(&actual); e != nil {
			return e
		}
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.lineage_graph($1,$2,$3,$4,$5)`, f.owner.TenantID, f.owner.PrincipalID, f.owner.Region, f.owner.InstanceID, f.owner.BranchID).Scan(&virtual); e != nil {
			return e
		}
		if actual != 1 || virtual != 1 {
			t.Fatalf("abort truncated lineage or retained unused capacity: actual=%d virtual=%d", actual, virtual)
		}
		return nil
	})
}

func TestLineageSourceCreationLocksBranchBeforeProjectionClock(t *testing.T) {
	f := newLineageFixture(t)
	plan := simpleLineagePlan(f)
	pid := make(chan int, 1)
	done := make(chan error, 1)
	_, ownerError := f.manager.Within(context.Background(), f.scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `SELECT dreamecho_memory.lock_lineage_scope($1,$2,$3,$4,$5)`, f.owner.TenantID, f.owner.PrincipalID, f.owner.Region, f.owner.InstanceID, f.owner.BranchID); e != nil {
			return e
		}
		go func() {
			_, e := f.manager.Within(context.Background(), f.scope, func(worker context.Context) error {
				session, _ := platform.Session(worker)
				var backend int
				if e := session.QueryRow(worker, `SELECT pg_backend_pid()`).Scan(&backend); e != nil {
					return e
				}
				pid <- backend
				child, e := f.source(worker, "new-async-source")
				if e != nil {
					return e
				}
				return f.add(worker, plan.Sources[0].SourceID, child.SourceID)
			})
			done <- e
		}()
		backend := <-pid
		deadline := time.Now().Add(2 * time.Second)
		blocked := false
		for time.Now().Before(deadline) {
			if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_locks WHERE pid=$1 AND NOT granted)`, backend).Scan(&blocked); e != nil {
				return e
			}
			if blocked {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		if !blocked {
			return errors.New("async source writer never serialized with branch owner")
		}
		// Source creation fires the scoped projection clock. Grabbing that clock
		// before waiting for the branch would invert Core's branch -> clock order.
		_, e := tx.Exec(ctx, `SELECT head FROM dreamecho_memory.projection_clocks FOR UPDATE NOWAIT`)
		return e
	})
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("async source writer did not finish after scope unlock")
	}
	if ownerError != nil {
		t.Fatalf("async source writer held projection clock while waiting for branch: %v", ownerError)
	}
}

func TestLineagePermissionWriterLocksBranchBeforeSourceRows(t *testing.T) {
	for _, mode := range []string{"go_grant", "sql_grant", "sql_source_update", "sql_grant_update", "sql_grant_delete"} {
		t.Run(mode, func(t *testing.T) {
			f := newLineageFixture(t)
			plan := simpleLineagePlan(f)
			if mode == "sql_grant_update" || mode == "sql_grant_delete" {
				f.within(func(ctx context.Context) error {
					return f.service.GrantSource(ctx, f.owner, facade.SourceGrant{GrantID: lineageID("record", t.Name()), SourceID: plan.Sources[0].SourceID, SourceRevision: 1, ObserverID: id("character"), Purpose: "character_response", Permission: "generation.use", ValidUntil: time.Now().Add(time.Hour)})
				})
			}
			pid := make(chan int, 1)
			done := make(chan error, 1)
			_, ownerError := f.manager.Within(context.Background(), f.scope, func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				if _, e := tx.Exec(ctx, `SELECT dreamecho_memory.lock_lineage_scope($1,$2,$3,$4,$5)`, f.owner.TenantID, f.owner.PrincipalID, f.owner.Region, f.owner.InstanceID, f.owner.BranchID); e != nil {
					return e
				}
				go func() {
					_, e := f.manager.Within(context.Background(), f.scope, func(worker context.Context) error {
						session, _ := platform.Session(worker)
						var backend int
						if e := session.QueryRow(worker, `SELECT pg_backend_pid()`).Scan(&backend); e != nil {
							return e
						}
						pid <- backend
						if mode == "go_grant" {
							return f.service.GrantSource(worker, f.owner, facade.SourceGrant{GrantID: lineageID("record", t.Name()), SourceID: plan.Sources[0].SourceID, SourceRevision: 1, ObserverID: id("character"), Purpose: "character_response", Permission: "generation.use", ValidUntil: time.Now().Add(time.Hour)})
						}
						if mode == "sql_source_update" {
							if _, e := session.Exec(worker, `UPDATE dreamecho_memory.sources SET lifecycle='ACTIVE' WHERE source_id=$1`, plan.Sources[0].SourceID); e != nil {
								return e
							}
							_, e := session.Exec(worker, `SELECT dreamecho_memory.lock_lineage_scope($1,$2,$3,$4,$5)`, f.owner.TenantID, f.owner.PrincipalID, f.owner.Region, f.owner.InstanceID, f.owner.BranchID)
							return e
						}
						if mode == "sql_grant_update" {
							_, e := session.Exec(worker, `UPDATE dreamecho_memory.source_grants SET valid_until=$1 WHERE record_id=$2`, time.Now().Add(2*time.Hour), lineageID("record", t.Name()))
							return e
						}
						if mode == "sql_grant_delete" {
							_, e := session.Exec(worker, `DELETE FROM dreamecho_memory.source_grants WHERE record_id=$1`, lineageID("record", t.Name()))
							return e
						}
						_, e := session.Exec(worker, `INSERT INTO dreamecho_memory.source_grants(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,permission,valid_until,permission_epoch) VALUES($1,$2,$3,$4,$5,$6,$7,1,$8,'character_response','generation.use',$9,0)`, f.owner.TenantID, f.owner.PrincipalID, f.owner.Region, f.owner.InstanceID, f.owner.BranchID, lineageID("grant", t.Name()), plan.Sources[0].SourceID, id("character"), time.Now().Add(time.Hour))
						return e
					})
					done <- e
				}()
				backend := <-pid
				deadline := time.Now().Add(2 * time.Second)
				blocked := false
				for time.Now().Before(deadline) {
					if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_locks WHERE pid=$1 AND NOT granted)`, backend).Scan(&blocked); e != nil {
						return e
					}
					if blocked {
						break
					}
					time.Sleep(5 * time.Millisecond)
				}
				if !blocked {
					return errors.New("permission writer did not serialize with scope owner")
				}
				_, e := tx.Exec(ctx, `SELECT source_id FROM dreamecho_memory.sources WHERE source_id=$1 FOR UPDATE NOWAIT`, plan.Sources[0].SourceID)
				return e
			})
			select {
			case e := <-done:
				if e != nil {
					t.Fatal(e)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("permission writer deadlocked after branch release")
			}
			if ownerError != nil {
				t.Fatalf("permission writer locked Source before waiting for branch: %v", ownerError)
			}
		})
	}
}

func TestLineageMetadataAndSourceReadsAvoidBranchWriteLock(t *testing.T) {
	f := newLineageFixture(t)
	plan := simpleLineagePlan(f)
	f.within(func(ctx context.Context) error { _, e := f.service.ReserveLineage(ctx, f.owner, plan); return e })
	done := make(chan error, 1)
	f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `SELECT dreamecho_memory.lock_lineage_scope($1,$2,$3,$4,$5)`, f.owner.TenantID, f.owner.PrincipalID, f.owner.Region, f.owner.InstanceID, f.owner.BranchID); e != nil {
			return e
		}
		go func() {
			_, e := f.manager.Within(context.Background(), f.scope, func(reader context.Context) error {
				if _, e := f.service.InspectLineage(reader, f.owner, plan.Identity); e != nil {
					return e
				}
				if _, e := f.service.ReadSourceBody(reader, f.owner, plan.Sources[0].SourceID); e != nil {
					return e
				}
				_, e := f.service.ReadGovernanceStatus(reader, f.owner)
				return e
			})
			done <- e
		}()
		select {
		case e := <-done:
			return e
		case <-time.After(time.Second):
			return errors.New("pure memory read waited for exclusive branch owner")
		}
	})
}
