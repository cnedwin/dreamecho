//go:build integration

package postgres_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"dreamecho.local/core/internal/content/adapters/definition"
	contentdb "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	memorydb "dreamecho.local/core/internal/memory/adapters/postgres"
	memory "dreamecho.local/core/internal/memory/application/facade"
	worlddb "dreamecho.local/core/internal/world/adapters/postgres"
	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"dreamecho.local/core/platform/wire/generated"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type entryBridgeFixture struct {
	t              *testing.T
	admin, pool    *pgxpool.Pool
	manager        *platform.Manager
	validator      *wire.Validator
	content        *content.Service
	memory         *memory.Service
	world          *world.Service
	author, player platform.Scope
	binding        content.PlaytestViewerBinding
	grant          content.PlaytestGrantWrite
}

func (f *entryBridgeFixture) id(kind, label string) string {
	sum := sha256.Sum256([]byte(f.t.Name() + f.admin.Config().ConnConfig.Database + kind + label))
	return "de_" + kind + "_" + hex.EncodeToString(sum[:])[:26]
}
func (f *entryBridgeFixture) tx(scope platform.Scope, fn func(context.Context) error) {
	f.t.Helper()
	k, e := f.manager.Within(context.Background(), scope, fn)
	if e != nil || k != platform.Committed {
		f.t.Fatalf("actual entry UOW %s: %v", k, e)
	}
}
func entryContentScope(s platform.Scope) content.Scope {
	return content.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}
}
func entryWorldOwner(s platform.Scope) world.OwnerScope {
	return world.OwnerScope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}
}
func entryMemoryScope(s platform.Scope) memory.Scope {
	return memory.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}
}
func (f *entryBridgeFixture) example(name string) []byte {
	f.t.Helper()
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", name+".json"))
	if e != nil {
		f.t.Fatal(e)
	}
	return raw
}
func newEntryBridgeFixture(t *testing.T) *entryBridgeFixture {
	t.Helper()
	f := &entryBridgeFixture{t: t, admin: worldPool(t)}
	login := "dreamecho_entry_" + strings.TrimPrefix(f.id("record", "login"), "de_record_")[:16]
	var passwordBytes [32]byte
	if _, err := rand.Read(passwordBytes[:]); err != nil {
		t.Fatal("fixture password generation failed")
	}
	password := hex.EncodeToString(passwordBytes[:])
	quoted := pgx.Identifier{login}.Sanitize()
	if _, e := f.admin.Exec(context.Background(), "CREATE ROLE "+quoted+" LOGIN NOINHERIT NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '"+password+"'"); e != nil {
		t.Fatal(e)
	}
	if _, e := f.admin.Exec(context.Background(), "GRANT dreamecho_core TO "+quoted); e != nil {
		t.Fatal(e)
	}
	config := f.admin.Config().Copy()
	config.ConnConfig.User = login
	config.ConnConfig.Password = password
	var e error
	f.pool, e = pgxpool.NewWithConfig(context.Background(), config)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		f.pool.Close()
		if _, e := f.admin.Exec(context.Background(), "DROP ROLE "+quoted); e != nil {
			t.Error(e)
		}
	})
	f.manager, e = platform.NewManager(f.pool, platform.Options{LockTimeout: 2 * time.Second, StatementTimeout: 4 * time.Second, TransactionTimeout: 5 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	f.validator, e = wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	f.content = content.NewService(contentdb.NewStore(), definition.NewDecoder(f.validator))
	f.memory = memory.NewService(memorydb.NewRepository(f.validator))
	f.world = world.NewService(worlddb.NewRepository())
	f.author = platform.Scope{TenantID: f.id("tenant", "one"), PrincipalID: f.id("principal", "author"), Region: "entry-bridge"}
	f.player = platform.Scope{TenantID: f.author.TenantID, PrincipalID: f.id("principal", "player"), Region: f.author.Region}
	proof := "sha256:" + strings.Repeat("e", 64)
	for _, s := range []platform.Scope{f.author, f.player} {
		f.tx(s, func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			role, member := "AUTHOR", f.id("membership", "author")
			if s == f.player {
				role, member = "PLAYER", f.id("membership", "player")
			}
			for _, q := range []struct {
				sql  string
				args []any
			}{
				{`INSERT INTO dreamecho_identity.principals VALUES($1,$2,$3)`, []any{s.TenantID, s.PrincipalID, s.Region}},
				{`INSERT INTO dreamecho_identity.session_controls VALUES($1,$2,$3,0,1,true)`, []any{s.TenantID, s.PrincipalID, s.Region}},
				{`INSERT INTO dreamecho_identity.memberships VALUES($1,$2,$3,$4,$5,1,clock_timestamp()+interval '30 minutes')`, []any{s.TenantID, s.PrincipalID, s.Region, member, role}},
				{`INSERT INTO dreamecho_operations.authority_continuity(tenant_id,principal_id,region,generation,cluster_identity,database_identity,writer_identity,continuity_class,proof_hash,history_scope_hash,dispatch_budget_scope_hash,proof_expires_at,old_writer_fenced,ready)VALUES($1,$2,$3,1,'actual-entry-fixture',current_database(),pg_postmaster_start_time()::text,'SAME_AUTHORITY_CONTINUOUS',$4,$4,$4,clock_timestamp()+interval '30 minutes',true,true)`, []any{s.TenantID, s.PrincipalID, s.Region, proof}},
			} {
				if _, e := tx.Exec(ctx, q.sql, q.args...); e != nil {
					return e
				}
			}
			return nil
		})
	}
	tx, e := f.admin.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	if _, e = tx.Exec(context.Background(), `SET LOCAL ROLE dreamecho_migration_owner`); e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec(context.Background(), `INSERT INTO dreamecho_identity.playtest_pair_assignments(tenant_id,region,author_principal_id,viewer_principal_id,author_membership_id,viewer_membership_id,core_login,configuration_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, f.author.TenantID, f.author.Region, f.author.PrincipalID, f.player.PrincipalID, f.id("membership", "author"), f.id("membership", "player"), login, proof); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(context.Background()); e != nil {
		t.Fatal(e)
	}
	for _, s := range []platform.Scope{f.author, f.player} {
		f.tx(s, func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			role := "AUTHOR"
			if s == f.player {
				role = "PLAYER"
			}
			_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.playtest_participant_witnesses(tenant_id,principal_id,region,author_principal_id,viewer_principal_id,participant_role)VALUES($1,$2,$3,$4,$5,$6)`, s.TenantID, s.PrincipalID, s.Region, f.author.PrincipalID, f.player.PrincipalID, role)
			return e
		})
	}
	f.binding = content.PlaytestViewerBinding{Pairing: content.PlaytestPairingBinding{TenantID: f.author.TenantID, Region: f.author.Region, IssuerPrincipalID: f.author.PrincipalID, ViewerPrincipalID: f.player.PrincipalID, PairingConfigurationHash: proof, CoreLogin: login, IssuerMembershipID: f.id("membership", "author"), ViewerMembershipID: f.id("membership", "player")}, Issuer: content.PlaytestParticipantWitness{ControlRevision: 1, AuthorizationVersion: 1, AuthorityGeneration: 1}, Viewer: content.PlaytestParticipantWitness{ControlRevision: 1, AuthorizationVersion: 1, AuthorityGeneration: 1}}
	var request map[string]any
	_ = json.Unmarshal(f.example("CreateContentPackageRequest"), &request)
	d := request["definition"].(map[string]any)
	d["title"] = "Real author world"
	d["synopsis"] = strings.Repeat("界", 8000)
	d["characters"] = []any{map[string]any{"characterId": f.id("character", "a"), "displayName": "Actual one", "publicDescription": "Public first", "initialKnowledgeSources": []any{}}, map[string]any{"characterId": f.id("character", "b"), "displayName": "Actual two", "publicDescription": "Public second", "initialKnowledgeSources": []any{}}}
	d["scenes"] = []any{map[string]any{"sceneId": f.id("scene", "one"), "title": "Actual scene", "characterIds": []string{f.id("character", "a"), f.id("character", "b")}, "decisionPoints": []any{}}}
	d["sourceManifest"].(map[string]any)["manifestHash"] = "sha256:871716d8c8b68f01a05193a4350e58c72d284036dc35b2d707e40213e7235a72"
	d["assetManifest"].(map[string]any)["manifestVersion"] = "sha256:a7a31fa654e2c36d49fd8830ed7f7e15f2a4c41c9b99a0e8236124635dbd455f"
	d["compatibilityRequirements"].(map[string]any)["requiredCueKinds"] = []string{"scene", "dialogue"}
	d["compatibilityRequirements"].(map[string]any)["approvedFallbackSemanticIdentity"] = generated.Static2DSemanticIdentity
	body, _ := json.Marshal(request)
	var source content.Creation
	f.tx(f.author, func(ctx context.Context) error {
		var e error
		source, e = f.content.Create(ctx, entryContentScope(f.author), content.CreateCommand{OperationID: f.id("operation", "draft"), PackageID: f.id("package", "one"), DraftID: f.id("draft", "one"), IdempotencyKey: "actual_entry_world_source", RequestJSON: body, AuthorizationVersion: 1})
		return e
	})
	grantRequest, _ := json.Marshal(map[string]any{"revision": source.Receipt.Metadata.Revision, "contentHash": source.Receipt.Metadata.ContentHash, "viewer": "paired_development_player", "validForSeconds": 600})
	f.tx(f.author, func(ctx context.Context) error {
		var e error
		f.grant, e = f.content.CreatePlaytestGrant(ctx, entryContentScope(f.author), content.PlaytestGrantCreateCommand{OperationID: f.id("operation", "grant"), GrantID: f.id("playtestgrant", "one"), WorldVersionID: f.id("worldversion", "one"), PackageID: source.Receipt.Metadata.PackageID, IdempotencyKey: "actual_entry_grant_key", RequestJSON: grantRequest, Binding: f.binding})
		return e
	})
	return f
}

