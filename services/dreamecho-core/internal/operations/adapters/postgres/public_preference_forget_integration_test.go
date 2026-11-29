//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
)

func preferenceForgetFingerprint(t *testing.T, body []byte) string {
	t.Helper()
	envelope, err := json.Marshal(map[string]any{"kind": "dreamecho.profile.explicit_preference.forget.v1", "request": json.RawMessage(body)})
	if err != nil {
		t.Fatal(err)
	}
	fingerprint, err := wire.CanonicalHash(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return fingerprint
}

func seededPreferenceForgetHTTP(t *testing.T, namespace string, configure func(*core.PublicCoreConfig)) (*httpFixture, []byte, map[string]any) {
	t.Helper()
	h, _ := realPreferenceHTTP(t, namespace, configure)
	decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-settings", preferenceBody(t, "Explicit fixture", 0), "dreamecho_forget_seed_setting_01"), 201)
	current := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current", "", ""), 200)
	fact := current["views"].([]any)[0].(map[string]any)["facts"].([]any)[0].(map[string]any)
	body, _ := json.Marshal(map[string]any{"factId": fact["factId"], "expectedProfileRevision": 1, "reason": "user_requested"})
	return h, body, fact
}

func TestPreferenceForgetHTTPUnknownCommitRecoversOriginalWithoutRepeatingErasure(t *testing.T) {
	key := "dreamecho_forget_unknown_original_02"
	var fault *preferenceCommitFault
	h, body, fact := seededPreferenceForgetHTTP(t, "", func(c *core.PublicCoreConfig) {
		fault = &preferenceCommitFault{inner: c.UnitOfWork, key: key}
		c.UnitOfWork = fault
	})
	response := h.call("POST", "/api/dreamecho/v1/explicit-preference-erasures", string(body), key)
	var problem struct{ ErrorCode string }
	if response.Code != 503 || json.Unmarshal(response.Body.Bytes(), &problem) != nil || problem.ErrorCode != "DREAMECHO_OPERATION_UNKNOWN_OUTCOME" || !fault.fired.Load() {
		t.Fatalf("forget lost actual COMMIT uncertainty: %d %s", response.Code, response.Body.String())
	}
	current := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current", "", ""), 200)
	if current["availability"] != "cleared" || current["profileRevision"] != float64(2) {
		t.Fatal("actual committed erase was rerun or reset")
	}
	query, _ := json.Marshal(map[string]any{"operationType": "profile.preference.forget", "idempotencyKey": key, "requestFingerprint": preferenceForgetFingerprint(t, body)})
	first := h.call("POST", "/api/dreamecho/v1/explicit-preference-command-read-queries", string(query), "")
	second := h.call("POST", "/api/dreamecho/v1/explicit-preference-command-read-queries", string(query), "")
	original := decodeContentHTTP(t, first, 200)
	if original["kind"] != "located" || second.Code != 200 || first.Body.String() != second.Body.String() || loadHTTPValidator(t).Validate("#/$defs/ExplicitPreferenceCommandReadResult", first.Body.Bytes()) != nil || original["receipt"].(map[string]any)["erasedFactId"] != fact["factId"] {
		t.Fatal("forget recovery did not return the exact body-free original")
	}
	var commands, sources, suppressions, activeSources int
	err := h.pool.QueryRow(context.Background(), `SELECT
	(SELECT count(*) FROM dreamecho_memory.account_preference_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
	(SELECT count(*) FROM dreamecho_memory.account_sources WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
	(SELECT count(*) FROM dreamecho_memory.account_suppressions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
	(SELECT count(*) FROM dreamecho_memory.account_sources WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND lifecycle='ACTIVE')`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region).Scan(&commands, &sources, &suppressions, &activeSources)
	if err != nil || commands != 2 || sources != 1 || suppressions != 1 || activeSources != 0 {
		t.Fatalf("unknown erase duplicated state: %d/%d/%d/%d %v", commands, sources, suppressions, activeSources, err)
	}
}

func TestPreferenceForgetHTTPCASWithCorrectionHasOneCurrentOutcome(t *testing.T) {
	h, body, fact := seededPreferenceForgetHTTP(t, "", nil)
	correct, _ := json.Marshal(map[string]any{"factId": fact["factId"], "expectedProfileRevision": 1, "replacementValue": map[string]any{"kind": "text", "text": "Concurrent replacement"}, "reason": "outdated"})
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, 2)
	go func() {
		<-start
		results <- h.call("POST", "/api/dreamecho/v1/explicit-preference-erasures", string(body), "dreamecho_forget_cas_forget_02")
	}()
	go func() {
		<-start
		results <- h.call("POST", "/api/dreamecho/v1/profile-corrections", string(correct), "dreamecho_forget_cas_correct_02")
	}()
	close(start)
	statuses := map[int]int{}
	for i := 0; i < 2; i++ {
		response := <-results
		statuses[response.Code]++
		if response.Code != 201 {
			var problem struct{ ErrorCode string }
			if response.Code != 409 || json.Unmarshal(response.Body.Bytes(), &problem) != nil || problem.ErrorCode != "DREAMECHO_PROFILE_REVISION_CONFLICT" {
				t.Fatalf("concurrent withdrawal had an unclassified outcome: %d %s", response.Code, response.Body.String())
			}
		}
	}
	if statuses[201] != 1 || statuses[409] != 1 {
		t.Fatalf("forget and correct both committed: %v", statuses)
	}
	current := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current", "", ""), 200)
	if current["profileRevision"] != float64(2) || (current["availability"] != "cleared" && current["availability"] != "available") {
		t.Fatal("two-device race lost the one real current head")
	}
}

