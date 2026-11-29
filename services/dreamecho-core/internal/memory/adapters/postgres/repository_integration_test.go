//go:build integration

package postgres_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	adapter "dreamecho.local/core/internal/memory/adapters/postgres"
	"dreamecho.local/core/internal/memory/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func id(kind string) string        { return "de_" + kind + "_" + strings.Repeat("m", 26) }
func alternate(kind string) string { return "de_" + kind + "_" + strings.Repeat("n", 26) }
func hash(body string) string {
	v := sha256.Sum256([]byte(body))
	return "sha256:" + hex.EncodeToString(v[:])
}
func memoryFixture(t *testing.T, region string, customOptions ...platform.Options) (*platform.Manager, *facade.Service, platform.Scope, facade.Scope) {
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
	options := platform.DefaultOptions()
	if len(customOptions) == 1 {
		options = customOptions[0]
	}
	manager, err := platform.NewManager(pool, options)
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
	service := facade.NewService(adapter.NewRepository(validator))
	scope := platform.Scope{TenantID: id("tenant"), PrincipalID: id("principal"), Region: region, InstanceID: id("instance"), BranchID: id("branch"), ObserverID: id("character")}
	s := facade.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region, InstanceID: scope.InstanceID, BranchID: scope.BranchID}
	// Provision fixture rows before starting the unchanged application-budget UOWs.
	bootstrapOptions := platform.DefaultOptions()
	bootstrapOptions.TransactionTimeout = 10 * time.Second
	bootstrap, err := platform.NewManager(pool, bootstrapOptions)
	if err != nil {
		t.Fatal(err)
	}
	_, err = bootstrap.Within(context.Background(), scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, "INSERT INTO dreamecho_identity.principals VALUES($1,$2,$3)", s.TenantID, s.PrincipalID, s.Region); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, "INSERT INTO dreamecho_world.instances(tenant_id,principal_id,region,instance_id) VALUES($1,$2,$3,$4)", s.TenantID, s.PrincipalID, s.Region, s.InstanceID); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, "INSERT INTO dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id) VALUES($1,$2,$3,$4,$5)", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID); e != nil {
			return e
		}
		return service.InitializeGovernance(ctx, s)
	})
	if err != nil {
		t.Fatal(err)
	}
	return manager, service, scope, s
}
func makeCompile(s facade.Scope, contextID string) facade.CompileCommand {
	return facade.CompileCommand{ContextID: contextID, RunID: id("run"), TurnID: id("turn"), SceneID: id("scene"), Role: "actor", Projection: "private", ObserverID: id("character"), Purpose: "story_generation", PolicyVersion: hash("policy"), BudgetVersion: hash("budget"), ParticipantCharacterIDs: []string{id("character")}, World: facade.WorldPerception{SceneID: id("scene"), AllowedActions: []string{"say"}}, MaxBytes: 262144}
}
func TestGovernanceStatusRemainsBodylessDuringErasureBarrier(t *testing.T) {
	manager, service, scope, s := memoryFixture(t, "metadata-barrier")
	_, e := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		_, e := service.CreateInputSource(ctx, s, facade.InputSource{SourceID: id("source"), Kind: "message", ObserverID: id("character"), BodyHash: hash("hidden body"), Text: "hidden body"})
		if e != nil {
			return e
		}
		if e = service.EraseSource(ctx, s, id("source")); e != nil {
			return e
		}
		tx, _ := platform.Session(ctx)
		_, e = tx.Exec(ctx, `UPDATE dreamecho_memory.governance_controls SET read_ready=false,generation_ready=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID)
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	_, e = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		status, e := service.ReadGovernanceStatus(ctx, s)
		if e != nil {
			return e
		}
		if status.ReadReady || status.GenerationReady || status.Revision.DeletionEpoch == 0 {
			t.Fatal("current privacy metadata was fabricated or blocked")
		}
		if _, e = service.ReadSourceBody(ctx, s, id("source")); e == nil {
			t.Fatal("metadata read granted private body")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}
func seedRun(ctx context.Context, s facade.Scope, turnID, runID string) error {
	tx, _ := platform.Session(ctx)
	_, err := tx.Exec(ctx, "INSERT INTO dreamecho_interaction.turns(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,input_fingerprint,commit_key) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, turnID, runID, hash("input"), strings.Replace(turnID, "de_turn_", "de_commit_", 1))
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_interaction.runs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) VALUES($1,$2,$3,$4,$5,$6,$7)", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, turnID, runID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_interaction.turn_controls(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) VALUES($1,$2,$3,$4,$5,$6,$7)", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, turnID, runID)
	return err
}
func TestMemorySourcesBlockAncestorsAndScopeBorrowing(t *testing.T) {
	manager, service, scope, s := memoryFixture(t, "memory-source")
	_, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		parent, e := service.CreateInputSource(ctx, s, facade.InputSource{SourceID: id("source"), Kind: "message", ObserverID: id("character"), BodyHash: hash("private ancestor"), Text: "private ancestor"})
		if e != nil {
			return e
		}
		child, e := service.CreateInputSource(ctx, s, facade.InputSource{SourceID: alternate("source"), Kind: "memory", ObserverID: id("character"), BodyHash: hash("derived"), Text: "derived"})
		if e != nil {
			return e
		}
		if parent.SourceRevision != 1 || child.ContentHash != hash("derived") {
			t.Fatal("wrong source identity")
		}
		return service.AddDependency(ctx, s, parent.SourceID, child.SourceID)
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		_, e := service.ReadSourceBody(ctx, s, id("source"))
		return e
	})
	if err != nil {
		t.Fatalf("owner source body positive control: %v", err)
	}
	for _, dimension := range []string{"tenant", "principal", "region", "instance", "branch"} {
		foreign := scope
		switch dimension {
		case "tenant":
			foreign.TenantID = alternate("tenant")
		case "principal":
			foreign.PrincipalID = alternate("principal")
		case "region":
			foreign.Region = "memory-other-region"
		case "instance":
			foreign.InstanceID = alternate("instance")
		case "branch":
			foreign.BranchID = alternate("branch")
		}

		// The fork mutex must reject a claimed owner scope before any read.
		knowledge, denial := manager.Within(context.Background(), foreign, func(ctx context.Context) error {
			_, e := service.ReadSourceBody(ctx, s, id("source"))
			return e
		})
		var pgErr *pgconn.PgError
		if knowledge != platform.KnownNotCommitted || !errors.As(denial, &pgErr) || pgErr.Code != "42501" || pgErr.Message != "Fork instance mutex scope denied" {
			t.Fatalf("%s scope did not reject borrowed owner scope: %s %v", dimension, knowledge, denial)
		}
		// Independently test the actual row policies using the original owner keys.
		_, err = manager.Within(context.Background(), foreign, func(ctx context.Context) error {
			tx, e := platform.Session(ctx)
			if e != nil {
				return e
			}
			for _, table := range []string{"sources", "source_bodies"} {
				var count int
				query := "SELECT count(*) FROM dreamecho_memory." + table + " WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND source_id=$6"
				if e := tx.QueryRow(ctx, query, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, id("source")).Scan(&count); e != nil {
					return e
				}
				if count != 0 {
					t.Fatalf("%s scope borrowed %s: %d rows", dimension, table, count)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	other := scope
	other.ObserverID = alternate("character")
	_, err = manager.Within(context.Background(), other, func(ctx context.Context) error {
		_, e := service.ReadSource(ctx, s, id("source"))
		if !errors.Is(e, facade.ErrNotFound) {
			t.Fatalf("observer borrowed private source: %v", e)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if e := service.EraseSource(ctx, s, id("source")); e != nil {
			return e
		}
		_, e := service.ReadSource(ctx, s, alternate("source"))
		if !errors.Is(e, facade.ErrNotFound) {
			t.Fatalf("erased ancestor remains readable: %v", e)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, "UPDATE dreamecho_memory.governance_controls SET read_ready=false,generation_ready=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if e := service.InitializeGovernance(ctx, s); e != nil {
			return e
		}
		_, e := service.LockGovernance(ctx, s)
		if !errors.Is(e, facade.ErrBlocked) {
			t.Fatalf("blocked governance reopened: %v", e)
		}
		metadata, e := service.LockGovernanceMetadata(ctx, s)
		if e != nil {
			return e
		}
		if metadata.SourceSequence == 0 {
			t.Fatal("blocked gate lost original metadata")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
func TestMemoryGrantNeverCreatesKnowledgeAndGroupStaysWhole(t *testing.T) {
	manager, service, scope, s := memoryFixture(t, "memory-compile")
	turn, run := "de_turn_6b6b35b9f2155d43072e3fb6f7", "de_run_6b6b35b9f2155d43072e3fb6f7"
	compile := func(contextID string) facade.CompileCommand {
		command := makeCompile(s, contextID)
		command.TurnID, command.RunID = turn, run
		return command
	}
	_, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if e := seedRun(ctx, s, turn, run); e != nil {
			return e
		}
		ref, e := service.CreateInputSource(ctx, s, facade.InputSource{SourceID: id("source"), Kind: "event", ObserverID: id("character"), BodyHash: hash("claim with a condition"), Text: "claim with a condition"})
		if e != nil {
			return e
		}
		correction, e := service.CreateInputSource(ctx, s, facade.InputSource{SourceID: alternate("source"), Kind: "event", ObserverID: id("character"), BodyHash: hash("correction"), Text: "correction"})
		if e != nil {
			return e
		}
		group := facade.EvidenceGroup{GroupID: id("evidencegroup"), SceneID: id("scene"), ObserverID: id("character"), Purpose: "story_generation", ValidFrom: time.Now().UTC().Add(-time.Hour), Components: facade.EvidenceComponents{Claim: facade.EvidenceComponent{Source: ref, Role: "claim", Text: "claim"}, SubjectBinding: facade.EvidenceComponent{Source: ref, Role: "subject_binding", Text: "story persona"}, Corrections: []facade.EvidenceComponent{{Source: correction, Role: "correction", Text: "corrected claim"}}, Conditions: []facade.EvidenceComponent{{Source: ref, Role: "condition", Text: "only in story"}}}}
		conflicting := group
		conflicting.Components.SubjectBinding.Source.ContentHash = correction.ContentHash
		if e = service.PutEvidenceGroup(ctx, s, conflicting); !errors.Is(e, facade.ErrConflict) {
			t.Fatalf("conflicting hash for a repeated source must be rejected: %v", e)
		}
		conflicting.Components.SubjectBinding.Source = ref
		conflicting.Components.SubjectBinding.Source.SourceRevision++
		if e = service.PutEvidenceGroup(ctx, s, conflicting); !errors.Is(e, facade.ErrConflict) {
			t.Fatalf("conflicting revision for a repeated source must be rejected: %v", e)
		}
		if e = service.PutEvidenceGroup(ctx, s, group); e != nil {
			return e
		}
		for i, source := range []facade.SourceRef{ref, correction} {
			for j, permission := range []string{"generation.use", "private_body.read"} {
				g, e := service.LockGovernance(ctx, s)
				if e != nil {
					return e
				}
				suffix := strings.Repeat("7", 25) + string(rune('1'+i*2+j))
				if e = service.GrantSource(ctx, s, facade.SourceGrant{GrantID: "de_record_" + suffix, SourceID: source.SourceID, SourceRevision: 1, ObserverID: id("character"), Purpose: "story_generation", Permission: permission, PermissionRevision: g.Revision.PermissionRevision, ValidUntil: time.Now().UTC().Add(time.Hour)}); e != nil {
					return e
				}
			}
		}
		compiled, e := service.Compile(ctx, s, compile(id("context")))
		if e != nil {
			return e
		}
		var pack map[string]any
		json.Unmarshal(compiled.JSON, &pack)
		if len(pack["evidenceGroups"].([]any)) != 0 {
			t.Fatal("grant was treated as acquisition")
		}
		for i, source := range []facade.SourceRef{ref, correction} {
			acquisition := id("acquisition")
			observation := id("observation")
			if i == 1 {
				acquisition = alternate("acquisition")
				observation = alternate("observation")
			}
			if e = service.RecordAcquisition(ctx, s, facade.Acquisition{AcquisitionID: acquisition, SourceID: source.SourceID, SourceRevision: 1, ObserverID: id("character"), Kind: "witnessed", ObservationID: observation, Purpose: "story_generation", AcquiredAt: time.Now().UTC().Add(-time.Minute)}); e != nil {
				return e
			}
		}
		compiled, e = service.Compile(ctx, s, compile(alternate("context")))
		if e != nil {
			return e
		}
		json.Unmarshal(compiled.JSON, &pack)
		groups := pack["evidenceGroups"].([]any)
		if len(groups) != 1 {
			t.Fatalf("expected whole group, got %d", len(groups))
		}
		components := groups[0].(map[string]any)["components"].(map[string]any)
		if len(components["conditions"].([]any)) != 1 || len(components["corrections"].([]any)) != 1 {
			t.Fatal("fragmented evidence group")
		}
		if len(compiled.SourceManifest.Sources) != 2 {
			t.Fatal("manifest omits actual correction source")
		}
		receipt := pack["contextReceipt"].(map[string]any)
		delete(receipt, "contextHash")
		raw, _ := json.Marshal(pack)
		want, _ := wire.CanonicalHash(raw)
		if want != compiled.ContextHash {
			t.Fatal("context hash is not JCS self-excluding")
		}
		// An unrelated committed/source addition cannot rewrite an already compiled
		// source's certificate or the exact manifest used for this execution.
		if _, e = service.CreateInputSource(ctx, s, facade.InputSource{SourceID: "de_source_" + strings.Repeat("p", 26), Kind: "event", ObserverID: id("character"), Text: "unrelated", BodyHash: hash("unrelated")}); e != nil {
			return e
		}
		sealed, e := service.SealManifest(ctx, s, facade.ManifestCommand{ManifestID: id("manifest"), TurnID: turn, RunID: run, ContextHash: compiled.ContextHash, Sources: compiled.SourceManifest.Sources, GovernanceRevision: &compiled.SourceManifest.GovernanceRevision})
		if e != nil {
			return e
		}
		if sealed.ManifestHash != compiled.SourceManifest.ManifestHash {
			t.Fatal("unrelated source rewrote sealed execution manifest")
		}
		original, e := service.ReadManifest(ctx, s, id("manifest"))
		if e != nil {
			return e
		}
		if original.Manifest.ManifestHash != compiled.SourceManifest.ManifestHash || original.ContextHash != compiled.ContextHash {
			t.Fatal("ReadManifest rewrote original execution metadata")
		}
		if e = service.AppendEvidence(ctx, s, id("evidencegroup"), facade.EvidenceComponent{Source: correction, Role: "correction", Text: "second correction with all earlier qualifiers"}); e != nil {
			return e
		}
		_, e = service.SealManifest(ctx, s, facade.ManifestCommand{ManifestID: alternate("manifest"), TurnID: turn, RunID: run, ContextHash: compiled.ContextHash, Sources: compiled.SourceManifest.Sources, GovernanceRevision: &compiled.SourceManifest.GovernanceRevision})
		if !errors.Is(e, facade.ErrConflict) {
			t.Fatalf("relevant correction did not stale original source certificate: %v", e)
		}
		if _, e = service.ReadManifest(ctx, s, id("manifest")); !errors.Is(e, facade.ErrConflict) {
			t.Fatalf("ReadManifest accepted corrected stale evidence: %v", e)
		}
		command := compile("de_context_" + strings.Repeat("p", 26))
		command.FromWatermark = &compiled.Watermark
		latest, e := service.Compile(ctx, s, command)
		if e != nil {
			return e
		}
		json.Unmarshal(latest.JSON, &pack)
		latestGroups := pack["evidenceGroups"].([]any)
		if len(latestGroups) != 1 || len(latestGroups[0].(map[string]any)["components"].(map[string]any)["corrections"].([]any)) != 2 {
			t.Fatal("append lost an earlier correction or fragmented the group")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestWorkingMemoryPersistsButLongMemoryNeedsCommittedReceipt(t *testing.T) {
	manager, service, scope, s := memoryFixture(t, "memory-layer-provenance")
	turn := "de_turn_" + strings.Repeat("r", 26)
	run := "de_run_" + strings.Repeat("r", 26)
	var ref facade.SourceRef
	var governance facade.Governance
	_, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if e := seedRun(ctx, s, turn, run); e != nil {
			return e
		}
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, "UPDATE dreamecho_memory.governance_controls SET learning_enabled=true WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID); e != nil {
			return e
		}
		var e error
		ref, e = service.CreateInputSource(ctx, s, facade.InputSource{SourceID: id("source"), Kind: "message", ObserverID: id("character"), BodyHash: hash("working greeting"), Text: "working greeting", OriginTurnID: turn, OriginRunID: run})
		if e != nil {
			return e
		}
		for i, permission := range []string{"generation.use", "private_body.read"} {
			g, e := service.LockGovernance(ctx, s)
			if e != nil {
				return e
			}
			grant := id("record")
			if i == 1 {
				grant = alternate("record")
			}
			if e = service.GrantSource(ctx, s, facade.SourceGrant{GrantID: grant, SourceID: ref.SourceID, SourceRevision: 1, ObserverID: id("character"), Purpose: "story_generation", Permission: permission, PermissionRevision: g.Revision.PermissionRevision, ValidUntil: time.Now().UTC().Add(time.Hour)}); e != nil {
				return e
			}
		}
		if e = service.RecordAcquisition(ctx, s, facade.Acquisition{AcquisitionID: id("acquisition"), SourceID: ref.SourceID, SourceRevision: 1, ObserverID: id("character"), Kind: "explicitly_told", ObservationID: id("observation"), Purpose: "story_generation", AcquiredAt: time.Now().UTC().Add(-time.Minute)}); e != nil {
			return e
		}
		ref, e = service.ReadSource(ctx, s, ref.SourceID)
		if e != nil {
			return e
		}
		governance, e = service.LockGovernance(ctx, s)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	manifestBody := map[string]any{"sources": []facade.SourceRef{ref}, "governanceRevision": governance.Revision}
	raw, _ := json.Marshal(manifestBody)
	manifestHash, _ := wire.CanonicalHash(raw)
	manifest := facade.SourceManifest{ManifestHash: manifestHash, Sources: []facade.SourceRef{ref}, GovernanceRevision: governance.Revision}
	now := time.Now().UTC()
	base := map[string]any{"memoryId": id("memory"), "ownerPrincipalId": s.PrincipalID, "scope": map[string]any{"tenantId": s.TenantID, "instanceId": s.InstanceID, "branchId": s.BranchID}, "observerCharacterId": id("character"), "sourceManifest": manifest, "governanceRevision": governance.Revision, "recordedAt": now, "validPeriod": map[string]any{"startsAt": now.Add(-time.Hour)}, "lifecycle": "active", "revision": 1, "layer": "l2_session", "sceneId": id("scene"), "summary": "this must not become long memory before commit", "evidenceGroups": []string{}, "watermark": facade.Watermark{SourceSequence: governance.SourceSequence, ProfileRevision: governance.ProfileRevision, GovernanceRevision: governance.Revision, CutoffAt: governance.CutoffAt}}
	raw, _ = json.Marshal(base)
	command := facade.MemoryRecord{MemoryID: id("memory"), Layer: "L2", SubjectKind: "CHARACTER", SubjectID: s.PrincipalID, ObserverID: id("character"), SourceID: ref.SourceID, SourceRevision: 1, EvidenceStatus: "claimed", Projection: raw, EventTime: now, ValidFrom: now.Add(-time.Hour), CommitTurnID: turn, CommitRunID: run}
	knowledge, err := manager.Within(context.Background(), scope, func(ctx context.Context) error { return service.PutMemoryRecord(ctx, s, command) })
	if err == nil || knowledge != platform.KnownNotCommitted {
		t.Fatalf("uncommitted long memory admitted: %s %v", knowledge, err)
	}
	wrong := command
	wrong.CommitTurnID = id("turn")
	wrong.CommitRunID = id("run")
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error { return service.PutMemoryRecord(ctx, s, wrong) })
	if !errors.Is(err, facade.ErrConflict) {
		t.Fatalf("unrelated historical turn could establish source provenance: %v", err)
	}
	delete(base, "sceneId")
	delete(base, "summary")
	delete(base, "evidenceGroups")
	delete(base, "watermark")
	base["layer"] = "l1_working"
	base["runId"] = run
	base["currentIntent"] = "greet the character"
	base["expiresAt"] = now.Add(time.Hour)
	raw, _ = json.Marshal(base)
	command.Layer = "L1"
	command.Projection = raw
	command.CommitTurnID = ""
	command.CommitRunID = ""
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if e := service.PutMemoryRecord(ctx, s, command); e != nil {
			return e
		}
		compile := makeCompile(s, id("context"))
		compile.TurnID = turn
		compile.RunID = run
		result, e := service.Compile(ctx, s, compile)
		if e != nil {
			return e
		}
		var pack map[string]any
		json.Unmarshal(result.JSON, &pack)
		records := pack["memoryRecords"].([]any)
		if len(records) != 1 || records[0].(map[string]any)["layer"] != "l1_working" {
			t.Fatal("working memory was lost or promoted")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
func TestAccountPreferenceIndependentOfStoryAndSuppression(t *testing.T) {
	manager, service, scope, s := memoryFixture(t, "memory-account")
	account := facade.AccountScope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}
	scope.InstanceID = ""
	scope.BranchID = ""
	scope.ObserverID = ""
	_, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if e := service.SetAccountPreference(ctx, account, facade.AccountPreference{FactID: id("fact"), SourceID: id("source"), SourceKind: "EXPLICIT_SETTING", BodyHash: hash("brief answers"), Text: "brief answers", Facet: "response_length", Purpose: "story_generation", ValueKind: "TEXT", TextValue: "brief", EvidenceStatus: "EXPLICIT_SETTING"}); e != nil {
			return e
		}
		facts, e := service.ReadAccountPreferences(ctx, account, "story_generation")
		if e != nil {
			return e
		}
		if len(facts) != 1 {
			t.Fatal("missing independent account fact")
		}
		if e = service.CorrectAccountPreference(ctx, account, facade.AccountCorrection{SuppressionID: alternate("operation"), OldSourceID: id("source"), Replacement: facade.AccountPreference{FactID: alternate("fact"), SourceID: alternate("source"), SourceKind: "EXPLICIT_SETTING", BodyHash: hash("detailed answers"), Text: "detailed answers", Facet: "response_length", Purpose: "story_generation", ValueKind: "TEXT", TextValue: "detailed", EvidenceStatus: "EXPLICIT_SETTING"}}); e != nil {
			return e
		}
		facts, e = service.ReadAccountPreferences(ctx, account, "story_generation")
		if e != nil {
			return e
		}
		if len(facts) != 1 || facts[0].TextValue != "detailed" {
			t.Fatal("account correction retained old fact or suppressed replacement")
		}
		if e = service.SuppressAccountPreference(ctx, account, facade.AccountSuppression{SuppressionID: id("operation"), Facet: "response_length", Purpose: "story_generation"}); e != nil {
			return e
		}
		facts, e = service.ReadAccountPreferences(ctx, account, "story_generation")
		if e != nil {
			return e
		}
		if len(facts) != 0 {
			t.Fatal("suppressed account fact returned")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPublicDirectorAndActorRequireEveryParticipantsAcquisition(t *testing.T) {
	manager, service, scope, s := memoryFixture(t, "memory-public")
	turn := "de_turn_" + strings.Repeat("p", 26)
	run := "de_run_" + strings.Repeat("p", 26)
	var source facade.SourceRef
	_, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if e := seedRun(ctx, s, turn, run); e != nil {
			return e
		}
		var e error
		source, e = service.CreateInputSource(ctx, s, facade.InputSource{SourceID: id("source"), Kind: "event", BodyHash: hash("public scene event"), Text: "public scene event"})
		if e != nil {
			return e
		}
		return service.PutEvidenceGroup(ctx, s, facade.EvidenceGroup{GroupID: id("evidencegroup"), SceneID: id("scene"), Public: true, Purpose: "story_generation", ValidFrom: time.Now().UTC().Add(-time.Hour), Components: facade.EvidenceComponents{Claim: facade.EvidenceComponent{Source: source, Role: "claim", Text: strings.Repeat("A", 8000)}, SubjectBinding: facade.EvidenceComponent{Source: source, Role: "subject_binding", Text: "story persona"}, CounterEvidence: []facade.EvidenceComponent{{Source: source, Role: "counterexample", Text: "public counterexample"}}}})
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, observer := range []string{id("character"), alternate("character")} {
		actorScope := scope
		actorScope.ObserverID = observer
		_, err = manager.Within(context.Background(), actorScope, func(ctx context.Context) error {
			g, e := service.LockGovernance(ctx, s)
			if e != nil {
				return e
			}
			record := id("record")
			if i == 1 {
				record = alternate("record")
			}
			if e = service.GrantSource(ctx, s, facade.SourceGrant{GrantID: record, SourceID: source.SourceID, SourceRevision: 1, ObserverID: observer, Purpose: "story_generation", Permission: "generation.use", PermissionRevision: g.Revision.PermissionRevision, ValidUntil: time.Now().UTC().Add(time.Hour)}); e != nil {
				return e
			}
			if e = service.GrantDisclosure(ctx, s, facade.DisclosureGrant{GrantID: record, SourceID: source.SourceID, SourceRevision: 1, ObserverID: observer, Purpose: "story_generation", AudienceKind: "PUBLIC", ValidUntil: time.Now().UTC().Add(time.Hour)}); e != nil {
				return e
			}
			if i == 1 {
				return nil
			}
			return service.RecordAcquisition(ctx, s, facade.Acquisition{AcquisitionID: id("acquisition"), SourceID: source.SourceID, SourceRevision: 1, ObserverID: observer, Kind: "witnessed", ObservationID: id("observation"), Purpose: "story_generation", AcquiredAt: time.Now().UTC().Add(-time.Minute)})
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	director := scope
	director.ObserverID = ""
	command := makeCompile(s, id("context"))
	command.Role = "director"
	command.Projection = "public"
	command.ObserverID = ""
	command.TurnID = turn
	command.RunID = run
	command.ParticipantCharacterIDs = []string{id("character"), alternate("character")}
	_, err = manager.Within(context.Background(), director, func(ctx context.Context) error {
		result, e := service.Compile(ctx, s, command)
		if e != nil {
			return e
		}
		var pack map[string]any
		json.Unmarshal(result.JSON, &pack)
		if len(pack["publicEvidenceGroups"].([]any)) != 0 {
			t.Fatal("director knew a source absent from a participant's acquisitions")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	second := scope
	second.ObserverID = alternate("character")
	_, err = manager.Within(context.Background(), second, func(ctx context.Context) error {
		return service.RecordAcquisition(ctx, s, facade.Acquisition{AcquisitionID: alternate("acquisition"), SourceID: source.SourceID, SourceRevision: 1, ObserverID: alternate("character"), Kind: "witnessed", ObservationID: alternate("observation"), Purpose: "story_generation", AcquiredAt: time.Now().UTC().Add(-time.Minute)})
	})
	if err != nil {
		t.Fatal(err)
	}
	command.ContextID = alternate("context")
	_, err = manager.Within(context.Background(), director, func(ctx context.Context) error {
		result, e := service.Compile(ctx, s, command)
		if e != nil {
			return e
		}
		var pack map[string]any
		json.Unmarshal(result.JSON, &pack)
		if len(pack["publicEvidenceGroups"].([]any)) != 1 {
			t.Fatal("public director lost acquired whole evidence")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	command.ContextID = "de_context_" + strings.Repeat("q", 26)
	command.Role = "actor"
	command.ObserverID = id("character")
	command.MaxBytes = 12000
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		result, e := service.Compile(ctx, s, command)
		if e != nil {
			return e
		}
		var pack map[string]any
		json.Unmarshal(result.JSON, &pack)
		if len(pack["publicEvidenceGroups"].([]any)) != 0 || len(result.SourceManifest.Sources) != 0 {
			t.Fatal("budget fragmented or retained the oversized group")
		}
		selection := pack["contextReceipt"].(map[string]any)["selections"].([]any)
		if len(selection) != 1 || selection[0].(map[string]any)["reason"] != "budget_whole_group_excluded" {
			t.Fatal("whole-group exclusion missing")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPersistentSourceGrantExpiryStalesExecutionManifest(t *testing.T) {
	manager, service, scope, s := memoryFixture(t, "memory-grant-expiry")
	turn := "de_turn_" + strings.Repeat("w", 26)
	run := "de_run_" + strings.Repeat("w", 26)
	_, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if e := seedRun(ctx, s, turn, run); e != nil {
			return e
		}
		source, e := service.CreateInputSource(ctx, s, facade.InputSource{SourceID: id("source"), Kind: "event", ObserverID: id("character"), BodyHash: hash("expiry evidence"), Text: "expiry evidence"})
		if e != nil {
			return e
		}
		g, e := service.LockGovernance(ctx, s)
		if e != nil {
			return e
		}
		if e = service.GrantSource(ctx, s, facade.SourceGrant{GrantID: id("record"), SourceID: source.SourceID, SourceRevision: 1, ObserverID: id("character"), Purpose: "story_generation", Permission: "generation.use", PermissionRevision: g.Revision.PermissionRevision, ValidUntil: time.Now().UTC().Add(time.Second)}); e != nil {
			return e
		}
		source, e = service.ReadSource(ctx, s, source.SourceID)
		if e != nil {
			return e
		}
		g, e = service.LockGovernance(ctx, s)
		if e != nil {
			return e
		}
		_, e = service.SealManifest(ctx, s, facade.ManifestCommand{ManifestID: id("manifest"), TurnID: turn, RunID: run, ContextHash: hash("expiry context"), Sources: []facade.SourceRef{source}, GovernanceRevision: &g.Revision})
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if _, e := service.ReadManifest(ctx, s, id("manifest")); !errors.Is(e, facade.ErrConflict) {
			t.Fatalf("expired persistent source grant remained current: %v", e)
		}
		_, e := service.LockGovernanceMetadata(ctx, s)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
}
func TestProjectionWatermarkDoesNotAdvanceOnRollback(t *testing.T) {
	manager, service, scope, s := memoryFixture(t, "memory-clock-rollback")
	rollback := errors.New("intentional rollback")
	knowledge, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if _, e := service.CreateInputSource(ctx, s, facade.InputSource{SourceID: id("source"), Kind: "event", BodyHash: hash("not committed"), Text: "not committed"}); e != nil {
			return e
		}
		return rollback
	})
	if !errors.Is(err, rollback) || knowledge != platform.KnownNotCommitted {
		t.Fatalf("unexpected rollback classification %s %v", knowledge, err)
	}
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		g, e := service.LockGovernanceMetadata(ctx, s)
		if e != nil {
			return e
		}
		if g.SourceSequence != 0 {
			t.Fatal("uncommitted delta advanced watermark")
		}
		if _, e = service.CreateInputSource(ctx, s, facade.InputSource{SourceID: id("source"), Kind: "event", BodyHash: hash("committed"), Text: "committed"}); e != nil {
			return e
		}
		g, e = service.LockGovernanceMetadata(ctx, s)
		if e != nil {
			return e
		}
		if g.SourceSequence != 1 {
			t.Fatalf("projection sequence has a rollback hole: %d", g.SourceSequence)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLargeEvidenceCatalogCompilesWithinCanonicalWholeGroupLimits(t *testing.T) {
	options := platform.DefaultOptions()
	options.TransactionTimeout = 15 * time.Second
	manager, service, scope, s := memoryFixture(t, "memory-large-catalog", options)
	turn := "de_turn_" + strings.Repeat("x", 26)
	run := "de_run_" + strings.Repeat("x", 26)
	_, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if e := seedRun(ctx, s, turn, run); e != nil {
			return e
		}
		source, e := service.CreateInputSource(ctx, s, facade.InputSource{SourceID: id("source"), Kind: "event", BodyHash: hash("catalog event"), Text: "catalog event"})
		if e != nil {
			return e
		}
		g, e := service.LockGovernance(ctx, s)
		if e != nil {
			return e
		}
		if e = service.GrantSource(ctx, s, facade.SourceGrant{GrantID: id("record"), SourceID: source.SourceID, SourceRevision: 1, ObserverID: id("character"), Purpose: "story_generation", Permission: "generation.use", PermissionRevision: g.Revision.PermissionRevision, ValidUntil: time.Now().UTC().Add(time.Hour)}); e != nil {
			return e
		}
		if e = service.GrantDisclosure(ctx, s, facade.DisclosureGrant{GrantID: id("record"), SourceID: source.SourceID, SourceRevision: 1, ObserverID: id("character"), Purpose: "story_generation", AudienceKind: "PUBLIC", ValidUntil: time.Now().UTC().Add(time.Hour)}); e != nil {
			return e
		}
		if e = service.RecordAcquisition(ctx, s, facade.Acquisition{AcquisitionID: id("acquisition"), SourceID: source.SourceID, SourceRevision: 1, ObserverID: id("character"), Kind: "witnessed", ObservationID: id("observation"), Purpose: "story_generation", AcquiredAt: time.Now().UTC().Add(-time.Minute)}); e != nil {
			return e
		}
		for n := 0; n < 129; n++ {
			group := facade.EvidenceGroup{GroupID: fmt.Sprintf("de_evidencegroup_%026x", n), SceneID: id("scene"), Public: true, Purpose: "story_generation", ValidFrom: time.Now().UTC().Add(-time.Hour), Components: facade.EvidenceComponents{Claim: facade.EvidenceComponent{Source: source, Role: "claim", Text: "a sourced story claim"}, SubjectBinding: facade.EvidenceComponent{Source: source, Role: "subject_binding", Text: "story persona"}}}
			if e = service.PutEvidenceGroup(ctx, s, group); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	director := scope
	director.ObserverID = ""
	_, err = manager.Within(context.Background(), director, func(ctx context.Context) error {
		command := makeCompile(s, id("context"))
		command.Role = "director"
		command.Projection = "public"
		command.ObserverID = ""
		command.TurnID = turn
		command.RunID = run
		result, e := service.Compile(ctx, s, command)
		if e != nil {
			return e
		}
		var pack map[string]any
		json.Unmarshal(result.JSON, &pack)
		groups := pack["publicEvidenceGroups"].([]any)
		selections := pack["contextReceipt"].(map[string]any)["selections"].([]any)
		if len(groups) == 0 || len(groups) > 64 || len(selections) > 128 || len(result.JSON) > command.MaxBytes {
			t.Fatal("catalog exceeded canonical or byte limits")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