func (f *entryBridgeFixture) launch() (platform.Scope, world.PlaytestCreationReceipt, memory.PlaytestIngress) {
	f.t.Helper()
	scope := f.player
	scope.InstanceID = f.id("instance", "one")
	scope.BranchID = f.id("branch", "one")
	request := f.example("CreatePrivatePlaytestWorldRequest")
	fp, e := world.PlaytestCreationFingerprint(f.grant.Receipt.Metadata.GrantID, request)
	if e != nil {
		f.t.Fatal(e)
	}
	var receipt world.PlaytestCreationReceipt
	var ingress memory.PlaytestIngress
	f.tx(scope, func(ctx context.Context) error {
		admission, e := f.content.AdmitPrivatePlaytest(ctx, entryContentScope(scope), f.grant.Receipt.Metadata.GrantID, f.binding)
		if e != nil {
			return e
		}
		p, e := f.content.ReadPrivatePlaytestProjection(ctx, entryContentScope(scope), admission)
		if e != nil {
			return e
		}
		tx, _ := platform.Session(ctx)
		var version []byte
		if e = tx.QueryRow(ctx, `SELECT dreamecho_content.private_playtest_version_json(g)::text FROM dreamecho_content.private_playtest_grants g WHERE grant_id=$1`, f.grant.Receipt.Metadata.GrantID).Scan(&version); e != nil {
			return e
		}
		origin, _ := json.Marshal(map[string]any{"kind": "private_playtest_content", "contentOwner": map[string]any{"tenantId": f.author.TenantID, "principalId": f.author.PrincipalID, "region": f.author.Region}, "grantId": f.grant.Receipt.Metadata.GrantID, "issuedGrantRevision": 1, "version": json.RawMessage(version)})
		operation := f.id("operation", "launch")
		source := f.id("source", "ingress")
		receipt, e = f.world.CreatePlaytestWorld(ctx, entryWorldOwner(scope), world.PlaytestWorldCommand{OperationID: operation, GrantID: f.grant.Receipt.Metadata.GrantID, IdempotencyKey: "actual_entry_launch_key", RequestFingerprint: fp, InstanceID: scope.InstanceID, RootBranchID: scope.BranchID, IngressSourceID: source, OriginJSON: origin, ProjectionJSON: p.Projection.JSON, RequestJSON: request, CompatibilityJSON: []byte(`{"status":"fixture_admitted"}`)})
		if e != nil {
			return e
		}
		if receipt.Replayed {
			ingress, e = f.memory.ReadPlaytestIngress(ctx, entryMemoryScope(scope))
			return e
		}
		ingress, e = f.memory.CreatePlaytestIngress(ctx, entryMemoryScope(scope), memory.PlaytestIngressCommand{SourceID: source, OperationID: operation, OriginJSON: origin, ProjectionJSON: p.Projection.JSON, ExpiresAt: p.Grant.Metadata.ExpiresAt})
		return e
	})
	return scope, receipt, ingress
}
func entryCompile(f *entryBridgeFixture, scope platform.Scope, ingress memory.PlaytestIngress, label string) memory.CompileCommand {
	return memory.CompileCommand{ContextID: f.id("context", label), RunID: f.id("run", "one"), TurnID: f.id("turn", "one"), SceneID: ingress.SceneID, Role: "actor", Projection: "public", ObserverID: ingress.CharacterIDs[0], Purpose: "story_generation", PolicyVersion: "sha256:" + strings.Repeat("a", 64), BudgetVersion: "sha256:" + strings.Repeat("b", 64), ParticipantCharacterIDs: ingress.CharacterIDs, World: memory.WorldPerception{SceneID: ingress.SceneID, VisibleCharacterIDs: ingress.CharacterIDs, AllowedActions: []string{"say"}}, MaxBytes: 262144}
}