func TestPreferenceForgetHTTPInactiveTargetAndChangedKeyNeverAffectNewState(t *testing.T) {
	h, body, fact := seededPreferenceForgetHTTP(t, "", nil)
	key := "dreamecho_forget_target_original_02"
	decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-erasures", string(body), key), 201)
	inactive, _ := json.Marshal(map[string]any{"factId": fact["factId"], "expectedProfileRevision": 2, "reason": "user_requested"})
	for _, probe := range []struct {
		body      []byte
		key, code string
	}{
		{inactive, "dreamecho_forget_inactive_newkey_03", "DREAMECHO_PROFILE_FACT_NOT_ACTIVE"},
		{inactive, key, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT"},
		{body, "dreamecho_forget_stale_newkey_03", "DREAMECHO_PROFILE_REVISION_CONFLICT"},
	} {
		response := h.call("POST", "/api/dreamecho/v1/explicit-preference-erasures", string(probe.body), probe.key)
		var problem struct{ ErrorCode string }
		if response.Code != 409 || json.Unmarshal(response.Body.Bytes(), &problem) != nil || problem.ErrorCode != probe.code {
			t.Fatalf("wrong original/target conflict: %d %s", response.Code, response.Body.String())
		}
	}
	foreign, _ := realPreferenceHTTP(t, "foreign-forget", nil)
	query, _ := json.Marshal(map[string]any{"operationType": "profile.preference.forget", "idempotencyKey": key, "requestFingerprint": preferenceForgetFingerprint(t, body)})
	missing := decodeContentHTTP(t, foreign.call("POST", "/api/dreamecho/v1/explicit-preference-command-read-queries", string(query), ""), 200)
	if missing["kind"] != "not_located" || missing["resultIsNoncommitProof"] != false {
		t.Fatal("foreign owner learned original forget receipt")
	}
	current := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current", "", ""), 200)
	if current["availability"] != "cleared" || current["profileRevision"] != float64(2) {
		t.Fatal("rejected erase changed current account")
	}
}

func TestPreferenceForgetHTTPMissingAddressNeverInitializesFakeProfileOrOriginalProof(t *testing.T) {
	h, _ := realPreferenceHTTP(t, "", nil)
	body, _ := json.Marshal(map[string]any{"factId": h.id("fact", "never-active"), "expectedProfileRevision": 0, "reason": "user_requested"})
	key := "dreamecho_forget_never_active_01"
	response := h.call("POST", "/api/dreamecho/v1/explicit-preference-erasures", string(body), key)
	var problem struct {
		ErrorCode string
		Details   struct{ Reason string }
	}
	if response.Code != 409 || json.Unmarshal(response.Body.Bytes(), &problem) != nil || problem.ErrorCode != "DREAMECHO_PROFILE_FACT_NOT_ACTIVE" || problem.Details.Reason != "fact_not_active" {
		t.Fatalf("missing active address had an ambiguous result: %d %s", response.Code, response.Body.String())
	}
	current := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current", "", ""), 200)
	if current["availability"] != "not_initialized" || current["profileRevision"] != float64(0) || len(current["views"].([]any)) != 0 {
		t.Fatal("rejected withdrawal created a fake account profile")
	}
	query, _ := json.Marshal(map[string]any{"operationType": "profile.preference.forget", "idempotencyKey": key, "requestFingerprint": preferenceForgetFingerprint(t, body)})
	original := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-command-read-queries", string(query), ""), 200)
	if original["kind"] != "not_located" || original["resultIsNoncommitProof"] != false {
		t.Fatal("absence was presented as a committed forget or rollback proof")
	}
	var rows int
	err := h.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_memory.account_preference_heads WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)+(SELECT count(*) FROM dreamecho_memory.account_preference_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)+(SELECT count(*) FROM dreamecho_memory.account_sources WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)+(SELECT count(*) FROM dreamecho_memory.account_preference_facts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region).Scan(&rows)
	if err != nil || rows != 0 {
		t.Fatalf("rejected forget left persistent synthetic evidence: rows=%d %v", rows, err)
	}
}

