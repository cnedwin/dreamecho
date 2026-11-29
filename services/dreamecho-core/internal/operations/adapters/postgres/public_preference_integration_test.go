//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	memoryDB "dreamecho.local/core/internal/memory/adapters/postgres"
	codec "dreamecho.local/core/internal/memory/adapters/preference"
	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
)

func realPreferenceHTTP(t *testing.T, namespace string, configure func(*core.PublicCoreConfig)) (*httpFixture, *memory.PreferenceService) {
	t.Helper()
	validator := loadHTTPValidator(t)
	service := memory.NewPreferenceService(memoryDB.NewRepository(validator), codec.NewDecoder(validator))
	h := realHTTPConfigured(t, newScopedFixture(t, false, namespace), func(config *core.PublicCoreConfig) {
		config.Preferences = service
		if configure != nil {
			configure(config)
		}
	})
	return h, service
}

type preferenceCommitFault struct {
	inner    ports.UnitOfWork
	key      string
	readOnly bool
	fired    atomic.Bool
}

func (u *preferenceCommitFault) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	inserted := false
	knowledge, err := u.inner.Within(ctx, scope, func(txctx context.Context) error {
		tx, _ := platform.Session(txctx)
		count := func() (int, error) {
			var n int
			err := tx.QueryRow(txctx, `SELECT count(*) FROM dreamecho_memory.account_preference_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND idempotency_key=$4`, scope.TenantID, scope.PrincipalID, scope.Region, u.key).Scan(&n)
			return n, err
		}
		before, err := count()
		if err != nil {
			return err
		}
		if err := fn(txctx); err != nil {
			return err
		}
		after, err := count()
		if err != nil {
			return err
		}
		inserted = after > before
		return nil
	})
	// The real transaction has already COMMITted. Only acknowledgement knowledge
	// is removed; no SQL rows, result bodies or business callbacks are mocked.
	if err == nil && knowledge == domain.Committed && (inserted || u.readOnly) && u.fired.CompareAndSwap(false, true) {
		return domain.Reconciling, core.ErrReconciliationRequired
	}
	return knowledge, err
}

