//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	worldadapter "dreamecho.local/core/internal/world/adapters/postgres"
	"dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

func owner(s platform.Scope) facade.OwnerScope {
	return facade.OwnerScope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}
}

func TestWorldConcurrentCreationClaimsOneOriginal(t *testing.T) {
	pool := worldPool(t)
	m, _ := platform.NewManager(pool, platform.DefaultOptions())
	service := facade.NewService(worldadapter.NewRepository())
	s := worldScope()
	s.Region = "creation-concurrent"
	seedCreationPrincipal(t, m, s)
	command := creation(t, s)
	type result struct {
		receipt facade.CreationReceipt
		err     error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	var ready sync.WaitGroup
	ready.Add(2)
	for n := 0; n < 2; n++ {
		go func(n int) {
			current := s
			c := command
			if n == 1 {
				current.InstanceID = "de_instance_" + strings.Repeat("8", 26)
				current.BranchID = "de_branch_" + strings.Repeat("8", 26)
				c.InstanceID = current.InstanceID
				c.RootBranchID = current.BranchID
			}
			ready.Done()
			<-start
			var got facade.CreationReceipt
			_, err := m.Within(context.Background(), current, func(ctx context.Context) error {
				var e error
				got, e = service.CreateWorld(ctx, owner(current), c)
				return e
			})
			results <- result{got, err}
		}(n)
	}
	ready.Wait()
	close(start)
	first, second := <-results, <-results
	if first.err != nil || second.err != nil {
		t.Fatalf("concurrent admission failed: %v %v", first.err, second.err)
	}
	if first.receipt.Replayed == second.receipt.Replayed || first.receipt.Instance != second.receipt.Instance || string(first.receipt.CompatibilityJSON) != string(second.receipt.CompatibilityJSON) {
		t.Fatal("two competing keys did not converge on one durable original")
	}
}

func TestWorldDiscoveryProjectionFollowsProvisionalCommitAndRollback(t *testing.T) {
	pool := worldPool(t)
	m, _ := platform.NewManager(pool, platform.DefaultOptions())
	service := facade.NewService(worldadapter.NewRepository())
	s := worldScope()
	s.Region = "creation-catalog"
	seedCreationPrincipal(t, m, s)
	command := creation(t, s)
	var original facade.CreationReceipt
	_, err := m.Within(context.Background(), s, func(ctx context.Context) error {
		var e error
		original, e = service.CreateWorld(ctx, owner(s), command)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("abort before cross-module closure")
	_, err = m.Within(context.Background(), s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, "INSERT INTO dreamecho_interaction.turns(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,input_fingerprint,commit_key) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, worldID("turn"), worldID("run"), "sha256:"+strings.Repeat("2", 64), worldID("commit")); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, "INSERT INTO dreamecho_interaction.runs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) VALUES($1,$2,$3,$4,$5,$6,$7)", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, worldID("turn"), worldID("run")); e != nil {
			return e
		}
		if e := service.SetActiveTurn(ctx, publicScope(s), 0, "", worldID("turn")); e != nil {
			return e
		}
		approved, e := service.ValidateAction(ctx, publicScope(s), facade.Intent{Kind: "say", Text: "A public observation"}, facade.Proposal{})
		if e != nil {
			return e
		}
		if _, e = service.CommitApproved(ctx, publicScope(s), facade.CommitCommand{ExpectedRevision: 0, TurnID: worldID("turn"), RunID: worldID("run"), EventID: worldID("event"), Approved: approved}); e != nil {
			return e
		}
		current, e := service.FindWorld(ctx, owner(s), s.InstanceID)
		if e != nil {
			return e
		}
		if current.Revision != 1 || !current.CreatedAt.Equal(original.Instance.CreatedAt) || !current.UpdatedAt.After(original.Instance.UpdatedAt) {
			t.Fatal("catalog failed to follow actual provisional world commit")
		}
		recovered, e := service.InspectCreation(ctx, owner(s), command.IdempotencyKey, command.RequestFingerprint)
		if e != nil {
			return e
		}
		if recovered.Instance != original.Instance {
			t.Fatal("creation receipt changed after world advanced")
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	_, err = m.Within(context.Background(), s, func(ctx context.Context) error {
		current, e := service.FindWorld(ctx, owner(s), s.InstanceID)
		if e != nil {
			return e
		}
		if current != original.Instance {
			t.Fatal("catalog advanced after rolled-back world commit")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.Within(context.Background(), s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, "UPDATE dreamecho_world.instance_catalog SET current_revision=20 WHERE instance_id=$1", s.InstanceID)
		return e
	})
	if err == nil {
		t.Fatal("catalog invented a root branch revision")
	}
}
func creation(t *testing.T, s platform.Scope) facade.CreateWorldCommand {
	t.Helper()
	request, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "CreateWorldInstanceRequest.json"))
	if err != nil {
		t.Fatal(err)
	}
	response, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "CreateWorldInstanceResponse.json"))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Compatibility json.RawMessage `json:"compatibility"`
	}
	if err = json.Unmarshal(response, &envelope); err != nil {
		t.Fatal(err)
	}
	fingerprint, err := worldadapter.CreationFingerprint(request)
	if err != nil {
		t.Fatal(err)
	}
	return facade.CreateWorldCommand{IdempotencyKey: "creation_key_" + s.Region, RequestFingerprint: fingerprint, RequestJSON: request, InstanceID: s.InstanceID, RootBranchID: s.BranchID, PublishedContentVersion: "sha256:" + strings.Repeat("a", 64), Locale: "en-US", Setup: scopedFixture(), CompatibilityJSON: envelope.Compatibility}
}
func seedCreationPrincipal(t *testing.T, m *platform.Manager, s platform.Scope) {
	t.Helper()
	_, err := m.Within(context.Background(), s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, "INSERT INTO dreamecho_identity.principals(tenant_id,principal_id,region) VALUES($1,$2,$3)", s.TenantID, s.PrincipalID, s.Region)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
}
func TestWorldCreationReceiptIsDurableExactAndOwnerDiscoverable(t *testing.T) {
	pool := worldPool(t)
	m, _ := platform.NewManager(pool, platform.DefaultOptions())
	service := facade.NewService(worldadapter.NewRepository())
	s := worldScope()
	s.Region = "creation-owner"
	seedCreationPrincipal(t, m, s)
	command := creation(t, s)
	var original facade.CreationReceipt
	_, err := m.Within(context.Background(), s, func(ctx context.Context) error {
		var e error
		original, e = service.CreateWorld(ctx, owner(s), command)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	if original.Replayed || original.Instance.Revision != 0 || original.Instance.CreatedAt.IsZero() || !original.Instance.CreatedAt.Equal(original.Instance.UpdatedAt) {
		t.Fatalf("invalid durable initial receipt: %+v", original)
	}
	time.Sleep(2 * time.Millisecond)
	discoveryScope := s
	discoveryScope.InstanceID = ""
	discoveryScope.BranchID = ""
	_, err = m.Within(context.Background(), discoveryScope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, "SET TRANSACTION READ ONLY"); e != nil {
			return e
		}
		got, e := service.FindWorld(ctx, owner(s), s.InstanceID)
		if e != nil {
			return e
		}
		if got.InstanceID != s.InstanceID || !got.CreatedAt.Equal(original.Instance.CreatedAt) {
			t.Fatal("owner discovery changed immutable identity")
		}
		located, e := service.LocateBranch(ctx, owner(s), s.BranchID)
		if e != nil {
			return e
		}
		if located.InstanceID != s.InstanceID || located.BranchID != s.BranchID {
			t.Fatal("bad branch locator")
		}
		replay, e := service.InspectCreation(ctx, owner(s), command.IdempotencyKey, command.RequestFingerprint)
		if e != nil {
			return e
		}
		if !replay.Replayed || replay.Instance != original.Instance || string(replay.CompatibilityJSON) != string(original.CompatibilityJSON) {
			t.Fatal("read-only original recovery was not exact")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	alternate := command
	alternate.InstanceID = "de_instance_" + strings.Repeat("5", 26)
	alternate.RootBranchID = "de_branch_" + strings.Repeat("5", 26)
	alternate.CompatibilityJSON = []byte(`{"status":"changed"}`)
	alternateScope := s
	alternateScope.InstanceID = alternate.InstanceID
	alternateScope.BranchID = alternate.RootBranchID
	_, err = m.Within(context.Background(), alternateScope, func(ctx context.Context) error {
		got, e := service.CreateWorld(ctx, owner(s), alternate)
		if e != nil {
			return e
		}
		if !got.Replayed || got.Instance != original.Instance || string(got.CompatibilityJSON) != string(original.CompatibilityJSON) {
			t.Fatal("replay bought another instance or refreshed compatibility")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.Within(context.Background(), discoveryScope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var count int
		if e := tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_world.instance_catalog WHERE tenant_id=$1 AND principal_id=$2 AND region=$3", s.TenantID, s.PrincipalID, s.Region).Scan(&count); e != nil {
			return e
		}
		if count != 1 {
			t.Fatalf("duplicate worlds: %d", count)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestWorldCreationBindingCrossRegionAndRLS(t *testing.T) {
	pool := worldPool(t)
	m, _ := platform.NewManager(pool, platform.DefaultOptions())
	service := facade.NewService(worldadapter.NewRepository())
	s := worldScope()
	s.Region = "creation-isolation"
	seedCreationPrincipal(t, m, s)
	command := creation(t, s)
	_, err := m.Within(context.Background(), s, func(ctx context.Context) error { _, e := service.CreateWorld(ctx, owner(s), command); return e })
	if err != nil {
		t.Fatal(err)
	}
	changed := command
	var raw map[string]any
	_ = json.Unmarshal(changed.RequestJSON, &raw)
	raw["locale"] = "ja-JP"
	changed.RequestJSON, _ = json.Marshal(raw)
	changed.Locale = "ja-JP"
	changed.RequestFingerprint, _ = worldadapter.CreationFingerprint(changed.RequestJSON)
	_, err = m.Within(context.Background(), s, func(ctx context.Context) error { _, e := service.CreateWorld(ctx, owner(s), changed); return e })
	if !errors.Is(err, facade.ErrConflict) {
		t.Fatalf("same key accepted different body: %v", err)
	}
	forged := command
	forged.Locale = "ja-JP"
	_, err = m.Within(context.Background(), s, func(ctx context.Context) error { _, e := service.CreateWorld(ctx, owner(s), forged); return e })
	if !errors.Is(err, facade.ErrInvalid) {
		t.Fatalf("typed fields escaped request binding: %v", err)
	}
	otherRegion := s
	otherRegion.Region = "creation-region-b"
	seedCreationPrincipal(t, m, otherRegion)
	_, err = m.Within(context.Background(), otherRegion, func(ctx context.Context) error {
		_, e := service.CreateWorld(ctx, owner(otherRegion), command)
		return e
	})
	if !errors.Is(err, facade.ErrConflict) {
		t.Fatalf("same principal key duplicated across region: %v", err)
	}
	for _, dimension := range []string{"tenant", "principal", "region"} {
		t.Run(dimension, func(t *testing.T) {
			stranger := s
			stranger.InstanceID = ""
			stranger.BranchID = ""
			switch dimension {
			case "tenant":
				stranger.TenantID = "de_tenant_" + strings.Repeat("7", 26)
			case "principal":
				stranger.PrincipalID = "de_principal_" + strings.Repeat("7", 26)
			case "region":
				stranger.Region = "not-owner-region"
			}
			_, e := m.Within(context.Background(), stranger, func(ctx context.Context) error {
				if _, e := service.FindWorld(ctx, owner(stranger), s.InstanceID); !errors.Is(e, facade.ErrNotFound) {
					t.Fatalf("%s obtained world: %v", dimension, e)
				}
				if _, e := service.LocateBranch(ctx, owner(stranger), s.BranchID); !errors.Is(e, facade.ErrNotFound) {
					t.Fatalf("%s obtained branch: %v", dimension, e)
				}
				if _, e := service.InspectCreation(ctx, owner(stranger), command.IdempotencyKey, command.RequestFingerprint); !errors.Is(e, facade.ErrNotFound) {
					t.Fatalf("%s obtained original: %v", dimension, e)
				}
				return nil
			})
			if e != nil {
				t.Fatal(e)
			}
		})
	}
}

func TestWorldCreationRollsBackClaimAndRejectsProductionWithoutContentProof(t *testing.T) {
	pool := worldPool(t)
	m, _ := platform.NewManager(pool, platform.DefaultOptions())
	service := facade.NewService(worldadapter.NewRepository())
	s := worldScope()
	s.Region = "creation-rollback"
	seedCreationPrincipal(t, m, s)
	command := creation(t, s)
	sentinel := errors.New("transaction rejected")
	_, err := m.Within(context.Background(), s, func(ctx context.Context) error {
		if _, e := service.CreateWorld(ctx, owner(s), command); e != nil {
			return e
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	_, err = m.Within(context.Background(), s, func(ctx context.Context) error {
		if _, e := service.InspectCreation(ctx, owner(s), command.IdempotencyKey, command.RequestFingerprint); !errors.Is(e, facade.ErrNotFound) {
			t.Fatalf("rolled-back claim remained: %v", e)
		}
		command.Setup.DevelopmentFixture = false
		command.Setup.WorldVersionID = worldID("version")
		if _, e := service.CreateWorld(ctx, owner(s), command); !errors.Is(e, facade.ErrUnavailable) {
			t.Fatalf("unproven production content admitted: %v", e)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
