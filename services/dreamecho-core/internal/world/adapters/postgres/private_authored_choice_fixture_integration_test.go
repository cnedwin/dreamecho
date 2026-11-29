//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	content "dreamecho.local/core/internal/content/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

type authoredChoiceSQLFixture struct {
	base       *entryBridgeFixture
	grant      map[string]any
	projection []byte
	source     content.Creation
}

func choiceCanonical(t *testing.T, value any) []byte {
	t.Helper()
	raw, e := json.Marshal(value)
	if e != nil {
		t.Fatal(e)
	}
	raw, e = jsoncanonicalizer.Transform(raw)
	if e != nil {
		t.Fatal(e)
	}
	return raw
}

// This prepares an actual saved AUTHOR revision and exact independent schema
// golden. It deliberately does not use the new Go projection compiler as SQL
// evidence: raw SQL must reconstruct the source independently.
func newAuthoredChoiceSQLFixture(t *testing.T) *authoredChoiceSQLFixture {
	t.Helper()
	f := newEntryBridgeFixture(t)
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/policies/PrivateAuthoredChoiceGoldenCorpus.json"))
	if e != nil {
		t.Fatal(e)
	}
	var corpus struct {
		AuthorCreateRequest  json.RawMessage
		ExpectedProjectionV2 json.RawMessage
	}
	if json.Unmarshal(raw, &corpus) != nil {
		t.Fatal("authored choice contract golden")
	}
	var source content.Creation
	f.tx(f.author, func(ctx context.Context) error {
		var e error
		source, e = f.content.Create(ctx, entryContentScope(f.author), content.CreateCommand{OperationID: f.id("operation", "choice_source"), PackageID: f.id("package", "choice_source"), DraftID: f.id("draft", "choice_source"), IdempotencyKey: "actual_authored_choice_source_01", RequestJSON: corpus.AuthorCreateRequest, AuthorizationVersion: 1})
		return e
	})
	var rowJSON []byte
	if e = f.admin.QueryRow(context.Background(), `SELECT to_jsonb(g) FROM dreamecho_content.private_playtest_grants g WHERE grant_id=$1`, f.grant.Receipt.Metadata.GrantID).Scan(&rowJSON); e != nil {
		t.Fatal(e)
	}
	var row map[string]any
	if json.Unmarshal(rowJSON, &row) != nil {
		t.Fatal("actual grant witness snapshot")
	}
	meta := source.Receipt.Metadata
	row["grant_id"], row["world_version_id"], row["create_operation_id"] = f.id("playtestgrant", "raw_choice"), f.id("worldversion", "raw_choice"), f.id("operation", "raw_choice_grant")
	row["package_id"], row["draft_id"], row["revision"], row["content_hash"], row["source_etag"], row["locale"] = meta.PackageID, meta.DraftID, meta.Revision, meta.ContentHash, meta.ETag, meta.Locale
	row["compiler_policy"] = "dreamecho.private_playtest.public_projection.v2"
	projection, e := jsoncanonicalizer.Transform(corpus.ExpectedProjectionV2)
	if e != nil {
		t.Fatal(e)
	}
	row["projection_json"] = string(projection)
	var projectionHash, castHash, capHash string
	if e = f.admin.QueryRow(context.Background(), `SELECT 'sha256:'||encode(sha256(convert_to($1,'UTF8')),'hex'),dreamecho_content.playtest_digest($1::jsonb->'characters'),dreamecho_content.playtest_digest($1::jsonb->'compatibilityRequirements')`, string(projection)).Scan(&projectionHash, &castHash, &capHash); e != nil {
		t.Fatal(e)
	}
	row["projection_hash"], row["cast_hash"], row["capability_hash"] = projectionHash, castHash, capHash
	return &authoredChoiceSQLFixture{base: f, grant: row, projection: projection, source: source}
}

func newAuthoredChoiceRuntimeFixture(t *testing.T) *authoredChoiceSQLFixture {
	t.Helper()
	f := newAuthoredChoiceSQLFixture(t)
	b := f.base
	request := choiceCanonical(t, map[string]any{"revision": f.source.Receipt.Metadata.Revision, "contentHash": f.source.Receipt.Metadata.ContentHash, "viewer": "paired_development_player", "validForSeconds": 600})
	b.tx(b.author, func(ctx context.Context) error {
		var e error
		b.grant, e = b.content.CreatePlaytestGrant(ctx, entryContentScope(b.author), content.PlaytestGrantCreateCommand{OperationID: b.id("operation", "actual_choice_grant"), GrantID: b.id("playtestgrant", "actual_choice"), WorldVersionID: b.id("worldversion", "actual_choice"), PackageID: f.source.Receipt.Metadata.PackageID, IdempotencyKey: "actual_choice_grant_01", RequestJSON: request, Binding: b.binding})
		return e
	})
	return f
}

