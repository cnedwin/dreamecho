//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	definition "dreamecho.local/core/internal/content/adapters/definition"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	"dreamecho.local/core/internal/content/adapters/publicationhash"
	content "dreamecho.local/core/internal/content/application/facade"
	contentDomain "dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/identity/adapters/development"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	presentation "dreamecho.local/core/internal/operations/adapters/presentation"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

// This scenario uses a local synthetic sender and actual owned PostgreSQL.
func TestApprovedPublicWorldReviewPublishActualPostgres(t *testing.T) {
	approvedPublicWorldFlow(t, nil)
}

func approvedPublicWorldFlow(t *testing.T, beforeRevoke func(*testing.T, *privatePlaytestHTTPFixture, map[string]any)) {
	t.Helper()
	f := newPrivatePlaytestHTTPWithPublicConfig(t, func(c *core.Config) {
		c.CommittedExperienceCaptureEnabled = true
		c.PresentationCompiler = presentation.NewCompiler(loadHTTPValidator(t), presentation.Config{DevelopmentFixture: true, ContentVersion: digest("forbidden-global-starter-version"), TextPolicy: textFixtureApproval{}})
	}, func(c *core.PublicCoreConfig) {
		chars := content.NewCharacterService(contentDB.NewStore(), definition.NewDecoder(loadHTTPValidator(t)), nil)
		c.Characters = chars
		c.PublicationUGC = content.NewPublicationUGCService(contentDB.NewStore(), c.Content, chars, definition.NewDecoder(loadHTTPValidator(t)), publicationhash.Hasher{})
		configurePlayerRetailTurnHTTP(t, c)
	})
	reviewerID := f.author.id("principal", "approved-reviewer")
	reviewerScope := core.Scope{TenantID: f.author.scope.TenantID, PrincipalID: reviewerID, Region: f.author.scope.Region}
	witness, ok := f.author.fixture.config.Authority.(*adapter.AttachedPrimaryWitness)
	if !ok {
		t.Fatal("actual attached witness required")
	}
	_, err := f.author.fixture.config.UnitOfWork.Within(context.Background(), reviewerScope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		for _, q := range []string{`INSERT INTO dreamecho_identity.principals VALUES($1,$2,$3)`, `INSERT INTO dreamecho_identity.session_controls VALUES($1,$2,$3,31,1,true)`} {
			if _, e := tx.Exec(ctx, q, f.author.scope.TenantID, reviewerID, f.author.scope.Region); e != nil {
				return e
			}
		}
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships VALUES($1,$2,$3,$4,'OPERATOR',1,clock_timestamp()+interval '1 hour')`, f.author.scope.TenantID, reviewerID, f.author.scope.Region, f.author.id("membership", "approved-reviewer"))
		if e != nil {
			return e
		}
		return witness.InitializeDevelopmentAuthority(ctx, reviewerScope, time.Now().Add(time.Hour))
	})
	if err != nil {
		t.Fatal("provision independently scoped reviewer", err)
	}
	// Test-admin configuration creates policy authority only, never reports or evidence.
	tx, err := f.author.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(context.Background(), `SET LOCAL ROLE dreamecho_migration_owner`); err != nil {
		t.Fatal(err)
	}
	reader := contentDomain.PublicationUGCInstalledReaderHash(publicationhash.Hasher{})
	route := contentDomain.PublicationUGCInstalledRouteHash(publicationhash.Hasher{})
	var policy string
	err = tx.QueryRow(context.Background(), `INSERT INTO dreamecho_content.publication_ugc_policies(tenant_id,region,policy_hash,policy_revision,reader_hash,route_hash,required_checks,valid_until,enabled) SELECT $1,$2,dreamecho_content.playtest_digest(jsonb_build_object('kind','dreamecho.publication_ugc.policy.v1','revision',1,'readerHash',$3::text,'routeHash',$4::text,'requiredChecks',to_jsonb(ARRAY['schema','public_projection','source_rights','asset_rights','dependency_closure','reader_compatibility','route_binding','behavior_rehearsal']::text[]),'use','catalog_preview_only')),1,$3,$4,ARRAY['schema','public_projection','source_rights','asset_rights','dependency_closure','reader_compatibility','route_binding','behavior_rehearsal']::text[],clock_timestamp()+interval '1 hour',true RETURNING policy_hash`, f.author.scope.TenantID, f.author.scope.Region, reader, route).Scan(&policy)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(context.Background(), `INSERT INTO dreamecho_content.publication_ugc_reviewer_authorizations(tenant_id,principal_id,region,authorization_id,reviewer_principal_id,policy_hash,valid_until) VALUES($1,$2,$3,$4,$5,$6,clock_timestamp()+interval '1 hour')`, f.author.scope.TenantID, f.author.scope.PrincipalID, f.author.scope.Region, f.author.id("authorization", "approved-reviewer"), reviewerID, policy)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(context.Background(), `INSERT INTO dreamecho_content.publication_ugc_validator_authorizations(tenant_id,region,authorization_id,execution_login,execution_identity,policy_hash,valid_until) VALUES($1,$2,$3,$4,'dreamecho.core_committed_rehearsal.v2',$5,clock_timestamp()+interval '1 hour')`, f.author.scope.TenantID, f.author.scope.Region, f.author.id("authorization", "approved-rehearsal"), f.author.login, policy)
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "CreateCharacterAssetRequest.json"))
	if err != nil {
		t.Fatal(err)
	}
	first := characterHTTPReceipt(t, f.author.call("POST", "/api/dreamecho/v1/character-assets", string(raw), "approved_public_role_create_01"), 201)
	id := characterMeta(first)["characterAssetId"].(string)
	revised := characterHTTPBody(t, raw, "Mira revised")
	second := characterHTTPReceipt(t, contentRevisionCall(f.author, "PUT", "/api/dreamecho/v1/character-assets/"+id, revised, "approved_public_role_update_01", characterMeta(first)["etag"].(string)), 200)
	meta := characterMeta(second)
	var author, character map[string]any
	if json.Unmarshal(f.draftBody, &author) != nil || json.Unmarshal(revised, &character) != nil {
		t.Fatal("invalid source fixture")
	}
	world := author["definition"].(map[string]any)
	slot := world["characters"].([]any)[0].(map[string]any)
	saved := character["definition"].(map[string]any)
	slot["displayName"], slot["publicDescription"] = saved["displayName"], saved["publicDescription"]
	world["scenes"].([]any)[0].(map[string]any)["characterIds"] = []any{slot["characterId"]}
	world["worldAuthoring"] = map[string]any{"schemaVersion": "1", "source": nil, "background": "A public place.", "playerIdentity": "A visitor.", "rules": "Do not infer real account facts.", "opening": map[string]any{"narration": "At the beginning.", "lines": []any{}, "suggestions": []any{}}, "statusItems": []any{}, "locationDetails": []any{}, "mediaDeclarations": []any{}}
	world["characterReferences"] = []any{map[string]any{"characterId": slot["characterId"], "characterAssetId": id, "revision": meta["revision"], "contentHash": meta["contentHash"]}}
	f.draftBody = privatePlaytestJSON(t, author)
	draft := f.draft(t)
	world["title"] = "A revised public world"
	path := "/api/dreamecho/v1/content-packages/" + draft["packageId"].(string) + "/draft"
	update := privatePlaytestHTTPValue(t, contentRevisionCall(f.author, "PUT", path, privatePlaytestJSON(t, author), "approved_public_world_update_01", draft["etag"].(string)), 200)
	updated := update["receipt"].(map[string]any)["metadata"].(map[string]any)
	target := map[string]any{"kind": "world", "targetId": draft["packageId"], "revision": updated["revision"], "contentHash": updated["contentHash"], "etag": updated["etag"]}
	readiness := privatePlaytestHTTPValue(t, f.author.call("POST", "/api/dreamecho/v1/publication-ugc-readiness-queries", string(privatePlaytestJSON(t, map[string]any{"schemaVersion": "1", "target": target})), ""), 200)
	if readiness["canSubmit"] != true {
		t.Fatal("actual policy not ready", readiness)
	}
	binding := readiness["binding"].(map[string]any)
	submit := map[string]any{"schemaVersion": "1", "target": target, "expectedBindingHash": binding["bindingHash"], "visibility": "public", "rightsDeclaration": "i_have_reviewed_and_hold_publication_rights"}
	submitted := privatePlaytestHTTPValue(t, f.author.call("POST", "/api/dreamecho/v1/publication-ugc-submissions", string(privatePlaytestJSON(t, submit)), "approved_public_submission_01"), 201)
	approvedPublicFinish(t, f, draft, updated, binding, submitted, reviewerID, beforeRevoke)
}

func approvedPublicFinish(t *testing.T, f *privatePlaytestHTTPFixture, draft, updated, binding, submitted map[string]any, reviewerID string, beforeRevoke func(*testing.T, *privatePlaytestHTTPFixture, map[string]any)) {
	t.Helper()
	issuer, err := development.NewIssuer([]byte(strings.Repeat("h", 32)), true, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, err := issuer.Issue(identityDomain.Session{TenantID: f.author.scope.TenantID, PrincipalID: reviewerID, Region: f.author.scope.Region, SessionEpoch: 31, AuthorizationVersion: 1, Roles: []identityDomain.Role{identityDomain.Operator}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	reviewer := *f.author
	reviewer.token = token
	for _, actor := range []struct {
		h          *httpFixture
		path       string
		principal  string
		permission string
	}{
		{f.author, "author-creator-workspace-access", f.author.scope.PrincipalID, "canAuthor"},
		{&reviewer, "reviewer-creator-workspace-access", reviewerID, "canReview"},
		{f.player, "creator-workspace-access", f.playerScope.PrincipalID, ""},
	} {
		access := privatePlaytestHTTPValue(t, actor.h.call("GET", "/api/dreamecho/v1/"+actor.path, "", ""), 200)
		if access["principalId"] != actor.principal || (actor.permission != "" && access[actor.permission] != true) {
			t.Fatal("distinct workspace authorization", actor.path, access)
		}
	}
	currentDraft := map[string]any{"packageId": draft["packageId"], "revision": updated["revision"], "contentHash": updated["contentHash"]}
	grant := f.grant(t, currentDraft, "approved_public_grant_01")
	var request map[string]any
	if json.Unmarshal(f.launchBody(t), &request) != nil {
		t.Fatal("client capabilities")
	}
	caps := request["clientCapabilities"].(map[string]any)
	caps["inputModes"] = []string{"text", "choice"}
	caps["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v1", choicePolicyV2, publicConsequencePolicy, twoScenePolicy, recentV5Policy}
	caps["supportedCueKinds"] = []string{"scene", "dialogue", "expression", "gesture", "interaction"}
	a := &authoredChoiceHTTP{f: f, draft: currentDraft, grant: grant, request: request}
	a.launchWorld(t)
	a.seed(t)
	turn := prepareApprovedRehearsalPlayerText(t, a)
	runApprovedRehearsalPlayerText(t, turn)
	grantMeta := grant["receipt"].(map[string]any)["grant"].(map[string]any)
	version := grantMeta["version"].(map[string]any)
	if version["compilerPolicy"] != recentV5Policy {
		t.Fatal("actual rehearsal was not V5", version)
	}
	submissionID := submitted["submissionId"].(string)
	bindingHash := binding["bindingHash"].(string)
	probe := map[string]any{"schemaVersion": "2", "submissionId": submissionID, "expectedBindingHash": bindingHash, "privateRehearsalGrantIds": []any{grantMeta["grantId"]}, "expectedPrivateProjectionHash": version["projectionHash"]}
	probed := privatePlaytestHTTPValue(t, f.author.call("POST", "/api/dreamecho/v1/publication-ugc-rehearsal-probes", string(privatePlaytestJSON(t, probe)), "approved_public_probe_01"), 201)
	validation := probed["validation"].(map[string]any)
	if validation["status"] != "PASS" {
		var coverage []byte
		err := f.author.pool.QueryRow(context.Background(), `SELECT coverage_json FROM dreamecho_content.publication_rehearsal_coverage_v2 WHERE report_id=$1`, validation["reportId"]).Scan(&coverage)
		t.Logf("actual coverage=%s readErr=%v", coverage, err)
		for _, table := range []string{"dreamecho_world.events", "dreamecho_world.event_actions", "dreamecho_operations.interaction_evidence", "dreamecho_operations.player_text_dispatch_bindings", "dreamecho_memory.content_ingress_origins", "dreamecho_memory.manifests"} {
			var count int
			e := f.author.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table+" WHERE instance_id=$1 AND branch_id=$2", a.scope.InstanceID, a.scope.BranchID).Scan(&count)
			t.Logf("rehearsal metadata table=%s rows=%d err=%v", table, count, e)
		}
		var matching []byte
		err = f.author.pool.QueryRow(context.Background(), `SELECT jsonb_build_object('business',e.business_outcome,'execution',e.execution_status,'versionMatches',e.world_version_id=g.world_version_id,'afterGrant',e.accepted_at>=g.created_at,'afterImport',e.business_terminal_at>=o.imported_at,'fresh',e.business_terminal_at>=clock_timestamp()-interval '10 minutes','sealed',m.sealed,'manifestMatches',m.actual_manifest->>'manifestHash'=e.source_manifest_hash,'manifest',m.actual_manifest)
 FROM dreamecho_content.private_playtest_grants g JOIN dreamecho_memory.content_ingress_origins o ON o.grant_id=g.grant_id JOIN dreamecho_operations.interaction_evidence e ON(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id) JOIN dreamecho_memory.manifests m ON(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.turn_id,m.run_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,e.turn_id,e.run_id) WHERE g.grant_id=$1 AND o.instance_id=$2 LIMIT 1`, grantMeta["grantId"], a.scope.InstanceID).Scan(&matching)
		t.Logf("rehearsal matching metadata=%s err=%v", matching, err)
		t.Fatal("Core did not derive a passing actual rehearsal")
	}
	reportID, reportHash := validation["reportId"].(string), validation["reportHash"].(string)
	var covered bool
	err = f.author.pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM dreamecho_content.publication_ugc_validation_reports r JOIN dreamecho_content.publication_rehearsal_coverage_v2 c USING(tenant_id,principal_id,region,report_id) JOIN dreamecho_content.publication_rehearsal_probe_commands p USING(tenant_id,principal_id,region,report_id) WHERE r.tenant_id=$1 AND r.principal_id=$2 AND r.region=$3 AND r.report_id=$4 AND r.report_hash=$5 AND r.binding_hash=$6 AND r.result='PASS' AND r.execution_identity='dreamecho.core_committed_rehearsal.v2' AND r.valid_until>clock_timestamp() AND p.submission_id=$7 AND p.idempotency_key=$8 AND c.coverage_json->>'status'='PASS' AND jsonb_array_length(c.coverage_json->'points')>0 AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements(c.coverage_json->'points') point WHERE point->>'result' IS DISTINCT FROM 'PASS' OR point->'proof' IS NULL OR point->'proof'='null'::jsonb))`, f.author.scope.TenantID, f.author.scope.PrincipalID, f.author.scope.Region, reportID, reportHash, bindingHash, submissionID, "approved_public_probe_01").Scan(&covered)
	if err != nil || !covered {
		t.Fatal("actual Core coverage absent", err)
	}
	approvedPublicAuthorityChecks(t, f, reportID, a.scope.InstanceID, a.scope.BranchID)
	query := map[string]any{"authorPrincipalId": f.author.scope.PrincipalID, "submissionId": submissionID}
	deniedReview := f.author.call("POST", "/api/dreamecho/v1/publication-ugc-review-submission-queries", string(privatePlaytestJSON(t, query)), "")
	if deniedReview.Code != 401 && deniedReview.Code != 403 {
		t.Fatalf("AUTHOR accessed independent reviewer route: %d", deniedReview.Code)
	}
	read := func(h *httpFixture, route string) map[string]any {
		return privatePlaytestHTTPValue(t, h.call("POST", "/api/dreamecho/v1/"+route, string(privatePlaytestJSON(t, query)), ""), 200)
	}
	reviewable := read(&reviewer, "publication-ugc-review-submission-queries")
	if reviewable["preview"] == nil || reviewable["validation"].(map[string]any)["reportHash"] != reportHash {
		t.Fatal("reviewer did not read actual report and preview")
	}
	review := map[string]any{"schemaVersion": "1", "authorPrincipalId": f.author.scope.PrincipalID, "submissionId": submissionID, "expectedRevision": reviewable["revision"], "expectedBindingHash": bindingHash, "decision": "approve", "reviewNote": "Reviewed the actual saved World and rehearsal report.", "expectedReportHash": reportHash}
	privatePlaytestHTTPValue(t, reviewer.call("POST", "/api/dreamecho/v1/publication-ugc-reviews", string(privatePlaytestJSON(t, review)), "approved_public_review_01"), 201)
	approved := read(f.author, "publication-ugc-submission-queries")
	if approved["status"] != "approved" || approved["reviewerPrincipalId"] != reviewerID {
		t.Fatal("independent approval missing", approved)
	}
	publish := map[string]any{"schemaVersion": "1", "submissionId": submissionID, "expectedRevision": approved["revision"], "expectedBindingHash": bindingHash, "expectedReportHash": reportHash}
	published := privatePlaytestHTTPValue(t, f.author.call("POST", "/api/dreamecho/v1/publication-ugc-publications", string(privatePlaytestJSON(t, publish)), "approved_public_publish_01"), 201)
	publication := published["publication"].(map[string]any)
	publicationID, publicationHash := publication["publicationId"].(string), publication["publicationHash"].(string)
	state := privatePlaytestHTTPValue(t, f.author.call("GET", "/api/dreamecho/v1/publication-ugc-publications/"+publicationID+"/world-release", "", ""), 200)
	if state["state"] != "not_released" {
		t.Fatal("publication unexpectedly grants entry", state)
	}
	authority := state["authority"].(map[string]any)
	caps["supportedApprovedExperimentPolicies"] = []string{"dreamecho.approved_experiment.public_projection.v2"}
	entryRequest := map[string]any{"schemaVersion": "1", "authorPrincipalId": f.author.scope.PrincipalID, "publicationId": publicationID, "expectedPublicationHash": publicationHash, "locale": authority["locale"], "clientCapabilities": caps, "validForSeconds": 300}
	before := approvedPublicCounts(t, f, publicationID)
	approvedPublicDeniedEntry(t, f, entryRequest, "approved_public_before_release_01")
	if approvedPublicCounts(t, f, publicationID) != before {
		t.Fatal("denied entry created durable effects")
	}
	requirements := authority["requiredCharacterConsents"].([]any)
	if len(requirements) == 0 {
		t.Fatal("same-owner role consent must be nonempty")
	}
	consents := make([]any, 0, len(requirements))
	for _, value := range requirements {
		role := value.(map[string]any)
		if role["ownerPrincipalId"] != f.author.scope.PrincipalID {
			t.Fatal("foreign role owner")
		}
		consents = append(consents, map[string]any{"characterAssetId": role["characterAssetId"], "revision": role["revision"], "contentHash": role["contentHash"], "declaration": "i_authorize_this_role_for_world_use", "privateConfigurationUse": "not_permitted", "privatePlanning": "not_permitted"})
	}
	release := map[string]any{"schemaVersion": "2", "action": "grant", "publicationId": publicationID, "expectedPublicationHash": publicationHash, "expectedBindingHash": bindingHash, "expectedReportHash": reportHash, "compilerPolicies": []string{"dreamecho.approved_experiment.public_projection.v2"}, "privateConfigurationUse": "not_permitted", "privatePlanning": "not_permitted", "characterConsents": consents, "locale": authority["locale"], "declaration": "i_authorize_player_world_entry", "validForSeconds": 300}
	missingConsent := make(map[string]any, len(release))
	for k, v := range release {
		missingConsent[k] = v
	}
	missingConsent["characterConsents"] = []any{}
	if err := f.validator.Validate("#/$defs/ChangeApprovedWorldReleaseRequestV2", privatePlaytestJSON(t, missingConsent)); err != nil {
		t.Fatal("missing consent negative must retain a valid typed request", err)
	}
	badRelease := f.author.call("POST", "/api/dreamecho/v1/approved-world-release-commands", string(privatePlaytestJSON(t, missingConsent)), "approved_public_missing_consent_01")
	var consentProblem struct {
		ErrorCode string
		Details   struct{ Reason string }
	}
	if json.Unmarshal(badRelease.Body.Bytes(), &consentProblem) != nil || badRelease.Code != 409 || consentProblem.ErrorCode != "DREAMECHO_APPROVED_ROLE_CONSENT_REQUIRED" || consentProblem.Details.Reason != "actual_role_versions_require_explicit_world_use_consent" {
		t.Fatalf("missing role consent admitted: %d", badRelease.Code)
	}
	approvedPublicDeniedEntry(t, f, entryRequest, "approved_public_without_consent_01")
	if approvedPublicCounts(t, f, publicationID) != before {
		t.Fatal("missing role consent left durable effects")
	}
	granted := privatePlaytestHTTPValue(t, f.author.call("POST", "/api/dreamecho/v1/approved-world-release-commands", string(privatePlaytestJSON(t, release)), "approved_public_release_01"), 201)
	releaseHash := granted["release"].(map[string]any)["releaseHash"].(string)
	if releaseHash == "" {
		t.Fatal("actual release missing")
	}
	entry := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/approved-experiment/world-instances", string(privatePlaytestJSON(t, entryRequest)), "approved_public_entry_01"), 201)
	view := entry["entryView"].(map[string]any)
	entryGrant := view["binding"].(map[string]any)["origin"].(map[string]any)["grant"].(map[string]any)
	if view["kind"] != "available" || entryGrant["viewerPrincipalId"] != f.playerScope.PrincipalID || entryGrant["publicationId"] != publicationID || entryGrant["compilerPolicy"] != "dreamecho.approved_experiment.public_projection.v2" {
		t.Fatal("actual PLAYER entry is not bound to release", entryGrant)
	}
	receipt := privatePlaytestJSON(t, entry["receipt"])
	instance := entry["receipt"].(map[string]any)["instance"].(map[string]any)["instanceId"].(string)
	branch := entry["receipt"].(map[string]any)["instance"].(map[string]any)["rootBranchId"].(string)
	approvedPublicScopedBoundaryChecks(t, f, instance, branch)
	afterEntry := approvedPublicCounts(t, f, publicationID)
	if afterEntry[0] != before[0]+1 || afterEntry[1] != before[1]+1 {
		t.Fatal("entry did not create exactly one grant and World", before, afterEntry)
	}
	replay := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/approved-experiment/world-instances", string(privatePlaytestJSON(t, entryRequest)), "approved_public_entry_01"), 201)
	if !bytes.Equal(receipt, privatePlaytestJSON(t, replay["receipt"])) || approvedPublicCounts(t, f, publicationID) != afterEntry {
		t.Fatal("original replay changed identity or produced new effects")
	}
	if beforeRevoke != nil {
		beforeRevoke(t, f, entry)
		afterEntry = approvedPublicCounts(t, f, publicationID)
	}
	revoke := map[string]any{"schemaVersion": "2", "action": "revoke", "publicationId": publicationID, "expectedPublicationHash": publicationHash, "expectedReleaseHash": releaseHash, "reason": "owner_revocation"}
	revoked := privatePlaytestHTTPValue(t, f.author.call("POST", "/api/dreamecho/v1/approved-world-release-commands", string(privatePlaytestJSON(t, revoke)), "approved_public_revoke_01"), 201)
	if revoked["release"].(map[string]any)["previousReleaseHash"] != releaseHash {
		t.Fatal("revocation did not bind release")
	}
	approvedPublicDeniedEntry(t, f, entryRequest, "approved_public_after_revoke_01")
	retired := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/world-instances/"+instance+"/approved-experiment-entry-view", "", ""), 200)
	if retired["kind"] != "unavailable" {
		t.Fatal("revoked World remained readable")
	}
	recovered := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/approved-experiment/world-instances", string(privatePlaytestJSON(t, entryRequest)), "approved_public_entry_01"), 201)
	if !bytes.Equal(receipt, privatePlaytestJSON(t, recovered["receipt"])) || recovered["entryView"].(map[string]any)["kind"] != "unavailable" || approvedPublicCounts(t, f, publicationID) != afterEntry {
		t.Fatal("recovery resurrected or duplicated original")
	}
}

