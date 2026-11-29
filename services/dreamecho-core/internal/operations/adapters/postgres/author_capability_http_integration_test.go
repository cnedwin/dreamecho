//go:build integration

package postgres_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	bridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
)

func TestAuthorCapabilityInitialRealHTTPRuntimeCompletion(t *testing.T) {
	var calls atomic.Int64
	vendor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var request struct {
			Model     string
			MaxTokens uint64 `json:"max_completion_tokens"`
			Messages  []struct{ Role, Content string }
		}
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer synthetic-author-secret" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1048576)).Decode(&request) != nil || request.Model != "dreamecho_local_author_echo_v1" || request.MaxTokens != 1024 || len(request.Messages) != 2 {
			t.Error("vendor request binding")
			w.WriteHeader(400)
			return
		}
		var input map[string]json.RawMessage
		if json.Unmarshal([]byte(request.Messages[1].Content), &input) != nil || input["authorContext"] == nil || input["authorization"] != nil || input["runId"] != nil {
			t.Error("invalid AUTHOR input boundary")
			w.WriteHeader(400)
			return
		}
		payload, _ := json.Marshal(map[string]any{"kind": "text", "text": "Synthetic AUTHOR HTTP candidate."})
		response := map[string]any{"id": "owned-author-http-response", "object": "chat.completion", "created": 1, "model": "dreamecho_local_author_echo_v1", "service_tier": "default", "system_fingerprint": "owned-fingerprint", "choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": string(payload), "refusal": nil, "annotations": []any{}}, "finish_reason": "stop", "logprobs": nil}}, "usage": map[string]any{"prompt_tokens": 12, "completion_tokens": 4, "total_tokens": 16, "prompt_tokens_details": map[string]any{"cached_tokens": 0, "audio_tokens": 0}, "completion_tokens_details": map[string]any{"reasoning_tokens": 0, "audio_tokens": 0}}}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	}))
	t.Cleanup(vendor.Close)
	var endpoint string
	bind := func(f *authorExecutionFixture, _ string, identity string, reg map[string]any) {
		if endpoint == "" {
			endpoint = authorRuntimePython(t, &actualAuthorExecution{f: f}, vendor.URL, identity)
		}
		hash, err := bridge.AuthorRuntimeEndpointBindingHash(endpoint, true)
		if err != nil {
			t.Fatal(err)
		}
		reg["endpointBindingHash"] = hash
	}
	factory := func(_ *productionAuthorRegistryFixture) (core.AuthorRuntimeSender, func() int) {
		client, err := bridge.NewAuthorClient(bridge.ClientConfig{Endpoint: endpoint, ServiceBearer: strings.Repeat("b", 32), DevelopmentLoopback: true, Timeout: 2 * time.Second}, loadHTTPValidator(t))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)
		return client, func() int { return int(calls.Load()) }
	}
	authorCapabilityInitialWithHTTP(t, true, bind, factory)
}
