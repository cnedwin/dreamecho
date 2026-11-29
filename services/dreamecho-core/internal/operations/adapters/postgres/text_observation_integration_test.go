//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

func textBytesHash(raw []byte) string {
	h := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(h[:])
}

type textWireHashes struct{ request, response string }
type textVendorEvidence struct {
	mu    sync.Mutex
	calls map[string]textWireHashes
}

// The actual outer HTTP listener emits the bounded normal ChatCompletion
// envelope fields found in the provider API, not just the minimal first fixture.
// Its candidate body still comes from the actual governed actor request.
func textOfficialVendor(t *testing.T, refusal bool) (*httptest.Server, *atomic.Int64, *textVendorEvidence) {
	t.Helper()
	minimal, calls := textHTTPVendor(t, false)
	evidence := &textVendorEvidence{calls: map[string]textWireHashes{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request, err := io.ReadAll(io.LimitReader(r.Body, 1048577))
		if err != nil || len(request) > 1048576 {
			t.Error("provider request exceeded bound")
			w.WriteHeader(400)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(request))
		recorder := httptest.NewRecorder()
		minimal.Config.Handler.ServeHTTP(recorder, r)
		if recorder.Code != 200 {
			t.Error("base actual provider request invalid")
			w.WriteHeader(400)
			return
		}
		var result map[string]any
		if json.Unmarshal(recorder.Body.Bytes(), &result) != nil {
			t.Error("invalid synthetic provider envelope")
			w.WriteHeader(400)
			return
		}
		result["service_tier"] = "default"
		result["system_fingerprint"] = "fp_local_fixture"
		choice := result["choices"].([]any)[0].(map[string]any)
		choice["logprobs"] = nil
		message := choice["message"].(map[string]any)
		message["refusal"] = nil
		message["annotations"] = []any{}
		if refusal {
			message["refusal"] = "Synthetic refusal."
			message["content"] = nil
		}
		usage := result["usage"].(map[string]any)
		usage["prompt_tokens_details"] = map[string]any{"cached_tokens": 3, "audio_tokens": 0}
		usage["completion_tokens_details"] = map[string]any{"reasoning_tokens": 0, "audio_tokens": 0, "accepted_prediction_tokens": 0, "rejected_prediction_tokens": 0}
		response, _ := json.Marshal(result)
		evidence.mu.Lock()
		evidence.calls[r.Header.Get("X-DreamEcho-Provider-Call-Id")] = textWireHashes{textBytesHash(request), textBytesHash(response)}
		evidence.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(response)
	}))
	t.Cleanup(server.Close)
	return server, calls, evidence
}

type textResultRecorder struct {
	inner   core.RuntimeInvoker
	results []core.RuntimeExecution
}

func (r *textResultRecorder) Execute(ctx context.Context, p *core.DispatchPermit) (core.RuntimeExecution, error) {
	out, err := r.inner.Execute(ctx, p)
	r.results = append(r.results, out)
	return out, err
}

