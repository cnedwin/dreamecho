//go:build integration

package postgres_test

import (
	"context"
	definition "dreamecho.local/core/internal/content/adapters/definition"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	dev "dreamecho.local/core/internal/identity/adapters/development"
	identity "dreamecho.local/core/internal/identity/application/facade"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	operationsDB "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"strings"
	"testing"
	"time"
)

// Equal complete bytes in an independently saved original are not a DAG edge.
func TestGenerationAdoptionActualLogicalErasurePreservesIndependentSameHash(t *testing.T) {
	for _, world := range []bool{false, true} {
		name := "character"
		if world {
			name = "world"
		}
		t.Run(name, func(t *testing.T) {
			own := actualAdoptionOwnerFixture(t, world)
			cursor, cursorErr := definition.NewDraftCatalogCursorCodec(make([]byte, 32), time.Minute)
			if cursorErr != nil {
				t.Fatal(cursorErr)
			}
			own.h = generationAdoptionHTTP(t, own.x, func(c *core.PublicCoreConfig) {
				c.DraftCatalog = content.NewDraftCatalogService(contentDB.NewStore(), cursor)
			})
			scope := own.x.f.scope
			actor := content.GenerationSourceActor{Scope: content.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}, Purpose: "author_result_read", SessionEpoch: 19, AuthorizationVersion: 1, SubjectExpiresAt: time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano)}
			var next []byte
			k, e := own.x.f.within(func(ctx context.Context) error {
				source, e := own.x.config.GenerationSources.Read(ctx, actor, own.source)
				if e != nil {
					return e
				}
				next, e = content.ApplyGenerationAdoptionField(own.request.Field, own.request.Definition, source.CanonicalBody)
				return e
			})
			if e != nil || k != platform.Committed {
				t.Fatal(k, e)
			}
			create := map[string]any{"definition": json.RawMessage(next)}
			createPath := "/api/dreamecho/v1/character-assets"
			idKey := "characterAssetId"
			target := own.request.Target.CharacterAssetID
			getPath := createPath + "/" + target
			if world {
				create["locale"] = own.request.Target.Locale
				createPath = "/api/dreamecho/v1/content-packages"
				idKey = "packageId"
				target = own.request.Target.PackageID
				getPath = createPath + "/" + target + "/draft"
			}
			raw, _ := json.Marshal(create)
			created := decodeContentHTTP(t, own.h.call("POST", createPath, string(raw), "logical_independent_original_01"), 201)
			metadata := created
			if !world {
				metadata = created["receipt"].(map[string]any)["metadata"].(map[string]any)
			}
			independentID := metadata[idKey].(string)
			if independentID == target {
				t.Fatal("independent target required")
			}
			var independentRoots int
			e = own.x.f.admin.QueryRow(context.Background(), `SELECT count(*)FROM dreamecho_content.generation_adoption_roots WHERE tenant_id=$1 AND principal_id=$2 AND target_id=$3`, scope.TenantID, scope.PrincipalID, independentID).Scan(&independentRoots)
			if e != nil || independentRoots != 0 {
				t.Fatal("independent original has roots", independentRoots, e)
			}
			adopted := decodeContentHTTP(t, own.h.call("POST", "/api/dreamecho/v1/generated-content-adoptions", string(own.raw), "logical_adopted_source_01"), 201)
			after := adopted["receipt"].(map[string]any)["metadata"].(map[string]any)
			if after["contentHash"] != metadata["contentHash"] {
				t.Fatal("complete bodies must have identical hash")
			}
			var body map[string]any
			json.Unmarshal(next, &body)
			body[own.request.Field] = "Human successor retains recorded generation ancestry"
			update := map[string]any{"definition": body}
			if world {
				update["locale"] = own.request.Target.Locale
			}
			human, _ := json.Marshal(update)
			decodeContentHTTP(t, contentRevisionCall(own.h, "PUT", getPath, human, "logical_human_successor_02", after["etag"].(string)), 200)
			var grants []string
			if world {
				grants = logicalErasurePlaytestGrants(t, own, []map[string]any{after, metadata})
			}
			actor.Purpose = "erase"
			k, e = own.x.f.within(func(ctx context.Context) error {
				gov, e := own.x.config.GenerationSources.LockGovernance(ctx, actor, content.GenerationWriteLock)
				if e != nil {
					return e
				}
				_, e = own.x.config.GenerationSources.Erase(ctx, actor, content.GenerationSourceErase{Reference: own.source, ErasureID: own.h.id("erasure", "logical-same-hash-source"), ExpectedGovernanceEpoch: gov.Revision})
				return e
			})
			if e != nil || k != platform.Committed {
				t.Fatal("source erase", k, e)
			}
			if world {
				var revokedA, keptB bool
				e = own.x.f.admin.QueryRow(context.Background(), `SELECT(SELECT projection_json IS NULL AND EXISTS(SELECT 1 FROM dreamecho_content.private_playtest_revocations z WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.grant_id=g.grant_id AND z.kind='source_erasure'AND z.cause_scope='logical_revision')FROM dreamecho_content.private_playtest_grants g WHERE tenant_id=$1 AND grant_id=$2),(SELECT projection_json IS NOT NULL AND NOT EXISTS(SELECT 1 FROM dreamecho_content.private_playtest_revocations z WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.grant_id=g.grant_id)FROM dreamecho_content.private_playtest_grants g WHERE tenant_id=$1 AND grant_id=$3)`, scope.TenantID, grants[0], grants[1]).Scan(&revokedA, &keptB)
				if e != nil || !revokedA || !keptB {
					t.Fatal("exact existing playtest grant invalidation", revokedA, keptB, e)
				}
			}
			current := decodeContentHTTP(t, own.h.call("GET", getPath, "", ""), 200)["snapshot"].(map[string]any)
			if current["availability"] != "erased" {
				t.Fatal("known human successor remains readable")
			}
			independentPath := createPath + "/" + independentID
			if world {
				independentPath += "/draft"
			}
			independent := decodeContentHTTP(t, own.h.call("GET", independentPath, "", ""), 200)["snapshot"].(map[string]any)
			if independent["availability"] != "available" || performanceCanonical(t, independent["definition"]) != performanceCanonical(t, json.RawMessage(next)) {
				t.Fatal("independent same-byte original incorrectly erased", independent["availability"])
			}
			historyPath := "/api/dreamecho/v1/character-asset-revision-read-queries"
			if world {
				historyPath = "/api/dreamecho/v1/content-draft-revision-read-queries"
			}
			q, _ := json.Marshal(map[string]any{idKey: target, "revision": 2})
			history := decodeContentHTTP(t, own.h.call("POST", historyPath, string(q), ""), 200)
			if history["availability"] != "erased" || history["erasureScope"] != "logical_revision" {
				t.Fatal("adopted historical version lacks exact logical erasure", history)
			}
			// Physical storage is shared only while B remains an independent live reference.
			bodyTable := "character_definition_bodies"
			kind := "character_revision"
			if world {
				bodyTable = "private_definition_bodies"
				kind = "world_draft_revision"
			}
			successorHash := current["metadata"].(map[string]any)["contentHash"].(string)
			var sharedAlive, lastRefPurged, forceRLS, deniedRoles bool
			e = own.x.f.admin.QueryRow(context.Background(), `SELECT(SELECT body_state='ACTIVE'AND definition_json IS NOT NULL FROM dreamecho_content.`+bodyTable+` WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND content_hash=$4),(SELECT body_state='ERASED'AND definition_json IS NULL FROM dreamecho_content.`+bodyTable+` WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND content_hash=$5),(SELECT relrowsecurity AND relforcerowsecurity FROM pg_class WHERE oid='dreamecho_content.generation_revision_suppressions'::regclass),NOT(has_table_privilege('dreamecho_runtime','dreamecho_content.generation_revision_suppressions','SELECT')OR has_table_privilege('dreamecho_job_discovery','dreamecho_content.generation_revision_suppressions','SELECT')OR has_table_privilege('dreamecho_core','dreamecho_content.generation_revision_suppressions','UPDATE')OR has_table_privilege('dreamecho_core','dreamecho_content.generation_revision_suppressions','DELETE'))`, scope.TenantID, scope.PrincipalID, scope.Region, after["contentHash"], successorHash).Scan(&sharedAlive, &lastRefPurged, &forceRLS, &deniedRoles)
			if e != nil || !sharedAlive || !lastRefPurged || !forceRLS || !deniedRoles {
				t.Fatal("shared/last-reference physical state or role closure", sharedAlive, lastRefPurged, forceRLS, deniedRoles, e)
			}
			originalBody, _ := json.Marshal(body)
			k, e = own.x.f.within(func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				_, e := tx.Exec(ctx, `UPDATE dreamecho_content.`+bodyTable+` SET body_state='ACTIVE',definition_json=$5,erased_at=NULL WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND content_hash=$4`, scope.TenantID, scope.PrincipalID, scope.Region, successorHash, string(originalBody))
				return e
			})
			if e == nil || k == platform.Committed {
				t.Fatal("physical tombstone restored")
			}
			k, e = own.x.f.within(func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				_, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.generation_revision_suppressions(tenant_id,principal_id,region,target_kind,target_id,target_revision,content_hash,erasure_id)VALUES($1,$2,$3,$4,$5,1,$6,$7)`, scope.TenantID, scope.PrincipalID, scope.Region, kind, independentID, metadata["contentHash"], own.h.id("erasure", "forged-independent-marker"))
				return e
			})
			if e == nil || k == platform.Committed {
				t.Fatal("independent marker forged")
			}
			var aErased, bErased bool
			aDraft := ""
			bDraft := ""
			if world {
				aDraft = own.request.Target.DraftID
				bDraft = metadata["draftId"].(string)
			}
			k, e = own.x.f.within(func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				return tx.QueryRow(ctx, `SELECT(dreamecho_content.visit_generation_source($1,$2,$3,$4,ARRAY[]::text[],'{}'::jsonb,0)->>'erased')::boolean,(dreamecho_content.visit_generation_source($1,$2,$3,$5,ARRAY[]::text[],'{}'::jsonb,0)->>'erased')::boolean`, scope.TenantID, scope.PrincipalID, scope.Region, kind+"|"+target+"|"+aDraft+"|2|"+strings.TrimPrefix(after["contentHash"].(string), "sha256:"), kind+"|"+independentID+"|"+bDraft+"|1|"+strings.TrimPrefix(metadata["contentHash"].(string), "sha256:")).Scan(&aErased, &bErased)
			})
			if e != nil || k != platform.Committed || !aErased || bErased {
				t.Fatal("actual old bounded DAG visitor changed independent source", aErased, bErased, e)
			}
			actor.Purpose = "author_result_read"
			k, e = own.x.f.within(func(ctx context.Context) error {
				record, e := own.x.config.GenerationSources.Read(ctx, actor, own.source)
				if e == nil && (len(record.CanonicalBody) != 0 || record.ResolvedState != content.GenerationErased) {
					return errors.New("erased actual result body recovered")
				}
				return e
			})
			if e != nil || k != platform.Committed {
				t.Fatal("governed erased result metadata read", k, e)
			}
			for _, statement := range []string{"UPDATE dreamecho_content.generation_revision_suppressions SET content_hash=content_hash", "DELETE FROM dreamecho_content.generation_revision_suppressions"} {
				k, e = own.x.f.within(func(ctx context.Context) error {
					tx, _ := platform.Session(ctx)
					_, e := tx.Exec(ctx, statement)
					return e
				})
				if e == nil || k == platform.Committed {
					t.Fatal("logical tombstone DML accepted")
				}
			}
			k, e = own.x.f.within(func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				if _, e := tx.Exec(ctx, `SELECT set_config('dreamecho.principal_id',$1,true)`, own.h.id("principal", "different-marker-owner")); e != nil {
					return e
				}
				var count int
				if e := tx.QueryRow(ctx, `SELECT count(*)FROM dreamecho_content.generation_revision_suppressions`).Scan(&count); e != nil {
					return e
				}
				if count != 0 {
					return errors.New("foreign owner read logical tombstones")
				}
				return nil
			})
			if e != nil || k != platform.Committed {
				t.Fatal("actual owner RLS", k, e)
			}
			var denied int
			if e = own.x.f.discovery.QueryRow(context.Background(), `SELECT count(*)FROM dreamecho_content.generation_revision_suppressions`).Scan(&denied); e == nil {
				t.Fatal("actual discovery LOGIN read logical tombstones")
			}
			runtimeLogin := "de_lg_rt_" + strings.TrimPrefix(own.h.id("role", "logical-runtime"), "de_role_")
			quoted := pgx.Identifier{runtimeLogin}.Sanitize()
			password := fixtureLoginPassword(t)
			if _, e = own.x.f.admin.Exec(context.Background(), "CREATE ROLE "+quoted+" LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '"+password+"'"); e != nil {
				t.Fatal(e)
			}
			if _, e = own.x.f.admin.Exec(context.Background(), "GRANT dreamecho_runtime TO "+quoted); e != nil {
				t.Fatal(e)
			}
			runtimeCfg := own.x.f.admin.Config().Copy()
			runtimeCfg.ConnConfig.User = runtimeLogin
			runtimeCfg.ConnConfig.Password = password
			runtimePool, e := pgxpool.NewWithConfig(context.Background(), runtimeCfg)
			if e != nil {
				t.Fatal(e)
			}
			t.Cleanup(func() {
				runtimePool.Close()
				if _, e := own.x.f.admin.Exec(context.Background(), "DROP ROLE "+quoted); e != nil {
					t.Error(e)
				}
			})
			if e = runtimePool.QueryRow(context.Background(), `SELECT count(*)FROM dreamecho_content.generation_revision_suppressions`).Scan(&denied); e == nil {
				t.Fatal("actual Runtime LOGIN read logical tombstones")
			}
			listPath := "/api/dreamecho/v1/character-asset-list-queries"
			listBody := map[string]any{"limit": 16, "cursor": nil, "status": "active", "search": "", "tags": []string{}}
			if world {
				listPath = "/api/dreamecho/v1/content-package-list-queries"
				listBody = map[string]any{"limit": 16, "cursor": nil}
			}
			listJSON, _ := json.Marshal(listBody)
			page := decodeContentHTTP(t, own.h.call("POST", listPath, string(listJSON), ""), 200)
			foundB := false
			for _, v := range page["items"].([]any) {
				id := v.(map[string]any)["metadata"].(map[string]any)[idKey]
				if id == target {
					t.Fatal("logical erased target still in current catalog")
				}
				if id == independentID {
					foundB = true
				}
			}
			if !foundB {
				t.Fatal("independent original missing from catalog")
			}
			replay := decodeContentHTTP(t, own.h.call("POST", "/api/dreamecho/v1/generated-content-adoptions", string(own.raw), "logical_adopted_source_01"), 200)
			if performanceCanonical(t, replay) != performanceCanonical(t, adopted) {
				t.Fatal("bodyless original changed")
			}
			stale := contentRevisionCall(own.h, "PUT", getPath, human, "logical_no_revive_old_03", after["etag"].(string))
			if stale.Code < 400 {
				t.Fatal("erased target revived", stale.Code)
			}
			if e = own.x.f.admin.QueryRow(context.Background(), `SELECT count(*)FROM dreamecho_content.generation_adoption_roots WHERE tenant_id=$1 AND principal_id=$2 AND target_id=$3`, scope.TenantID, scope.PrincipalID, independentID).Scan(&independentRoots); e != nil || independentRoots != 0 {
				t.Fatal("independent provenance changed", independentRoots, e)
			}
			// Explicit owner-hash erasure intentionally remains broader than DAG erasure.
			k, e = own.x.f.within(func(ctx context.Context) error {
				cs := actor.Scope
				if world {
					_, e := own.x.config.Content.EraseRevision(ctx, cs, content.RevisionErasureCommand{PackageID: target, Revision: 2, ErasureID: own.h.id("erasure", "explicit-owner-hash")})
					return e
				}
				_, e := own.x.config.Characters.EraseVersion(ctx, cs, content.CharacterErasureCommand{CharacterAssetID: target, Revision: 2, ErasureID: own.h.id("erasure", "explicit-owner-hash")})
				return e
			})
			if e != nil || k != platform.Committed {
				t.Fatal("explicit owner-hash erasure upgrade", k, e)
			}
			explicit := decodeContentHTTP(t, own.h.call("GET", independentPath, "", ""), 200)["snapshot"].(map[string]any)
			if explicit["availability"] != "erased" {
				t.Fatal("explicit owner-hash no longer erases equal-byte B")
			}
		})
	}
}

// Bootstraps actual typed participants through Identity on the same assigned
// HTTP LOGIN, then uses the existing Content grant service. No UI/live grant.
func logicalErasurePlaytestGrants(t *testing.T, own adoptionOwnerFixture, versions []map[string]any) []string {
	t.Helper()
	ctx := context.Background()
	scope := own.x.f.scope
	viewer := core.Scope{TenantID: scope.TenantID, PrincipalID: own.h.id("principal", "logical-grant-viewer"), Region: scope.Region}
	membership := own.h.id("membership", "logical-grant-viewer")
	_, e := own.x.f.admin.Exec(ctx, `INSERT INTO dreamecho_identity.principals VALUES($1,$2,$3);`, viewer.TenantID, viewer.PrincipalID, viewer.Region)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = own.x.f.admin.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls VALUES($1,$2,$3,23,1,true)`, viewer.TenantID, viewer.PrincipalID, viewer.Region); e != nil {
		t.Fatal(e)
	}
	if _, e = own.x.f.admin.Exec(ctx, `INSERT INTO dreamecho_identity.memberships VALUES($1,$2,$3,$4,'PLAYER',1,clock_timestamp()+interval '1 hour')`, viewer.TenantID, viewer.PrincipalID, viewer.Region, membership); e != nil {
		t.Fatal(e)
	}
	cfg := own.x.f.admin.Config().Copy()
	cfg.ConnConfig.User = own.h.login
	cfg.ConnConfig.Password = own.h.loginPool.Config().ConnConfig.Password
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(pool.Close)
	manager, e := platform.NewManager(pool, platform.Options{LockTimeout: time.Second, StatementTimeout: 3 * time.Second, TransactionTimeout: 4 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	attached, ok := own.h.fixture.config.Authority.(*operationsDB.AttachedPrimaryWitness)
	if !ok {
		t.Fatal("actual attached writer required")
	}
	k, e := manager.Within(ctx, platform.Scope{TenantID: viewer.TenantID, PrincipalID: viewer.PrincipalID, Region: viewer.Region}, func(tx context.Context) error {
		return attached.InitializeDevelopmentAuthority(tx, viewer, time.Now().Add(time.Hour))
	})
	if e != nil || k != platform.Committed {
		t.Fatal(k, e)
	}
	var authorMembership string
	if e = own.x.f.admin.QueryRow(ctx, `SELECT membership_id FROM dreamecho_identity.memberships WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND role_name='AUTHOR'`, scope.TenantID, scope.PrincipalID, scope.Region).Scan(&authorMembership); e != nil {
		t.Fatal(e)
	}
	configuration := digest("logical-adoption-real-pair:" + t.Name())
	if _, e = own.x.f.admin.Exec(ctx, `INSERT INTO dreamecho_identity.playtest_pair_assignments(tenant_id,region,author_principal_id,viewer_principal_id,author_membership_id,viewer_membership_id,core_login,configuration_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, scope.TenantID, scope.Region, scope.PrincipalID, viewer.PrincipalID, authorMembership, membership, own.h.login, configuration); e != nil {
		t.Fatal(e)
	}
	issuer, e := dev.NewIssuer([]byte(strings.Repeat("h", 32)), true, time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	viewerToken, e := issuer.Issue(identityDomain.Session{TenantID: viewer.TenantID, PrincipalID: viewer.PrincipalID, Region: viewer.Region, SessionEpoch: 23, AuthorizationVersion: 1, Roles: []identityDomain.Role{identityDomain.Player}}, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	for _, token := range []string{own.h.token, viewerToken} {
		subject, e := own.x.config.Identity.Decode(token, time.Now())
		if e != nil {
			t.Fatal(e)
		}
		k, e = manager.Within(ctx, platform.Scope{TenantID: subject.TenantID, PrincipalID: subject.PrincipalID, Region: subject.Region}, func(tx context.Context) error {
			_, e := own.x.config.Identity.InitializePlaytestParticipant(tx, subject, configuration)
			return e
		})
		if e != nil || k != platform.Committed {
			t.Fatal("actual participant initialization", k, e)
		}
	}
	var ids []string
	k, e = manager.Within(ctx, platform.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}, func(tx context.Context) error {
		pair, e := own.x.config.Identity.ReadPlaytestPair(tx, identity.PlaytestScope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region})
		if e != nil {
			return e
		}
		stamp := func(w identity.PlaytestParticipantWitness) content.PlaytestParticipantWitness {
			return content.PlaytestParticipantWitness{ControlRevision: w.ControlRevision, SessionEpoch: *w.SessionEpoch, AuthorizationVersion: *w.AuthorizationVersion, AuthorityGeneration: *w.AuthorityGeneration}
		}
		a := pair.Assignment
		binding := content.PlaytestViewerBinding{Pairing: content.PlaytestPairingBinding{TenantID: a.TenantID, Region: a.Region, IssuerPrincipalID: a.AuthorPrincipalID, ViewerPrincipalID: a.ViewerPrincipalID, PairingConfigurationHash: a.ConfigurationHash, CoreLogin: a.CoreLogin, IssuerMembershipID: a.AuthorMembershipID, ViewerMembershipID: a.ViewerMembershipID}, Issuer: stamp(pair.Author), Viewer: stamp(pair.Viewer)}
		for n, m := range versions {
			raw, _ := json.Marshal(map[string]any{"revision": m["revision"], "contentHash": m["contentHash"], "viewer": "paired_development_player", "validForSeconds": 600})
			id := own.h.id("playtestgrant", "logical-grant-"+string(rune('a'+n)))
			_, e = own.x.config.Content.CreatePlaytestGrant(tx, content.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}, content.PlaytestGrantCreateCommand{OperationID: own.h.id("operation", "logical-grant-"+string(rune('a'+n))), GrantID: id, WorldVersionID: own.h.id("worldversion", "logical-grant-"+string(rune('a'+n))), PackageID: m["packageId"].(string), IdempotencyKey: "logical_grant_create_" + string(rune('a'+n)) + "_01", RequestJSON: raw, Binding: binding})
			if e != nil {
				return e
			}
			ids = append(ids, id)
		}
		return nil
	})
	if e != nil || k != platform.Committed {
		t.Fatal("actual retained grants", k, e)
	}
	return ids
}