func TestPreferenceForgetHTTPKeepsRealProfileAndAllowsNewSameNameSource(t *testing.T) {
	h, _ := realPreferenceHTTP(t, "", nil)
	decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-settings", preferenceBody(t, "New independent declaration", 0), "dreamecho_forget_http_first_set_01"), 201)
	initial := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current", "", ""), 200)
	view := initial["views"].([]any)[0].(map[string]any)
	fact := view["facts"].([]any)[0].(map[string]any)
	source := fact["sourceRefs"].([]any)[0].(map[string]any)
	body, _ := json.Marshal(map[string]any{"factId": fact["factId"], "expectedProfileRevision": 1, "reason": "user_requested"})
	key := "dreamecho_forget_http_original_02"
	response := h.call("POST", "/api/dreamecho/v1/explicit-preference-erasures", string(body), key)
	receipt := decodeContentHTTP(t, response, 201)
	if loadHTTPValidator(t).Validate("#/$defs/ExplicitPreferenceForgetReceipt", response.Body.Bytes()) != nil || receipt["profileRevision"] != float64(2) || receipt["erasedFactId"] != fact["factId"] || receipt["erasedSourceId"] != source["sourceId"] {
		t.Fatal("withdrawal did not return exact original body-free metadata")
	}
	clearedResponse := h.call("GET", "/api/dreamecho/v1/profiles/current", "", "")
	cleared := decodeContentHTTP(t, clearedResponse, 200)
	if loadHTTPValidator(t).Validate("#/$defs/ClearedCurrentProfiles", clearedResponse.Body.Bytes()) != nil || cleared["availability"] != "cleared" || cleared["profileRevision"] != float64(2) {
		t.Fatal("withdrawn profile was reset or fabricated as absent")
	}
	clearedView := cleared["views"].([]any)[0].(map[string]any)
	manifest := clearedView["sourceManifest"].(map[string]any)
	watermark := cleared["watermark"].(map[string]any)
	if clearedView["profileId"] != view["profileId"] || len(clearedView["facts"].([]any)) != 0 || len(manifest["sources"].([]any)) != 0 || watermark["sourceSequence"] != float64(1) || watermark["profileRevision"] != float64(2) {
		t.Fatal("cleared state lost real identity or invented a new source")
	}
	query, _ := json.Marshal(map[string]any{"factId": fact["factId"], "source": source})
	retired := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-source-read-queries", string(query), ""), 200)
	if retired["kind"] != "unavailable" {
		t.Fatal("withdrawn source returned private body")
	}
	decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-settings", preferenceBody(t, "New independent declaration", 2), "dreamecho_forget_http_new_same_03"), 201)
	latest := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current", "", ""), 200)
	newView := latest["views"].([]any)[0].(map[string]any)
	newFact := newView["facts"].([]any)[0].(map[string]any)
	newSource := newFact["sourceRefs"].([]any)[0].(map[string]any)
	if latest["profileRevision"] != float64(3) || newView["profileId"] != view["profileId"] || newFact["factId"] == fact["factId"] || newSource["sourceId"] == source["sourceId"] || newSource["contentHash"] != source["contentHash"] || latest["watermark"].(map[string]any)["sourceSequence"] != float64(2) {
		t.Fatal("fresh same-text declaration was retired or given false provenance")
	}
	replay := h.call("POST", "/api/dreamecho/v1/explicit-preference-erasures", string(body), key)
	if replay.Code != 201 || replay.Body.String() != response.Body.String() {
		t.Fatalf("old original forget changed or targeted new source: %d %s", replay.Code, replay.Body.String())
	}
	readQuery, _ := json.Marshal(map[string]any{"operationType": "profile.preference.forget", "idempotencyKey": key, "requestFingerprint": preferenceForgetFingerprint(t, body)})
	original := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-command-read-queries", string(readQuery), ""), 200)
	originalReceipt, _ := json.Marshal(original["receipt"])
	expectedReceipt, _ := json.Marshal(receipt)
	if original["kind"] != "located" || string(originalReceipt) != string(expectedReceipt) {
		t.Fatal("original forget receipt was replaced by latest account state")
	}
	var commands, sources, active, erased, facts, activeFacts, erasedFacts, turns, dispatches, ledger int
	err := h.pool.QueryRow(context.Background(), `SELECT
	(SELECT count(*) FROM dreamecho_memory.account_preference_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
	(SELECT count(*) FROM dreamecho_memory.account_sources WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
	(SELECT count(*) FROM dreamecho_memory.account_sources WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND lifecycle='ACTIVE' AND private_body IS NOT NULL),
	(SELECT count(*) FROM dreamecho_memory.account_sources WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND lifecycle='ERASED' AND private_body IS NULL),
	(SELECT count(*) FROM dreamecho_memory.account_preference_facts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
	(SELECT count(*) FROM dreamecho_memory.account_preference_facts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND body_state='ACTIVE' AND text_value IS NOT NULL),
	(SELECT count(*) FROM dreamecho_memory.account_preference_facts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND body_state='ERASED' AND text_value IS NULL),
	(SELECT count(*) FROM dreamecho_interaction.turns WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
	(SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
	(SELECT count(*) FROM dreamecho_commerce.ledger_entries WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region).Scan(&commands, &sources, &active, &erased, &facts, &activeFacts, &erasedFacts, &turns, &dispatches, &ledger)
	if err != nil || commands != 3 || sources != 2 || active != 1 || erased != 1 || facts != 2 || activeFacts != 1 || erasedFacts != 1 || turns != 0 || dispatches != 0 || ledger != 0 {
		t.Fatalf("withdrawal fabricated evidence or game activity: %d/%d/%d/%d/%d/%d/%d/%d/%d/%d %v", commands, sources, active, erased, facts, activeFacts, erasedFacts, turns, dispatches, ledger, err)
	}
}
