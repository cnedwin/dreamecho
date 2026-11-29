//go:build integration

package postgres_test

import (
	"context"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// A locally synthesized schema-bound response; no network or provider billing.
type syntheticInitialCompletionSender struct {
	t     *testing.T
	calls int
	plan  domain.CapabilityProcurementPlan
}

func (s *syntheticInitialCompletionSender) SendAuthorRuntime(_ context.Context, p *core.AuthorRuntimePermit) ([]byte, error) {
	s.calls++
	request, err := p.Consume()
	if err != nil {
		return nil, err
	}
	if len(s.plan.Models) == 0 {
		return nil, fmt.Errorf("original procurement has no model")
	}
	expires, err := time.Parse(time.RFC3339Nano, request.Authorization.ExpiresAt)
	if err != nil {
		return nil, err
	}
	for _, bound := range []time.Time{s.plan.ValidUntil, s.plan.DeadlineAt, s.plan.Models[0].ValidUntil} {
		if bound.IsZero() || expires.After(bound) {
			return nil, fmt.Errorf("authorization exceeds frozen procurement bound")
		}
	}
	auth, _ := json.Marshal(request.Authorization)
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(auth, &fields); err != nil {
		return nil, err
	}
	binding := map[string]json.RawMessage{}
	for _, key := range []string{"anchor", "taskId", "taskHash", "contextHash", "contextCanonicalBytes", "configurationHash", "dependencyManifestHash", "targetField", "routingAttemptId", "dispatchAuthorizationId", "providerCallId", "providerIdentity", "controlVersion", "executionFence", "authorityGeneration", "requestHash", "adapterKey", "adapterVersion"} {
		binding[key] = fields[key]
	}
	candidate := map[string]any{"kind": "text", "text": "Synthetic AUTHOR candidate."}
	canonical := performanceCanonical(s.t, candidate)
	hash := performanceHash(canonical)
	result := map[string]any{"schemaVersion": "1", "status": "proposed", "binding": binding, "candidate": candidate, "candidateHash": hash, "candidateCanonicalBytes": len(canonical), "transport": map[string]any{"state": "response_received", "outputState": "complete", "providerRequestHash": hash, "providerResponseHash": hash, "httpStatus": 200, "billingItemId": nil, "usage": map[string]any{"kind": "absent"}}}
	raw, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	if err = loadHTTPValidator(s.t).Validate("#/$defs/AuthorRuntimeTextExecutionResultV1", raw); err != nil {
		return nil, err
	}
	return raw, nil
}