func TestPlaytestEntryRealGrantIngressContextAndRevoke(t *testing.T) {
	f := newEntryBridgeFixture(t)
	scope, receipt, ingress := f.launch()
	if f.validator.Validate("#/$defs/PrivatePlaytestWorldCreationReceipt", receipt.JSON) != nil || ingress.Watermark.SourceSequence != 17 || ingress.Manifest.GovernanceRevision != ingress.Watermark.GovernanceRevision || len(ingress.ProjectionJSON) < 16384 || len(ingress.Manifest.Sources) != 1 || ingress.Manifest.Sources[0] != ingress.Source {
		t.Fatal("launch did not seal complete actual metadata", ingress.Watermark)
	}
	f.tx(scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_interaction.turns(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,input_fingerprint,commit_key)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, f.id("turn", "one"), f.id("run", "one"), "sha256:"+strings.Repeat("d", 64), f.id("commit", "one")); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_interaction.runs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)VALUES($1,$2,$3,$4,$5,$6,$7)`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, f.id("turn", "one"), f.id("run", "one")); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_interaction.turn_controls(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)VALUES($1,$2,$3,$4,$5,$6,$7)`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, f.id("turn", "one"), f.id("run", "one"))
		return e
	})
	f.tx(scope, func(ctx context.Context) error {
		got, e := f.memory.Compile(ctx, entryMemoryScope(scope), entryCompile(f, scope, ingress, "public"))
		if e != nil {
			return e
		}
		var pack map[string]json.RawMessage
		_ = json.Unmarshal(got.JSON, &pack)
		if len(pack["contentProjection"]) < len(ingress.ProjectionJSON) || len(got.SourceManifest.Sources) != 1 || got.SourceManifest.Sources[0] != ingress.Source {
			t.Fatal("mandatory public content was lost/truncated or omitted from actual DAG")
		}
		return nil
	})
	f.tx(scope, func(ctx context.Context) error {
		c := entryCompile(f, scope, ingress, "director")
		c.Role = "director"
		c.ObserverID = ""
		p, e := f.memory.Compile(ctx, entryMemoryScope(scope), c)
		if e == nil && !strings.Contains(string(p.JSON), `"contentProjection"`) {
			t.Fatal("public director lost mandatory actual ingress")
		}
		return e
	})
	child := f.id("source", "derived")
	f.tx(scope, func(ctx context.Context) error {
		body := "derived from exact adopted creator projection"
		sum := sha256.Sum256([]byte(body))
		if _, e := f.memory.CreateInputSource(ctx, entryMemoryScope(scope), memory.InputSource{SourceID: child, Kind: "event", Text: body, BodyHash: "sha256:" + hex.EncodeToString(sum[:])}); e != nil {
			return e
		}
		return f.memory.AddDependency(ctx, entryMemoryScope(scope), ingress.Source.SourceID, child)
	})
	_, e := f.manager.Within(context.Background(), scope, func(ctx context.Context) error {
		c := entryCompile(f, scope, ingress, "budget")
		c.MaxBytes = 1024
		_, e := f.memory.Compile(ctx, entryMemoryScope(scope), c)
		return e
	})
	if !errors.Is(e, memory.ErrBudget) {
		t.Fatal("mandatory projection was trimmed to fit", e)
	}
	f.tx(f.author, func(ctx context.Context) error {
		_, e := f.content.RevokePlaytestGrant(ctx, entryContentScope(f.author), content.PlaytestGrantRevokeCommand{OperationID: f.id("operation", "revoke"), GrantID: f.grant.Receipt.Metadata.GrantID, IdempotencyKey: "actual_entry_revoke_key", IfMatch: f.grant.Receipt.ETag, RequestJSON: []byte(`{"reason":"owner_requested"}`)})
		return e
	})
	f.tx(scope, func(ctx context.Context) error {
		if _, e := f.memory.ReadSourceBody(ctx, entryMemoryScope(scope), ingress.Source.SourceID); !errors.Is(e, memory.ErrNotFound) {
			t.Fatal("cleanup-paused revoked source leaked", e)
		}
		if _, e := f.memory.ReadSourceBody(ctx, entryMemoryScope(scope), child); !errors.Is(e, memory.ErrNotFound) {
			t.Fatal("cleanup-paused derived DAG leaked", e)
		}
		if _, e := f.memory.Compile(ctx, entryMemoryScope(scope), entryCompile(f, scope, ingress, "revoked")); !errors.Is(e, memory.ErrBlocked) {
			t.Fatal("revoked mandatory projection was silently omitted", e)
		}
		got, e := f.world.InspectPlaytestCreation(ctx, entryWorldOwner(scope), receipt.GrantID, receipt.IdempotencyKey, receipt.RequestFingerprint)
		if e != nil {
			return e
		}
		if string(got.JSON) != string(receipt.JSON) {
			t.Fatal("revocation rewrote original receipt")
		}
		return nil
	})
	var bodies int
	if e = f.admin.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_memory.source_bodies WHERE source_id=$1`, ingress.Source.SourceID).Scan(&bodies); e != nil || bodies != 1 {
		t.Fatal("test did not actually pause physical cleanup", e, bodies)
	}
}

func TestPlaytestEntryTwentyOriginalLaunchesCreateOneActualIngress(t *testing.T) {
	f := newEntryBridgeFixture(t)
	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make(chan world.PlaytestCreationReceipt, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); <-start; _, r, _ := f.launch(); results <- r }()
	}
	close(start)
	wg.Wait()
	close(results)
	var original []byte
	created := 0
	for r := range results {
		if original == nil {
			original = r.JSON
		}
		if string(original) != string(r.JSON) {
			t.Fatal("same original launch created differing receipts")
		}
		if !r.Replayed {
			created++
		}
	}
	if created != 1 {
		t.Fatalf("actual launch winners=%d", created)
	}
	var sources, journal int
	if e := f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_memory.content_ingress_origins WHERE principal_id=$1),(SELECT count(*) FROM dreamecho_memory.source_changes WHERE principal_id=$1)`, f.player.PrincipalID).Scan(&sources, &journal); e != nil || sources != 1 || journal != 17 {
		t.Fatal("same original imported duplicate source or grants", sources, journal, e)
	}
}