func TestCoreTextRouteObservedOfficialHTTPEnvelopeBindsUsageWithoutPricing(t *testing.T) {
	f, c, v := textNativeBase(t)
	vendor, calls, evidence := textOfficialVendor(t, false)
	typed, err := textPythonRuntime(t, v, vendor.URL).WithTextObservations()
	if err != nil {
		t.Fatal(err)
	}
	runtime := &textResultRecorder{inner: typed}
	worker := textRouteWorker(t, f, c, v, runtime)
	locator := core.WorkerLocator{Scope: f.scope, Identity: domain.Identity(c.Identity), JobID: c.JobID}
	claim, err := worker.ClaimUndispatchedJob(context.Background(), locator)
	if err != nil || claim.Capability == nil {
		t.Fatal(err)
	}
	result, err := worker.ExecuteClaim(context.Background(), claim.Capability)
	if err != nil || result.Snapshot.Receipt == nil || result.Snapshot.CapturedUnits != 25 || result.Snapshot.HeldUnits != 0 || calls.Load() != 2 || len(runtime.results) != 2 {
		t.Fatalf("full provider envelope/typed transport did not commit exact original: calls%d result%s err%v", calls.Load(), result.Snapshot.BusinessOutcome, err)
	}
	for _, r := range runtime.results {
		if r.Status != "proposed" || len(r.TextObservations) != 1 {
			t.Fatal("missing typed actual observation")
		}
		o := r.TextObservations[0]
		response := o.Transport.Response
		evidence.mu.Lock()
		actual, ok := evidence.calls[o.ProviderCallID]
		evidence.mu.Unlock()
		if !ok || response == nil || response.ProviderRequestHash != actual.request || response.ProviderResponseHash != actual.response || response.OutputState != "complete" || response.HTTPStatus != 200 || o.DispatchAuthorizationID != r.Outcome.DispatchID || o.RuntimeRequestHash != r.Outcome.RequestHash || o.ExecutionFence != claim.Job.Fence || o.AuthorityGeneration != 1 {
			t.Fatal("candidate observation not bound to actual wire bytes and Core dispatch")
		}
		usage := response.Usage.Reported
		if usage == nil || response.Usage.Absent || usage.InputTokens != 11 || usage.OutputTokens != 5 || usage.TotalTokens != 16 || usage.CachedInputTokens == nil || *usage.CachedInputTokens != 3 {
			t.Fatal("reported usage/cached presence was changed")
		}
	}
	if _, err = worker.ExecuteClaim(context.Background(), claim.Capability); err == nil || calls.Load() != 2 {
		t.Fatal("observation created a second send permit")
	}
}

func TestCoreTextRouteObservedUnknownNeverInventsReceiptOrUsableOutput(t *testing.T) {
	for _, mode := range []string{"dropped_reply", "complete_refusal"} {
		t.Run(mode, func(t *testing.T) {
			f, c, v := textNativeBase(t)
			var vendor *httptest.Server
			var calls *atomic.Int64
			if mode == "dropped_reply" {
				vendor, calls = textHTTPVendor(t, true)
			} else {
				vendor, calls, _ = textOfficialVendor(t, true)
			}
			typed, err := textPythonRuntime(t, v, vendor.URL).WithTextObservations()
			if err != nil {
				t.Fatal(err)
			}
			runtime := &textResultRecorder{inner: typed}
			worker := textRouteWorker(t, f, c, v, runtime)
			locator := core.WorkerLocator{Scope: f.scope, Identity: domain.Identity(c.Identity), JobID: c.JobID}
			claim, err := worker.ClaimUndispatchedJob(context.Background(), locator)
			if err != nil || claim.Capability == nil {
				t.Fatal(err)
			}
			result, err := worker.ExecuteClaim(context.Background(), claim.Capability)
			if err == nil || result.Knowledge != core.Reconciling || calls.Load() != 1 || len(runtime.results) != 1 {
				t.Fatal("unknown result retried or became business terminal", err)
			}
			r := runtime.results[0]
			if r.Status != "provider_unknown" || len(r.Proposals) != 0 || len(r.TextObservations) != 1 {
				t.Fatal("unknown result returned output or lost bound metadata")
			}
			o := r.TextObservations[0]
			if mode == "dropped_reply" {
				if o.Transport.Unknown == nil || o.Transport.Response != nil || o.Transport.Unknown.ObservedResponseBytesHash != nil || o.Transport.Unknown.ObservedResponseBytes != 0 {
					t.Fatal("missing provider response was made into a receipt")
				}
			} else {
				if o.Transport.Response == nil || o.Transport.Response.OutputState != "none" || o.Transport.Response.Usage.Reported == nil || o.Transport.Response.Usage.Reported.TotalTokens != 16 {
					t.Fatal("complete refusal lost reported usage or became usable text")
				}
			}
			current, err := f.service.InspectOriginalCommit(context.Background(), f.scope, c.Identity)
			if err != nil || current.Snapshot.BusinessOutcome != "OPEN" || current.Snapshot.HeldUnits != 25 || current.Snapshot.CapturedUnits != 0 || current.Snapshot.ReleasedUnits != 0 {
				t.Fatal("observation was promoted to customer settlement", err)
			}
			next, err := worker.ClaimUndispatchedJob(context.Background(), locator)
			if err != nil || next.Capability != nil || calls.Load() != 1 {
				t.Fatal("typed unknown observation purchased a successor", err)
			}
		})
	}
}