func preferenceBody(t *testing.T, text string, revision uint64) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"facet": "address", "value": map[string]any{"kind": "text", "text": text}, "expectedProfileRevision": revision})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestPreferenceHTTPUnknownCommitRecoversOriginalWithoutRepeatingAccountMutation(t *testing.T) {
	key := "dreamecho_preference_unknown_set_01"
	var fault *preferenceCommitFault
	h, service := realPreferenceHTTP(t, "", func(c *core.PublicCoreConfig) {
		fault = &preferenceCommitFault{inner: c.UnitOfWork, key: key}
		c.UnitOfWork = fault
	})
	body := preferenceBody(t, "UnknownOriginal", 0)
	unknown := h.call("POST", "/api/dreamecho/v1/explicit-preference-settings", body, key)
	var problem struct{ ErrorCode string }
	if unknown.Code != 503 || json.Unmarshal(unknown.Body.Bytes(), &problem) != nil || problem.ErrorCode != "DREAMECHO_OPERATION_UNKNOWN_OUTCOME" || !fault.fired.Load() {
		t.Fatalf("real committed write lost its unknown knowledge: %d %s", unknown.Code, unknown.Body.String())
	}
	decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current", "", ""), 200)
	decoded, err := service.DecodeAddress([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	query, _ := json.Marshal(map[string]any{"operationType": "profile.preference.set", "idempotencyKey": key, "requestFingerprint": decoded.RequestFingerprint})
	first := h.call("POST", "/api/dreamecho/v1/explicit-preference-command-read-queries", string(query), "")
	second := h.call("POST", "/api/dreamecho/v1/explicit-preference-command-read-queries", string(query), "")
	located := decodeContentHTTP(t, first, 200)
	if located["kind"] != "located" || second.Code != 200 || first.Body.String() != second.Body.String() || loadHTTPValidator(t).Validate("#/$defs/ExplicitPreferenceCommandReadResult", first.Body.Bytes()) != nil {
		t.Fatal("readonly recovery failed to locate the exact body-free original")
	}
	var commands, sources, facts, revision int
	err = h.pool.QueryRow(context.Background(), `SELECT
	 (SELECT count(*) FROM dreamecho_memory.account_preference_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
	 (SELECT count(*) FROM dreamecho_memory.account_sources WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
	 (SELECT count(*) FROM dreamecho_memory.account_preference_facts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
	 (SELECT profile_revision FROM dreamecho_memory.account_preference_heads WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region).Scan(&commands, &sources, &facts, &revision)
	if err != nil || commands != 1 || sources != 1 || facts != 1 || revision != 1 {
		t.Fatalf("recovery repeated committed SQL: %d/%d/%d/%d %v", commands, sources, facts, revision, err)
	}
}

func TestPreferenceHTTPReadUnknownOutcomeNeverReturnsAssembledPrivateBody(t *testing.T) {
	var fault *preferenceCommitFault
	h, _ := realPreferenceHTTP(t, "", func(c *core.PublicCoreConfig) {
		fault = &preferenceCommitFault{inner: c.UnitOfWork, key: "dreamecho_unmatched_read_key_01"}
		c.UnitOfWork = fault
	})
	decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-settings", preferenceBody(t, "PrivateRead", 0), "dreamecho_preference_read_seed_01"), 201)
	fault.readOnly = true
	response := h.call("GET", "/api/dreamecho/v1/profiles/current", "", "")
	var problem struct{ ErrorCode string }
	if response.Code != 503 || json.Unmarshal(response.Body.Bytes(), &problem) != nil || problem.ErrorCode != "DREAMECHO_OPERATION_UNKNOWN_OUTCOME" || loadHTTPValidator(t).Validate("#/$defs/ProblemDetails", response.Body.Bytes()) != nil {
		t.Fatalf("uncertain read exposed its assembled profile: %d %s", response.Code, response.Body.String())
	}
	decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current", "", ""), 200)
}

func TestPreferenceHTTPTwoDevicesCASAndChangedKeyRemainDistinctConflicts(t *testing.T) {
	h, _ := realPreferenceHTTP(t, "", nil)
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, 2)
	for i, text := range []string{"DeviceA", "DeviceB"} {
		body := preferenceBody(t, text, 0)
		key := []string{"dreamecho_preference_device_a_01", "dreamecho_preference_device_b_01"}[i]
		go func() {
			<-start
			results <- h.call("POST", "/api/dreamecho/v1/explicit-preference-settings", body, key)
		}()
	}
	close(start)
	statuses := map[int]int{}
	var winner map[string]any
	for i := 0; i < 2; i++ {
		response := <-results
		statuses[response.Code]++
		if response.Code == 201 {
			winner = decodeContentHTTP(t, response, 201)
		} else {
			var problem struct{ ErrorCode string }
			if response.Code != 409 || json.Unmarshal(response.Body.Bytes(), &problem) != nil || problem.ErrorCode != "DREAMECHO_PROFILE_REVISION_CONFLICT" {
				t.Fatalf("CAS loser was not a known revision conflict: %d %s", response.Code, response.Body.String())
			}
		}
	}
	if statuses[201] != 1 || statuses[409] != 1 {
		t.Fatalf("two devices both wrote or deadlocked: %v", statuses)
	}
	changed := h.call("POST", "/api/dreamecho/v1/explicit-preference-settings", preferenceBody(t, "ChangedBody", 0), winner["idempotencyKey"].(string))
	var problem struct{ ErrorCode string }
	if changed.Code != 409 || json.Unmarshal(changed.Body.Bytes(), &problem) != nil || problem.ErrorCode != "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT" {
		t.Fatalf("changed key confused with latest CAS: %d %s", changed.Code, changed.Body.String())
	}
	latest := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current", "", ""), 200)
	if latest["profileRevision"] != float64(1) {
		t.Fatal("losing devices changed the committed account clock")
	}
}

func TestPreferenceHTTPForeignOwnerAndWrongSourceReferenceNeverDiscloseOrRetireCurrent(t *testing.T) {
	h, service := realPreferenceHTTP(t, "", nil)
	body := preferenceBody(t, "OwnerPrivate", 0)
	key := "dreamecho_preference_owner_seed_01"
	decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-settings", body, key), 201)
	current := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current", "", ""), 200)
	fact := current["views"].([]any)[0].(map[string]any)["facts"].([]any)[0].(map[string]any)
	source := fact["sourceRefs"].([]any)[0].(map[string]any)
	query, _ := json.Marshal(map[string]any{"factId": fact["factId"], "source": source})
	other, _ := realPreferenceHTTP(t, "foreign-preference", nil)
	foreign := decodeContentHTTP(t, other.call("POST", "/api/dreamecho/v1/explicit-preference-source-read-queries", string(query), ""), 200)
	if foreign["kind"] != "unavailable" {
		t.Fatal("foreign account read private source")
	}
	decoded, _ := service.DecodeAddress([]byte(body))
	recovery, _ := json.Marshal(map[string]any{"operationType": "profile.preference.set", "idempotencyKey": key, "requestFingerprint": decoded.RequestFingerprint})
	notLocated := decodeContentHTTP(t, other.call("POST", "/api/dreamecho/v1/explicit-preference-command-read-queries", string(recovery), ""), 200)
	if notLocated["kind"] != "not_located" || notLocated["resultIsNoncommitProof"] != false {
		t.Fatal("foreign original receipt disclosed commitment")
	}
	gov := source["governanceRevision"].(map[string]any)
	gov["sourceEpoch"] = gov["sourceEpoch"].(float64) + 1
	wrong, _ := json.Marshal(map[string]any{"factId": fact["factId"], "source": source})
	denied := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-source-read-queries", string(wrong), ""), 200)
	if denied["kind"] != "unavailable" {
		t.Fatal("forged source governance read private body")
	}
	available := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-source-read-queries", string(query), ""), 200)
	if available["kind"] != "available" {
		t.Fatal("wrong-ref read retired the real current source")
	}
}

func TestPreferenceHTTPAccountEditingLeavesWorldWalletAndModelDispatchUntouched(t *testing.T) {
	h, _ := realPreferenceHTTP(t, "", nil)
	h.tx(func(ctx context.Context) error {
		_, err := h.config.Commerce.SeedDevelopmentCredits(ctx, commerce.Scope(h.scope), "CREDIT", "preference-isolation-seed", 100)
		return err
	})
	snapshot := func() [5]int64 {
		var values [5]int64
		err := h.pool.QueryRow(context.Background(), `SELECT
		 (SELECT count(*) FROM dreamecho_interaction.turns WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT count(*) FROM dreamecho_world.events WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT count(*) FROM dreamecho_commerce.ledger_entries WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT revision FROM dreamecho_world.branches WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND branch_id=$4)`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region, h.scope.BranchID).Scan(&values[0], &values[1], &values[2], &values[3], &values[4])
		if err != nil {
			t.Fatal(err)
		}
		return values
	}
	before := snapshot()
	wallet := h.call("GET", "/api/dreamecho/v1/wallets/current", "", "")
	decodeContentHTTP(t, wallet, 200)
	decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-settings", preferenceBody(t, "AccountOnly", 0), "dreamecho_preference_isolation_01"), 201)
	current := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current", "", ""), 200)
	fact := current["views"].([]any)[0].(map[string]any)["facts"].([]any)[0].(map[string]any)
	correct, _ := json.Marshal(map[string]any{"factId": fact["factId"], "expectedProfileRevision": 1, "replacementValue": map[string]any{"kind": "text", "text": "AccountCorrected"}, "reason": "outdated"})
	decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/profile-corrections", string(correct), "dreamecho_preference_isolation_02"), 201)
	afterWallet := h.call("GET", "/api/dreamecho/v1/wallets/current", "", "")
	if snapshot() != before || afterWallet.Code != 200 || afterWallet.Body.String() != wallet.Body.String() {
		t.Fatal("account editing mutated story, wallet or model dispatch")
	}
}

func TestPreferenceHTTPInvalidUnicodeIsKnownRejectionWithoutInitializingAccount(t *testing.T) {
	h, _ := realPreferenceHTTP(t, "", nil)
	for _, body := range []string{
		`{"facet":"address","value":{"kind":"text","text":"\ud800"},"expectedProfileRevision":0}`,
		`{"facet":"address","value":{"kind":"text","text":"\u0000"},"expectedProfileRevision":0}`,
		`{"facet":"address","value":{"kind":"text","text":"\u2000\u3000"},"expectedProfileRevision":0}`,
		"{\"facet\":\"address\",\"value\":{\"kind\":\"text\",\"text\":\"" + string([]byte{0xff}) + "\"},\"expectedProfileRevision\":0}",
	} {
		response := h.call("POST", "/api/dreamecho/v1/explicit-preference-settings", body, "dreamecho_preference_unicode_01")
		if response.Code != 400 {
			t.Fatalf("invalid Unicode was normalized or purchased: %d %s", response.Code, response.Body.String())
		}
	}
	current := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current", "", ""), 200)
	if current["availability"] != "not_initialized" || current["profileRevision"] != float64(0) {
		t.Fatal("invalid text initialized an account profile")
	}
}

func TestPreferenceHTTPValidAuthorCannotReadOrEditPlayerProfileAndRetainsAuthorSession(t *testing.T) {
	h, service := realPreferenceHTTP(t, "", nil)
	body := preferenceBody(t, "PlayerOnly", 0)
	key := "dreamecho_preference_player_seed_01"
	decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-settings", body, key), 201)
	current := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current", "", ""), 200)
	fact := current["views"].([]any)[0].(map[string]any)["facts"].([]any)[0].(map[string]any)
	source, _ := json.Marshal(map[string]any{"factId": fact["factId"], "source": fact["sourceRefs"].([]any)[0]})
	decoded, _ := service.DecodeAddress([]byte(body))
	query, _ := json.Marshal(map[string]any{"operationType": "profile.preference.set", "idempotencyKey": key, "requestFingerprint": decoded.RequestFingerprint})
	correction, _ := json.Marshal(map[string]any{"factId": fact["factId"], "expectedProfileRevision": 1, "replacementValue": map[string]any{"kind": "text", "text": "AuthorDenied"}, "reason": "inaccurate"})
	forget, _ := json.Marshal(map[string]any{"factId": fact["factId"], "expectedProfileRevision": 1, "reason": "user_requested"})
	author, _, draft := realContentHTTPConfigured(t, "preference-author", func(c *core.PublicCoreConfig) { c.Preferences = service })
	for _, response := range []*httptest.ResponseRecorder{
		author.call("GET", "/api/dreamecho/v1/profiles/current", "", ""),
		author.call("POST", "/api/dreamecho/v1/explicit-preference-settings", body, "dreamecho_preference_author_set_01"),
		author.call("POST", "/api/dreamecho/v1/profile-corrections", string(correction), "dreamecho_preference_author_correct_01"),
		author.call("POST", "/api/dreamecho/v1/explicit-preference-erasures", string(forget), "dreamecho_preference_author_forget_01"),
		author.call("POST", "/api/dreamecho/v1/explicit-preference-command-read-queries", string(query), ""),
		author.call("POST", "/api/dreamecho/v1/explicit-preference-source-read-queries", string(source), ""),
	} {
		if response.Code != 403 {
			t.Fatalf("valid AUTHOR crossed PLAYER boundary: %d %s", response.Code, response.Body.String())
		}
	}
	decodeContentHTTP(t, author.call("POST", "/api/dreamecho/v1/content-packages", string(draft), "dreamecho_preference_author_survives_01"), 201)
}

func TestPreferenceHTTPExplicitAccountNameCorrectsWithOriginalMetadataOnlyReceipt(t *testing.T) {
	h, service := realPreferenceHTTP(t, "", nil)
	initial := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current", "", ""), 200)
	if initial["availability"] != "not_initialized" || initial["profileRevision"] != float64(0) || len(initial["views"].([]any)) != 0 {
		t.Fatal("fresh account invented a profile")
	}
	body := []byte(`{"facet":"address","value":{"kind":"text","text":"小雨🌙"},"expectedProfileRevision":0}`)
	key := "dreamecho_preference_original_set_01"
	setResponse := h.call("POST", "/api/dreamecho/v1/explicit-preference-settings", string(body), key)
	set := decodeContentHTTP(t, setResponse, 201)
	if loadHTTPValidator(t).Validate("#/$defs/ExplicitPreferenceSettingReceipt", setResponse.Body.Bytes()) != nil || set["profileRevision"] != float64(1) {
		t.Fatal("set did not return a body-free original receipt")
	}
	current := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current", "", ""), 200)
	view := current["views"].([]any)[0].(map[string]any)
	fact := view["facts"].([]any)[0].(map[string]any)
	if view["principalId"] != h.scope.PrincipalID || fact["value"].(map[string]any)["text"] != "小雨🌙" || fact["evidenceStatus"] != "explicit" || fact["subjectKind"] != "real_user" {
		t.Fatal("explicit account statement was replaced or assigned another view")
	}
	sourceQuery, _ := json.Marshal(map[string]any{"factId": fact["factId"], "source": fact["sourceRefs"].([]any)[0]})
	source := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-source-read-queries", string(sourceQuery), ""), 200)
	if source["kind"] != "available" || source["value"].(map[string]any)["text"] != "小雨🌙" {
		t.Fatal("own original source was unavailable")
	}
	correctionBody, _ := json.Marshal(map[string]any{"factId": fact["factId"], "expectedProfileRevision": 1, "replacementValue": map[string]any{"kind": "text", "text": "River"}, "reason": "inaccurate"})
	correctionResponse := h.call("POST", "/api/dreamecho/v1/profile-corrections", string(correctionBody), "dreamecho_preference_correction_02")
	corrected := decodeContentHTTP(t, correctionResponse, 201)
	if loadHTTPValidator(t).Validate("#/$defs/ProfileCorrectionReceipt", correctionResponse.Body.Bytes()) != nil || corrected["profileRevision"] != float64(2) || len(corrected["suppressionIds"].([]any)) != 1 || corrected["factId"] == fact["factId"] {
		t.Fatal("correction did not append a new explicit source and suppression")
	}
	retired := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-source-read-queries", string(sourceQuery), ""), 200)
	if retired["kind"] != "unavailable" {
		t.Fatal("corrected old source leaked its private value")
	}
	decoded, err := service.DecodeAddress(body)
	if err != nil {
		t.Fatal(err)
	}
	query, _ := json.Marshal(map[string]any{"operationType": "profile.preference.set", "idempotencyKey": key, "requestFingerprint": decoded.RequestFingerprint})
	recovered := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-command-read-queries", string(query), ""), 200)
	original, _ := json.Marshal(set)
	receipt, _ := json.Marshal(recovered["receipt"])
	if recovered["kind"] != "located" || string(original) != string(receipt) {
		t.Fatal("original set receipt was substituted with a newer profile")
	}
	latest := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current", "", ""), 200)
	newFact := latest["views"].([]any)[0].(map[string]any)["facts"].([]any)[0].(map[string]any)
	if latest["profileRevision"] != float64(2) || newFact["value"].(map[string]any)["text"] != "River" {
		t.Fatal("current profile did not reflect the user's correction")
	}
}

func TestPreferenceHTTPStoryAndOtherProfileScopesNeverReturnAccountAddress(t *testing.T) {
	h, _ := realPreferenceHTTP(t, "", nil)
	decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-settings", `{"facet":"address","value":{"kind":"text","text":"AccountOnly"},"expectedProfileRevision":0}`, "dreamecho_preference_scope_set_01"), 201)
	for _, query := range []string{
		"view=player_persona", "view=character_perspective",
		"instanceId=" + h.scope.InstanceID, "branchId=" + h.scope.BranchID,
		"observerCharacterId=" + h.id("character", "account-only"),
		"view=user_preference&branchId=" + h.scope.BranchID,
	} {
		t.Run(query, func(t *testing.T) {
			response := h.call("GET", "/api/dreamecho/v1/profiles/current?"+query, "", "")
			var problem struct {
				ErrorCode string
				Details   struct{ Reason string }
			}
			if response.Code != 503 || json.Unmarshal(response.Body.Bytes(), &problem) != nil || problem.ErrorCode != "DREAMECHO_PROFILE_STATE_UNAVAILABLE" || problem.Details.Reason != "unsupported_view_or_scope" {
				t.Fatalf("unsupported scope returned an account view: %d %s", response.Code, response.Body.String())
			}
		})
	}
	decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/profiles/current?view=user_preference", "", ""), 200)
}

func TestPreferenceHTTPSuppliedEmptyScopesAreInvalidBeforeAccountProjection(t *testing.T) {
	h, _ := realPreferenceHTTP(t, "", nil)
	decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/explicit-preference-settings", preferenceBody(t, "PrivateAccountOnly", 0), "dreamecho_preference_empty_scope_01"), 201)
	for _, query := range []string{"view=", "branchId=", "instanceId=", "observerCharacterId=", "view=user_preference&branchId="} {
		t.Run(query, func(t *testing.T) {
			response := h.call("GET", "/api/dreamecho/v1/profiles/current?"+query, "", "")
			var problem struct{ ErrorCode string }
			if response.Code != 400 || json.Unmarshal(response.Body.Bytes(), &problem) != nil || problem.ErrorCode != "DREAMECHO_REQUEST_INVALID" {
				t.Fatalf("supplied empty scope returned account projection: %d %s", response.Code, response.Body.String())
			}
		})
	}
}
