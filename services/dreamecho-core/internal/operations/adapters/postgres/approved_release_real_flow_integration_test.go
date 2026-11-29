//go:build integration && !dreamecho_engineering

package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func approvedReleaseRealObject(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var v map[string]any
	approvedReleaseRealDecode(t, raw, &v)
	return v
}
func approvedReleaseRealChild(t *testing.T, v map[string]any, key string) map[string]any {
	t.Helper()
	m, ok := v[key].(map[string]any)
	if !ok {
		t.Fatal("actual required object missing", key)
	}
	return m
}
func approvedReleaseRealString(t *testing.T, v map[string]any, key string) string {
	t.Helper()
	s, ok := v[key].(string)
	if !ok || s == "" {
		t.Fatal("actual required reference missing", key)
	}
	return s
}

// This is an opt-in, real HTTP + PostgreSQL integration scenario, not a mock
// harness. It starts from a configured pending submission with fresh actual
// rehearsal history. It never INSERTs memberships, reports, approvals, grants,
// dispatches or PASS results, and does not itself execute a model or buy a route.
func TestApprovedWorldRealPublicationRoleConsentEntryAndRevocation(t *testing.T) {
	f := approvedReleaseRealFixtureFromEnvironment(t)
	m := f.manifest
	key := func(step string) string { return m.CommandPrefix + "_" + step }
	for _, actor := range []struct{ role, path, principal string }{{"AUTHOR", "author-creator-workspace-access", m.AuthorPrincipalID}, {"REVIEWER", "reviewer-creator-workspace-access", m.ReviewerPrincipalID}, {"PLAYER", "creator-workspace-access", m.PlayerPrincipalID}} {
		access := approvedReleaseRealObject(t, f.success(t, actor.role, http.MethodGet, actor.path, "", "CreatorWorkspaceAccessV1", nil, "", 200))
		if access["principalId"] != actor.principal || (actor.role == "AUTHOR" && access["canAuthor"] != true) || (actor.role == "REVIEWER" && access["canReview"] != true) {
			t.Fatal("actual independently configured workspace authority is missing", actor.role)
		}
	}
	submissionQuery := map[string]any{"authorPrincipalId": m.AuthorPrincipalID, "submissionId": m.SubmissionID}
	readSubmission := func(role, path string) map[string]any {
		return approvedReleaseRealObject(t, f.success(t, role, http.MethodPost, path, "PublicationUGCSubmissionQueryV1", "PublicationUGCSubmissionV1", submissionQuery, "", 200))
	}
	submitted := readSubmission("AUTHOR", "publication-ugc-submission-queries")
	binding := approvedReleaseRealChild(t, submitted, "binding")
	if submitted["status"] != "pending" || binding["bindingHash"] != m.ExpectedBindingHash || approvedReleaseRealChild(t, binding, "target")["kind"] != "world" {
		t.Fatal("requires a fresh pending exact saved World submission; no fixture row is repaired or reset")
	}
	probe := approvedReleaseRealObject(t, f.success(t, "AUTHOR", http.MethodPost, "publication-ugc-rehearsal-probes", "PublicationRehearsalProbeRequestV2", "PublicationRehearsalProbeReceiptV1", map[string]any{"schemaVersion": "2", "submissionId": m.SubmissionID, "expectedBindingHash": m.ExpectedBindingHash, "privateRehearsalGrantIds": m.PrivateRehearsalGrantIDs, "expectedPrivateProjectionHash": m.ExpectedPrivateProjectionHash}, key("probe"), 201))
	validation := approvedReleaseRealChild(t, probe, "validation")
	if validation["status"] != "PASS" {
		t.Fatal("real rehearsal is not PASS; complete actual coverage/configuration instead of fabricating a report")
	}
	reportID, reportHash := approvedReleaseRealString(t, validation, "reportId"), approvedReleaseRealString(t, validation, "reportHash")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	var actualCoverage bool
	e := f.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_content.publication_ugc_validation_reports r JOIN dreamecho_content.publication_rehearsal_coverage_v2 c USING(tenant_id,principal_id,region,report_id) JOIN dreamecho_content.publication_rehearsal_probe_commands p USING(tenant_id,principal_id,region,report_id) WHERE r.tenant_id=$1 AND r.principal_id=$2 AND r.region=$3 AND r.report_id=$4 AND r.report_hash=$5 AND r.binding_hash=$6 AND r.result='PASS' AND r.execution_identity='dreamecho.core_committed_rehearsal.v2' AND r.valid_until>clock_timestamp() AND p.submission_id=$7 AND p.idempotency_key=$8 AND c.coverage_json->>'status'='PASS' AND jsonb_array_length(c.coverage_json->'points')>0 AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements(c.coverage_json->'points') point WHERE point->>'result' IS DISTINCT FROM 'PASS' OR point->'proof' IS NULL OR point->'proof'='null'::jsonb))`, m.TenantID, m.AuthorPrincipalID, m.Region, reportID, reportHash, m.ExpectedBindingHash, m.SubmissionID, key("probe")).Scan(&actualCoverage)
	cancel()
	if e != nil || !actualCoverage {
		t.Fatal("same real database does not corroborate trusted current V2 coverage and probe", e)
	}
	// The reviewer reads the exact live preview and actual report under its own
	// independently authorized session, rather than replacing author identity.
	reviewable := readSubmission("REVIEWER", "publication-ugc-review-submission-queries")
	reviewedValidation := approvedReleaseRealChild(t, reviewable, "validation")
	if reviewable["preview"] == nil || reviewedValidation["status"] != "PASS" || reviewedValidation["reportHash"] != reportHash {
		t.Fatal("independent reviewer cannot read the exact current report/preview")
	}
	f.success(t, "REVIEWER", http.MethodPost, "publication-ugc-reviews", "ReviewPublicationUGCRequestV1", "PublicationUGCCommandReceiptV1", map[string]any{"schemaVersion": "1", "authorPrincipalId": m.AuthorPrincipalID, "submissionId": m.SubmissionID, "expectedRevision": reviewable["revision"], "expectedBindingHash": m.ExpectedBindingHash, "decision": "approve", "reviewNote": "Scratch integration review of the exact displayed World, source bindings and actual complete rehearsal report.", "expectedReportHash": reportHash}, key("review"), 201)
	approved := readSubmission("AUTHOR", "publication-ugc-submission-queries")
	if approved["status"] != "approved" || approved["reviewerPrincipalId"] != m.ReviewerPrincipalID {
		t.Fatal("independent actual approval missing")
	}
	published := approvedReleaseRealObject(t, f.success(t, "AUTHOR", http.MethodPost, "publication-ugc-publications", "PublishPublicationUGCRequestV1", "PublicationUGCCommandReceiptV1", map[string]any{"schemaVersion": "1", "submissionId": m.SubmissionID, "expectedRevision": approved["revision"], "expectedBindingHash": m.ExpectedBindingHash, "expectedReportHash": reportHash}, key("publish"), 201))
	publication := approvedReleaseRealChild(t, published, "publication")
	publicationID, publicationHash := approvedReleaseRealString(t, publication, "publicationId"), approvedReleaseRealString(t, publication, "publicationHash")
	statePath := "publication-ugc-publications/" + publicationID + "/world-release"
	state := approvedReleaseRealObject(t, f.success(t, "AUTHOR", http.MethodGet, statePath, "", "ApprovedWorldReleaseStateV2", nil, "", 200))
	if state["state"] != "not_released" || state["release"] != nil {
		t.Fatal("catalog approval/publication implicitly granted World entry")
	}
	authority := approvedReleaseRealChild(t, state, "authority")
	if authority["publicationHash"] != publicationHash || approvedReleaseRealChild(t, authority, "binding")["bindingHash"] != m.ExpectedBindingHash || approvedReleaseRealChild(t, authority, "report")["reportHash"] != reportHash {
		t.Fatal("current World consent authority differs from the actual reviewed version")
	}
	consents := []any{}
	requirements, ok := authority["requiredCharacterConsents"].([]any)
	if !ok || len(requirements) == 0 {
		t.Fatal("this scenario needs at least one actual fixed role-asset revision; it cannot silently test an empty role-consent path")
	}
	for _, value := range requirements {
		role, ok := value.(map[string]any)
		if !ok || role["ownerPrincipalId"] != m.AuthorPrincipalID {
			t.Fatal("actual same-owner role revision required")
		}
		consents = append(consents, map[string]any{"characterAssetId": role["characterAssetId"], "revision": role["revision"], "contentHash": role["contentHash"], "declaration": "i_authorize_this_role_for_world_use", "privateConfigurationUse": "not_permitted", "privatePlanning": "not_permitted"})
	}
	entryRequest := map[string]any{"schemaVersion": "1", "authorPrincipalId": m.AuthorPrincipalID, "publicationId": publicationID, "expectedPublicationHash": publicationHash, "locale": authority["locale"], "clientCapabilities": json.RawMessage(m.ClientCapabilities), "validForSeconds": 300}
	before := f.counts(t, publicationID)
	if before != [2]int64{} {
		t.Fatal("fresh publication already has player grants/Worlds")
	}
	f.deniedEntry(t, entryRequest, key("before_consent"))
	if f.counts(t, publicationID) != before {
		t.Fatal("denied catalog-only entry left durable rows")
	}
	grantRequest := map[string]any{"schemaVersion": "2", "action": "grant", "publicationId": publicationID, "expectedPublicationHash": publicationHash, "expectedBindingHash": m.ExpectedBindingHash, "expectedReportHash": reportHash, "compilerPolicies": []string{"dreamecho.approved_experiment.public_projection.v2"}, "privateConfigurationUse": "not_permitted", "privatePlanning": "not_permitted", "characterConsents": consents, "locale": authority["locale"], "declaration": "i_authorize_player_world_entry", "validForSeconds": 300}
	granted := approvedReleaseRealObject(t, f.success(t, "AUTHOR", http.MethodPost, "approved-world-release-commands", "ChangeApprovedWorldReleaseRequestV2", "ApprovedWorldReleaseReceiptV2", grantRequest, key("release"), 201))
	release := approvedReleaseRealChild(t, granted, "release")
	releaseHash := approvedReleaseRealString(t, release, "releaseHash")
	actualConsents, ok := release["characterConsents"].([]any)
	if !ok || len(actualConsents) != len(consents) {
		t.Fatal("actual release lost exact role revision consents")
	}
	for i, value := range actualConsents {
		role := value.(map[string]any)
		wanted := consents[i].(map[string]any)
		for _, field := range []string{"characterAssetId", "revision", "contentHash", "declaration", "privateConfigurationUse", "privatePlanning"} {
			if role[field] != wanted[field] {
				t.Fatal("actual exact role consent differs", field)
			}
		}
		if role["ownerPrincipalId"] != m.AuthorPrincipalID {
			t.Fatal("role consent owner changed")
		}
	}
	active := approvedReleaseRealObject(t, f.success(t, "AUTHOR", http.MethodGet, statePath, "", "ApprovedWorldReleaseStateV2", nil, "", 200))
	if active["state"] != "active" || approvedReleaseRealChild(t, active, "release")["releaseHash"] != releaseHash {
		t.Fatal("new explicit release is not currently active")
	}
	firstRaw := f.success(t, "PLAYER", http.MethodPost, "approved-experiment/world-instances", "CreateApprovedExperimentWorldRequestV1", "ApprovedExperimentWorldLocatedV2", entryRequest, key("world"), 201)
	first := approvedReleaseRealObject(t, firstRaw)
	receipt := approvedReleaseRealChild(t, first, "receipt")
	instance := approvedReleaseRealChild(t, receipt, "instance")
	instanceID := approvedReleaseRealString(t, instance, "instanceId")
	entry := approvedReleaseRealChild(t, first, "entryView")
	entryGrant := approvedReleaseRealChild(t, approvedReleaseRealChild(t, approvedReleaseRealChild(t, entry, "binding"), "origin"), "grant")
	if entry["kind"] != "available" || entryGrant["viewerPrincipalId"] != m.PlayerPrincipalID || entryGrant["publicationId"] != publicationID || entryGrant["compilerPolicy"] != "dreamecho.approved_experiment.public_projection.v2" {
		t.Fatal("player did not enter its real independently authorized V2 World")
	}
	if f.counts(t, publicationID) != [2]int64{1, 1} {
		t.Fatal("actual entry did not atomically persist one grant and one World")
	}
	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	var exactEntry bool
	e = f.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_content.approved_experiment_access_grants g JOIN dreamecho_world.approved_experiment_entries e USING(tenant_id,principal_id,region,instance_id,branch_id,grant_id) JOIN dreamecho_memory.approved_experiment_ingress i USING(tenant_id,principal_id,region,instance_id,branch_id,grant_id) WHERE g.tenant_id=$1 AND g.principal_id=$2 AND g.region=$3 AND g.author_principal_id=$4 AND g.publication_id=$5 AND g.publication_hash=$6 AND g.release_hash=$7 AND g.instance_id=$8 AND e.ingress_source_id=i.source_id AND e.creation_operation_id=i.creation_operation_id AND g.creation_xid=e.creation_xid AND e.creation_xid=i.creation_xid AND e.idempotency_key=$9)`, m.TenantID, m.PlayerPrincipalID, m.Region, m.AuthorPrincipalID, publicationID, publicationHash, releaseHash, instanceID, key("world")).Scan(&exactEntry)
	cancel()
	if e != nil || !exactEntry {
		t.Fatal("actual entry is not bound to the exact release and same-transaction Memory ingress", e)
	}

	replay := approvedReleaseRealObject(t, f.success(t, "PLAYER", http.MethodPost, "approved-experiment/world-instances", "CreateApprovedExperimentWorldRequestV1", "ApprovedExperimentWorldLocatedV2", entryRequest, key("world"), 201))
	immutableReceipt := approvedReleaseRealJSON(t, receipt)
	if !bytes.Equal(immutableReceipt, approvedReleaseRealJSON(t, replay["receipt"])) || f.counts(t, publicationID) != [2]int64{1, 1} {
		t.Fatal("same original entry changed receipt or created another World")
	}
	revoked := approvedReleaseRealObject(t, f.success(t, "AUTHOR", http.MethodPost, "approved-world-release-commands", "ChangeApprovedWorldReleaseRequestV2", "ApprovedWorldReleaseReceiptV2", map[string]any{"schemaVersion": "2", "action": "revoke", "publicationId": publicationID, "expectedPublicationHash": publicationHash, "expectedReleaseHash": releaseHash, "reason": "owner_revocation"}, key("revoke"), 201))
	if approvedReleaseRealChild(t, revoked, "release")["previousReleaseHash"] != releaseHash {
		t.Fatal("revocation did not bind the exact current release")
	}
	current := approvedReleaseRealObject(t, f.success(t, "AUTHOR", http.MethodGet, statePath, "", "ApprovedWorldReleaseStateV2", nil, "", 200))
	if current["state"] != "revoked" {
		t.Fatal("revocation is not current")
	}
	f.deniedEntry(t, entryRequest, key("after_revoke"))
	if f.counts(t, publicationID) != [2]int64{1, 1} {
		t.Fatal("revoked new entry left grant/World rows")
	}
	retired := approvedReleaseRealObject(t, f.success(t, "PLAYER", http.MethodGet, "world-instances/"+instanceID+"/approved-experiment-entry-view", "", "ApprovedExperimentEntryViewV2", nil, "", 200))
	if retired["kind"] != "unavailable" {
		t.Fatal("revoked existing World still exposed source projection")
	}
	recovered := approvedReleaseRealObject(t, f.success(t, "PLAYER", http.MethodPost, "approved-experiment/world-instances", "CreateApprovedExperimentWorldRequestV1", "ApprovedExperimentWorldLocatedV2", entryRequest, key("world"), 201))
	if !bytes.Equal(immutableReceipt, approvedReleaseRealJSON(t, recovered["receipt"])) || approvedReleaseRealChild(t, recovered, "entryView")["kind"] != "unavailable" || f.counts(t, publicationID) != [2]int64{1, 1} {
		t.Fatal("original receipt resurrected current admission or duplicated the World")
	}
}
