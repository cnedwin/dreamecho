package facade

import (
	"bytes"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Constructed protocol input only. It is not funding or a database authority.
const authorRuntimeConstructed = `{"schemaVersion":"1","task":{"purpose":{"kind":"account_generation","editor":{"kind":"character_asset","characterAssetId":"de_characterasset_00000000000000000000000000","revision":1,"contentHash":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","editorDraftKey":"saved-author-editor-0123456789","editGeneration":0},"locale":"en-US"},"selection":{"capability":"ugc_text","modeKey":null,"offerKey":"author_text"},"quantity":1,"inputHash":"sha256:a563c60ac4b2d3f6a56eeb27970518792f0420a59131f4f910d4edbc84bb231c","inputCanonicalBytes":99,"parameters":{"kind":"text","maxOutputTokens":128}},"context":{"schemaVersion":"1","capability":"ugc_text","recipeKey":"dreamecho_author_http_text_v1","recipeVersion":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","configurationHash":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","input":{"kind":"author_instruction","instruction":"Write one public é candidate.","referenceSources":[]},"directReferences":[],"editorBaseline":{"source":{"kind":"character_revision","characterAssetId":"de_characterasset_00000000000000000000000000","revision":1,"contentHash":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},"projectionKind":"character_public_v1","fields":{"displayName":"Saved character","publicDescription":"Saved public description.","tags":["saved"]}},"locale":"en-US","parameters":{"kind":"text","maxOutputTokens":128}},"authorization":{"schemaVersion":"1","kind":"dreamecho.author_runtime.text_consumption.v1","audience":"dreamecho-author-runtime","permission":"authoring.text.generate","anchor":{"kind":"author_performance_operation","ownerScopeHash":"sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff","operationId":"de_perfop_00000000000000000000000000","admissionContentHash":"sha256:1111111111111111111111111111111111111111111111111111111111111111","admissionRequestFingerprint":"sha256:2222222222222222222222222222222222222222222222222222222222222222","inputSource":{"ownerScopeHash":"sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff","sourceId":"de_gensource_00000000000000000000000000","sourceRevision":1,"contentHash":"sha256:a563c60ac4b2d3f6a56eeb27970518792f0420a59131f4f910d4edbc84bb231c"}},"taskId":"de_job_00000000000000000000000000","taskHash":"sha256:421a0433334f7d9446d0de6eb5aa561b065994c57b45414a81071245e72d6106","contextHash":"sha256:45400baa9397a393091602103217d8b5dd08403de4224a1ea8579c489bfc8544","contextCanonicalBytes":843,"configurationHash":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","dependencyManifestHash":"sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd","targetField":"publicDescription","routingAttemptId":"de_routeattempt_00000000000000000000000000","dispatchAuthorizationId":"de_dispatch_00000000000000000000000000","providerCallId":"de_providercall_00000000000000000000000000","providerIdempotencyKey":"author-provider-once-00000000000000000000000000000000","providerIdentity":"http-text:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee","workerId":"de_worker_00000000000000000000000000","assignmentId":"de_assignment_00000000000000000000000000","writerId":"de_writer_00000000000000000000000000","controlVersion":1,"executionFence":1,"authorityGeneration":0,"budgetVersion":"sha256:3333333333333333333333333333333333333333333333333333333333333333","attemptNumber":1,"budgetKind":"normal","issuedAt":"2026-10-31T00:01:00Z","expiresAt":"2026-10-31T00:01:30Z","requestHash":"sha256:4a224c4e59ff86cc46f88cf8ab7b86cc1700551b14d263414ba2532770102bb9","proof":"ivwt2Nd8bdgPCTB8C1vR_6zOTTbSv2WyS1JdO7zA8Jk","adapterKey":"dreamecho_author_runtime_text_v1","adapterVersion":"sha256:7d5886e5226cb4a19689c8b508fa371cb879104ae809178f7e137be99e1a10e0"}}`

func authorRuntimeTestValidator(t *testing.T) *wire.Validator {
	t.Helper()
	path := filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json")
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	return v
}

func TestAuthorRuntimeSealBindsExactTaskContextAndIndependentProtocol(t *testing.T) {
	v := authorRuntimeTestValidator(t)
	var input AuthorRuntimeRequest
	if e := json.Unmarshal([]byte(authorRuntimeConstructed), &input); e != nil {
		t.Fatal(e)
	}
	got, e := authorRuntimeSeal(v, bytes.Repeat([]byte{0x31}, 32), input.Task, input.Context, input.Authorization)
	if e != nil {
		t.Fatal(e)
	}
	if e = v.Validate("#/$defs/AuthorRuntimeTextExecutionRequestV1", got.CanonicalJSON); e != nil {
		t.Fatal(e)
	}
	if got.Authorization.RequestHash == "" || got.Authorization.Proof == "" {
		t.Fatal("missing cryptographic binding")
	}
	// Any caller buffer mutation must be detached from the captured request.
	input.Task[0] = '!'
	if !json.Valid(got.Task) {
		t.Fatal("task alias")
	}
	var again AuthorRuntimeRequest
	if json.Unmarshal(got.CanonicalJSON, &again) != nil {
		t.Fatal("canonical request")
	}
	key := bytes.Repeat([]byte{0x31}, 32)
	if !authorRuntimeProofValid(key, again) {
		t.Fatal("actual HMAC mismatch")
	}
	again.Authorization.ProviderCallID = "de_providercall_00000000000000000000000009"
	if authorRuntimeProofValid(key, again) {
		t.Fatal("tampered authorization accepted")
	}
}

func TestAuthorRuntimeProtocolRejectsChangedBindingCandidateAndUnavailableValidator(t *testing.T) {
	v := authorRuntimeTestValidator(t)
	var input AuthorRuntimeRequest
	if e := json.Unmarshal([]byte(authorRuntimeConstructed), &input); e != nil {
		t.Fatal(e)
	}
	sealed, e := authorRuntimeSeal(v, bytes.Repeat([]byte{0x31}, 32), input.Task, input.Context, input.Authorization)
	if e != nil {
		t.Fatal(e)
	}
	var binding map[string]json.RawMessage
	auth, _ := json.Marshal(sealed.Authorization)
	json.Unmarshal(auth, &binding)
	selected := map[string]json.RawMessage{}
	for _, key := range authorRuntimeBindingKeys {
		selected[key] = binding[key]
	}
	candidate := json.RawMessage(`{"kind":"text","text":"Synthetic AUTHOR candidate."}`)
	canonicalCandidate, _ := canonical(candidate)
	hash, _ := canonicalHash(canonicalCandidate)
	result := map[string]any{"schemaVersion": "1", "status": "proposed", "binding": selected, "candidate": candidate, "candidateHash": hash, "candidateCanonicalBytes": len(canonicalCandidate), "transport": map[string]any{"state": "response_received", "outputState": "complete", "providerRequestHash": hash, "providerResponseHash": hash, "httpStatus": 200, "billingItemId": nil, "usage": map[string]any{"kind": "absent"}}}
	raw, _ := json.Marshal(result)
	if e := v.Validate("#/$defs/AuthorRuntimeTextExecutionResultV1", raw); e != nil {
		t.Fatal("constructed result schema", e)
	}
	if _, e := DecodeAuthorRuntimeCandidate(v, raw, sealed); e != nil {
		t.Fatal("valid constructed candidate", e)
	}
	t.Run("different_call", func(t *testing.T) {
		selected["providerCallId"] = json.RawMessage(`"de_providercall_00000000000000000000000009"`)
		raw, _ := json.Marshal(result)
		if _, e := DecodeAuthorRuntimeCandidate(v, raw, sealed); e == nil {
			t.Fatal("different call accepted")
		}
		selected["providerCallId"] = binding["providerCallId"]
	})
	t.Run("wrong_hash", func(t *testing.T) {
		result["candidateHash"] = "sha256:" + string(bytes.Repeat([]byte{'0'}, 64))
		raw, _ := json.Marshal(result)
		if _, e := DecodeAuthorRuntimeCandidate(v, raw, sealed); e == nil {
			t.Fatal("unbound candidate accepted")
		}
		result["candidateHash"] = hash
	})
	t.Run("unknown_has_no_candidate", func(t *testing.T) {
		result["status"] = "unknown"
		raw, _ := json.Marshal(result)
		if _, e := DecodeAuthorRuntimeCandidate(v, raw, sealed); e == nil {
			t.Fatal("unknown leaked candidate")
		}
		result["status"] = "proposed"
	})
	t.Run("typed_nil", func(t *testing.T) {
		var absent *wire.Validator
		if _, e := authorRuntimeSeal(absent, bytes.Repeat([]byte{1}, 32), input.Task, input.Context, input.Authorization); e == nil {
			t.Fatal("typed nil accepted")
		}
	})
	t.Run("budget_before_validator", func(t *testing.T) {
		if _, e := DecodeAuthorRuntimeCandidate(v, bytes.Repeat([]byte{' '}, authorRuntimeMaxResultBytes+1), sealed); e == nil {
			t.Fatal("over budget accepted")
		}
	})
}
