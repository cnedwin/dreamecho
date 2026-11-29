package facade

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/ports"
)

type authorWriteRouteStore struct{ ports.Store }
type authorWriteRouteVerifier struct{ ports.AuthorityVerifier }

func authorWriteGolden(t *testing.T, name string, subject identity.Subject) []byte {
	t.Helper()
	root, e := os.Getwd()
	if e != nil {
		t.Fatal(e)
	}
	for {
		if _, e = os.Stat(filepath.Join(root, "go.work")); e == nil {
			break
		}
		next := filepath.Dir(root)
		if next == root {
			t.Fatal("workspace missing")
		}
		root = next
	}
	raw, e := os.ReadFile(filepath.Join(root, "contracts/examples/accepted", name+".json"))
	if e != nil {
		t.Fatal(e)
	}
	var value map[string]any
	if json.Unmarshal(raw, &value) != nil {
		t.Fatal("golden invalid")
	}
	owner, e := commerce.PerformanceOperationScopeHash(commerce.PerformanceOperationActor{TenantID: subject.TenantID, PrincipalID: subject.PrincipalID, Region: subject.Region})
	if e != nil {
		t.Fatal(e)
	}
	value["ownerScopeHash"] = owner
	raw, e = json.Marshal(value)
	if e != nil {
		t.Fatal(e)
	}
	return raw
}

// Actual PublicCore branches are exercised. The UOW probes intentionally do not
// enter business callbacks: this tests commit-knowledge routing, not PostgreSQL.
func TestAuthorGenerationWritesSelectServiceUOWAndUnknownNeverProbes(t *testing.T) {
	policy, _, _ := policyUnitFixture(t)
	subject := identity.Subject{TenantID: "de_tenant_" + strings.Repeat("0", 26), PrincipalID: "de_principal_" + strings.Repeat("0", 26), Region: "local", SessionEpoch: 1, AuthorizationVersion: 1}
	for _, tc := range []struct {
		name, operation, golden string
		write                   bool
	}{
		{"accept", "createAuthoringPerformanceOperation", "CreateAuthoringPerformanceOperationRequestV1", true},
		{"cancel", "requestAuthoringPerformanceCancellation", "RequestAuthoringPerformanceCancellationV1", true},
		{"admission original", "readOriginalAuthoringPerformanceOperation", "PerformanceAdmissionOriginalReadQueryV1", false},
		{"cancel original", "readOriginalAuthoringPerformanceCancellation", "PerformanceCancellationOriginalReadQueryV1", false},
		{"terminal original", "readOriginalAuthoringPerformanceTerminal", "PerformanceTerminalOriginalReadQueryV1", false},
		{"current", "getAuthoringPerformanceOperationState", "", false},
		{"wallet", "getAuthoringPerformanceWallet", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			httpUOW := &policyProbeOutcome{knowledge: Reconciling}
			execUOW := &policyProbeOutcome{knowledge: Reconciling}
			p := NewPublicCore(PublicCoreConfig{UnitOfWork: httpUOW, AuthorGenerationWriteUnitOfWork: execUOW, PerformanceOperations: commerce.NewPerformanceOperationService(nil, policy.validator, commerce.PerformanceOperationOptions{}), Identity: &identity.Service{}, Validator: policy.validator, Coordinator: New(Config{Store: &authorWriteRouteStore{}, Authority: &authorWriteRouteVerifier{}})})
			r := PublicRequest{OperationID: tc.operation, Subject: subject, IdempotencyKey: "author_write_uow_key_01", Parameters: map[string]string{"operationId": "de_perfop_" + strings.Repeat("0", 26)}}
			if tc.golden != "" {
				r.Body = authorWriteGolden(t, tc.golden, subject)
			}
			_, e := p.Execute(context.Background(), r)
			var failure PublicFailure
			if !errors.As(e, &failure) || failure.Status != 503 || failure.Code != "DREAMECHO_OPERATION_UNKNOWN_OUTCOME" || failure.Retryable {
				t.Fatal("unknown UOW did not stay unknown", e)
			}
			wantHTTP, wantExec := 1, 0
			if tc.write {
				wantHTTP, wantExec = 0, 1
			}
			if httpUOW.calls != wantHTTP || execUOW.calls != wantExec {
				t.Fatalf("wrong pool or post-unknown probe: HTTP=%d exec=%d", httpUOW.calls, execUOW.calls)
			}
		})
	}
}

func TestAuthorGenerationWriteUOWNilRetainsDefaultUnavailableComposition(t *testing.T) {
	policy, _, _ := policyUnitFixture(t)
	uow := &policyProbeOutcome{knowledge: Reconciling}
	p := NewPublicCore(PublicCoreConfig{UnitOfWork: uow, PerformanceOperations: commerce.NewPerformanceOperationService(nil, policy.validator, commerce.PerformanceOperationOptions{}), Identity: &identity.Service{}, Validator: policy.validator, Coordinator: New(Config{Store: &authorWriteRouteStore{}, Authority: &authorWriteRouteVerifier{}})})
	subject := identity.Subject{TenantID: "de_tenant_" + strings.Repeat("0", 26), PrincipalID: "de_principal_" + strings.Repeat("0", 26), Region: "local"}
	r := PublicRequest{OperationID: "createAuthoringPerformanceOperation", Subject: subject, IdempotencyKey: "author_write_uow_key_02", Body: authorWriteGolden(t, "CreateAuthoringPerformanceOperationRequestV1", subject)}
	_, e := p.Execute(context.Background(), r)
	var failure PublicFailure
	if !errors.As(e, &failure) || failure.Code != "DREAMECHO_OPERATION_UNKNOWN_OUTCOME" || uow.calls != 1 {
		t.Fatal("default UOW path changed", e, uow.calls)
	}
}