func (f *authoredChoiceSQLFixture) launchCommand(t *testing.T) (platform.Scope, world.PlaytestWorldCommand) {
	t.Helper()
	b := f.base
	scope := b.player
	scope.InstanceID, scope.BranchID = b.id("instance", "choice"), b.id("branch", "choice")
	var request map[string]any
	if json.Unmarshal(b.example("CreatePrivatePlaytestWorldRequest"), &request) != nil {
		t.Fatal("actual client capabilities fixture")
	}
	request["locale"] = f.source.Receipt.Metadata.Locale
	caps := request["clientCapabilities"].(map[string]any)
	caps["locale"] = request["locale"]
	caps["inputModes"] = []string{"text", "choice"}
	caps["supportedCueKinds"] = []string{"scene", "dialogue", "expression", "gesture", "interaction"}
	caps["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v1", "dreamecho.private_playtest.public_projection.v2"}
	raw := choiceCanonical(t, request)
	fp, e := world.PlaytestCreationFingerprint(b.grant.Receipt.Metadata.GrantID, raw)
	if e != nil {
		t.Fatal(e)
	}
	var version []byte
	if e = b.admin.QueryRow(context.Background(), `SELECT dreamecho_content.private_playtest_version_json(g)::text FROM dreamecho_content.private_playtest_grants g WHERE grant_id=$1`, b.grant.Receipt.Metadata.GrantID).Scan(&version); e != nil {
		t.Fatal(e)
	}
	origin := choiceCanonical(t, map[string]any{"kind": "private_playtest_content", "contentOwner": map[string]any{"tenantId": b.author.TenantID, "principalId": b.author.PrincipalID, "region": b.author.Region}, "grantId": b.grant.Receipt.Metadata.GrantID, "issuedGrantRevision": 1, "version": json.RawMessage(version)})
	return scope, world.PlaytestWorldCommand{OperationID: b.id("operation", "choice_launch"), GrantID: b.grant.Receipt.Metadata.GrantID, IdempotencyKey: "actual_choice_launch_01", RequestFingerprint: fp, InstanceID: scope.InstanceID, RootBranchID: scope.BranchID, IngressSourceID: b.id("source", "choice_ingress"), OriginJSON: origin, ProjectionJSON: f.projection, RequestJSON: raw, CompatibilityJSON: []byte(`{"status":"fixture_admitted"}`)}
}

func (f *authoredChoiceSQLFixture) createWithin(ctx context.Context, scope platform.Scope, c world.PlaytestWorldCommand) (world.PlaytestCreationReceipt, error) {
	b := f.base
	got, e := b.world.CreatePlaytestWorld(ctx, entryWorldOwner(scope), c)
	if e != nil || got.Replayed {
		return got, e
	}
	_, e = b.memory.CreatePlaytestIngress(ctx, entryMemoryScope(scope), memory.PlaytestIngressCommand{SourceID: c.IngressSourceID, OperationID: c.OperationID, OriginJSON: c.OriginJSON, ProjectionJSON: c.ProjectionJSON, ExpiresAt: b.grant.Receipt.Metadata.ExpiresAt})
	return got, e
}