func approvedPublicDeniedEntry(t *testing.T, f *privatePlaytestHTTPFixture, body map[string]any, key string) {
	t.Helper()
	w := f.player.call("POST", "/api/dreamecho/v1/approved-experiment/world-instances", string(privatePlaytestJSON(t, body)), key)
	var problem struct{ ErrorCode string }
	if json.Unmarshal(w.Body.Bytes(), &problem) != nil || w.Code != 409 || problem.ErrorCode != "DREAMECHO_PUBLICATION_EVIDENCE_REQUIRED" {
		t.Fatalf("entry denial: %d %s", w.Code, w.Body.String())
	}
}

func approvedPublicCounts(t *testing.T, f *privatePlaytestHTTPFixture, publication string) [6]int64 {
	t.Helper()
	var result [6]int64
	err := f.author.pool.QueryRow(context.Background(), `SELECT
 (SELECT count(*) FROM dreamecho_content.approved_experiment_access_grants WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND author_principal_id=$4 AND publication_id=$5),
 (SELECT count(*) FROM dreamecho_world.approved_experiment_entries WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND grant_author_principal_id=$4 AND publication_id=$5),
 (SELECT count(*) FROM dreamecho_commerce.player_turn_admissions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
 (SELECT count(*) FROM dreamecho_commerce.retail_orders_v1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
 (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
 (SELECT count(*) FROM dreamecho_commerce.ledger_transactions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, f.playerScope.TenantID, f.playerScope.PrincipalID, f.playerScope.Region, f.author.scope.PrincipalID, publication).Scan(&result[0], &result[1], &result[2], &result[3], &result[4], &result[5])
	if err != nil {
		t.Fatal("read-only original effect counts", err)
	}
	return result
}

func approvedPublicAuthorityChecks(t *testing.T, f *privatePlaytestHTTPFixture, report, instance, branch string) {
	t.Helper()
	for _, spec := range []struct {
		signature string
		core      bool
	}{
		{"dreamecho_content.run_publication_rehearsal_probe_v2(text,text,text,jsonb)", false},
		{"dreamecho_content.publication_coverage_probe_v2(text,text,text,jsonb,text[],jsonb)", false},
		{"dreamecho_memory.approved_projection_intake_allowed(text,text,text,text,text,text,bigint,text)", true},
		{"dreamecho_world.assert_approved_experiment_state(text,text,text,text,text,boolean)", true},
	} {
		var owner string
		var definer, public, runtime, discovery, coreExec bool
		err := f.author.pool.QueryRow(context.Background(), `SELECT pg_get_userbyid(p.proowner),p.prosecdef,EXISTS(SELECT 1 FROM aclexplode(coalesce(p.proacl,acldefault('f',p.proowner))) x WHERE x.grantee=0 AND x.privilege_type='EXECUTE'),has_function_privilege('dreamecho_runtime',p.oid,'EXECUTE'),has_function_privilege('dreamecho_job_discovery',p.oid,'EXECUTE'),has_function_privilege('dreamecho_core',p.oid,'EXECUTE') FROM pg_proc p WHERE p.oid=to_regprocedure($1)`, spec.signature).Scan(&owner, &definer, &public, &runtime, &discovery, &coreExec)
		if err != nil || owner != "dreamecho_publication_gate" || !definer || public || runtime || discovery || coreExec != spec.core {
			t.Fatalf("function owner/ACL %s: owner=%s definer=%v public=%v runtime=%v discovery=%v core=%v err=%v", spec.signature, owner, definer, public, runtime, discovery, coreExec, err)
		}
	}
	var coreGrantRead, gateMemoryCreate bool
	err := f.author.pool.QueryRow(context.Background(), `SELECT has_table_privilege('dreamecho_core','dreamecho_content.approved_experiment_access_grants','SELECT'),has_schema_privilege('dreamecho_publication_gate','dreamecho_memory','CREATE')`).Scan(&coreGrantRead, &gateMemoryCreate)
	if err != nil || coreGrantRead || gateMemoryCreate {
		t.Fatal("protected grant or memory ACL widened", coreGrantRead, gateMemoryCreate, err)
	}
	var same bool
	err = f.author.pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM dreamecho_content.publication_rehearsal_coverage_v2 c CROSS JOIN LATERAL jsonb_array_elements(c.coverage_json->'points') pt JOIN dreamecho_commerce.player_turn_admissions a ON(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id)=($1,$2,$3,pt#>>'{proof,instanceId}',pt#>>'{proof,branchId}',pt#>>'{proof,turnId}',pt#>>'{proof,runId}') JOIN dreamecho_operations.player_text_dispatch_bindings b ON(b.tenant_id,b.principal_id,b.region,b.instance_id,b.branch_id,b.turn_id,b.run_id)=(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id) JOIN dreamecho_operations.dispatch_authorizations d ON(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.turn_id,d.run_id,d.dispatch_id)=(b.tenant_id,b.principal_id,b.region,b.instance_id,b.branch_id,b.turn_id,b.run_id,b.dispatch_id) WHERE c.tenant_id=$1 AND c.principal_id=$4 AND c.region=$3 AND c.report_id=$5 AND pt#>>'{requirement,kind}'='actor' AND pt#>>'{proof,instanceId}'=$6 AND pt#>>'{proof,branchId}'=$7 AND b.actor_character_id=pt#>>'{requirement,objectId}' AND pt#>>'{proof,acceptedRouteHash}'=a.route_hash AND b.binding_json::jsonb#>>'{budget,body,acceptedRouteHash}'=a.route_hash AND pt#>>'{proof,dispatchRouteHash}'=d.route_hash AND d.route_hash=b.factory_route_hash AND d.status='SUCCEEDED')`, f.playerScope.TenantID, f.playerScope.PrincipalID, f.playerScope.Region, f.author.scope.PrincipalID, report, instance, branch).Scan(&same)
	if err != nil || !same {
		t.Fatal("coverage does not bind actual same-turn admission and physical dispatch", err)
	}
}