func TestPlaytestEntrySecondKeyCannotAdoptOneGrantTwice(t *testing.T) {
	f := newEntryBridgeFixture(t)
	scope, receipt, ingress := f.launch()
	other := scope
	other.InstanceID = f.id("instance", "second")
	other.BranchID = f.id("branch", "second")
	request := f.example("CreatePrivatePlaytestWorldRequest")
	k, e := f.manager.Within(context.Background(), other, func(ctx context.Context) error {
		if _, e := f.content.AdmitPrivatePlaytest(ctx, entryContentScope(other), receipt.GrantID, f.binding); e != nil {
			return e
		}
		_, e := f.world.CreatePlaytestWorld(ctx, entryWorldOwner(other), world.PlaytestWorldCommand{OperationID: f.id("operation", "second"), GrantID: receipt.GrantID, IdempotencyKey: "actual_entry_second_key", RequestFingerprint: receipt.RequestFingerprint, InstanceID: other.InstanceID, RootBranchID: other.BranchID, IngressSourceID: f.id("source", "second"), OriginJSON: ingress.OriginJSON, ProjectionJSON: ingress.ProjectionJSON, RequestJSON: request, CompatibilityJSON: []byte(`{"status":"fixture_admitted"}`)})
		return e
	})
	if k != platform.KnownNotCommitted || !errors.Is(e, world.ErrPlaytestGrantConsumed) {
		t.Fatal("one grant adopted twice", k, e)
	}
	f.tx(scope, func(ctx context.Context) error {
		_, e := f.world.InspectPlaytestCreation(ctx, entryWorldOwner(scope), receipt.GrantID, "actual_entry_second_key", receipt.RequestFingerprint)
		if !errors.Is(e, world.ErrNotFound) {
			t.Fatal("failed second launch left an original receipt", e)
		}
		return nil
	})
}