func (f *authoredChoiceSQLFixture) sealedGrant(t *testing.T, change func(map[string]any)) []byte {
	t.Helper()
	var row map[string]any
	if json.Unmarshal(choiceCanonical(t, f.grant), &row) != nil {
		t.Fatal("detached raw row")
	}
	if change != nil {
		change(row)
	}
	var now time.Time
	if e := f.base.admin.QueryRow(context.Background(), `SELECT clock_timestamp()`).Scan(&now); e != nil {
		t.Fatal(e)
	}
	row["created_at"], row["expires_at"] = now.UTC().Format(time.RFC3339Nano), now.UTC().Add(600*time.Second).Format(time.RFC3339Nano)
	var versionHash string
	if e := f.base.admin.QueryRow(context.Background(), `WITH x AS(SELECT jsonb_populate_record(NULL::dreamecho_content.private_playtest_grants,$1::jsonb) g) SELECT dreamecho_content.playtest_digest((dreamecho_content.private_playtest_version_json(g)-'contentVersion')||jsonb_build_object('kind','dreamecho.private_playtest.content_version.v1','contentOwner',jsonb_build_object('tenantId',(g).tenant_id,'principalId',(g).principal_id,'region',(g).region)))FROM x`, string(choiceCanonical(t, row))).Scan(&versionHash); e != nil {
		t.Fatal(e)
	}
	row["content_version"] = versionHash
	var tag string
	var metadata []byte
	if e := f.base.admin.QueryRow(context.Background(), `WITH x AS(SELECT jsonb_populate_record(NULL::dreamecho_content.private_playtest_grants,$1::jsonb)g)SELECT dreamecho_content.private_playtest_etag(g,1),jsonb_build_object('GrantID',(g).grant_id,'ViewerBindingHash',(g).viewer_binding_hash,'CreatedAt',dreamecho_content.playtest_timestamp((g).created_at),'ExpiresAt',dreamecho_content.playtest_timestamp((g).expires_at),'Version',jsonb_build_object('WorldVersionID',(g).world_version_id,'ContentRevision',jsonb_build_object('PackageID',(g).package_id,'DraftID',(g).draft_id,'Revision',(g).revision,'ContentHash',(g).content_hash,'ETag',(g).source_etag,'Locale',(g).locale),'CompilerPolicy',(g).compiler_policy,'ProjectionHash',(g).projection_hash,'CastHash',(g).cast_hash,'CapabilityHash',(g).capability_hash,'ContentVersion',(g).content_version),'Limits',jsonb_build_object('GrantDurationSeconds',600,'MaxWorldInstances',1,'MaxRootBranches',1,'MaxAcceptedTurns',16,'MaxProjectionBytes',65536,'MaxActors',2,'MaxScenes',1))FROM x`, string(choiceCanonical(t, row))).Scan(&tag, &metadata); e != nil {
		t.Fatal(e)
	}
	row["grant_etag"] = tag
	var value any
	if json.Unmarshal(metadata, &value) != nil {
		t.Fatal("grant metadata")
	}
	row["grant_metadata"] = value
	return choiceCanonical(t, row)
}

func choiceRawGrantInsert(ctx context.Context, raw []byte) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.private_playtest_grants SELECT(jsonb_populate_record(NULL::dreamecho_content.private_playtest_grants,$1::jsonb)).*`, string(raw))
	return e
}

type choiceRawWorldRow struct {
	table string
	value map[string]any
}

// Capture actual uncommitted World rows, then discard that transaction. Raw SQL
// cases replay these real rows through the ordinary Core login and force COMMIT;
// they do not call World initialization or bypass deferred database guards.
func (f *authoredChoiceSQLFixture) captureRawWorld(t *testing.T, scope platform.Scope, c world.PlaytestWorldCommand) []choiceRawWorldRow {
	t.Helper()
	var result []choiceRawWorldRow
	stop := errors.New("discard actual row capture before commit")
	k, e := f.base.manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if _, e := f.createWithin(ctx, scope, c); e != nil {
			return e
		}
		tx, _ := platform.Session(ctx)
		for _, table := range []string{"instances", "branches", "creation_receipts", "runtime_scenes", "runtime_characters", "runtime_decisions", "runtime_options", "instance_catalog", "branch_locators", "instance_entry_bindings", "private_playtest_choice_bindings"} {
			rows, e := tx.Query(ctx, `SELECT to_jsonb(r) FROM dreamecho_world.`+table+` r WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID)
			if e != nil {
				return e
			}
			for rows.Next() {
				var raw []byte
				if e = rows.Scan(&raw); e != nil {
					rows.Close()
					return e
				}
				var value map[string]any
				if e = json.Unmarshal(raw, &value); e != nil {
					rows.Close()
					return e
				}
				result = append(result, choiceRawWorldRow{table: table, value: value})
			}
			e = rows.Err()
			rows.Close()
			if e != nil {
				return e
			}
		}
		return stop
	})
	if k != platform.KnownNotCommitted || !errors.Is(e, stop) || len(result) != 13 {
		t.Fatal("actual raw World capture must rollback exactly one bootstrap", k, e, len(result))
	}
	return result
}

func (f *authoredChoiceSQLFixture) replayRawWorld(ctx context.Context, t *testing.T, scope platform.Scope, c world.PlaytestWorldCommand, original []choiceRawWorldRow, mutate func(string, map[string]any) bool) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	for _, row := range original {
		var value map[string]any
		if e = json.Unmarshal(choiceCanonical(t, row.value), &value); e != nil {
			return e
		}
		if mutate != nil && !mutate(row.table, value) {
			continue
		}
		if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.`+row.table+` SELECT(jsonb_populate_record(NULL::dreamecho_world.`+row.table+`,$1::jsonb)).*`, string(choiceCanonical(t, value))); e != nil {
			return e
		}
	}
	_, e = f.base.memory.CreatePlaytestIngress(ctx, entryMemoryScope(scope), memory.PlaytestIngressCommand{SourceID: c.IngressSourceID, OperationID: c.OperationID, OriginJSON: c.OriginJSON, ProjectionJSON: c.ProjectionJSON, ExpiresAt: f.base.grant.Receipt.Metadata.ExpiresAt})
	return e
}
