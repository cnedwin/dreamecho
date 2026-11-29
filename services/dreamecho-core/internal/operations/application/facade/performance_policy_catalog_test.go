package facade

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/platform/wire"
)

type policyReadFixture struct{ result domain.PerformancePolicyWrite }

func (*policyReadFixture) LockCatalog(context.Context, domain.Scope, uint64, uint64) error {
	return nil
}

type policyProbeOutcome struct {
	knowledge domain.Knowledge
	err       error
	calls     int
}

func (u *policyProbeOutcome) Within(context.Context, domain.Scope, func(context.Context) error) (domain.Knowledge, error) {
	u.calls++
	return u.knowledge, u.err
}
func TestPerformancePolicyKnownRollbackRechecksIdentityWithoutStorageClassification(t *testing.T) {
	for _, row := range []struct {
		name      string
		knowledge domain.Knowledge
		err       error
		want      int
	}{
		{"current", domain.Committed, nil, 412},
		{"expired", domain.KnownNotCommitted, identity.ErrUnauthorized, 401},
		{"wrong-role", domain.KnownNotCommitted, identity.ErrForbidden, 403},
		{"identity-unavailable", domain.KnownNotCommitted, errors.New("private storage message"), 503},
		{"probe-unknown", domain.Reconciling, nil, 503},
	} {
		t.Run(row.name, func(t *testing.T) {
			probe := &policyProbeOutcome{knowledge: row.knowledge, err: row.err}
			p := NewPublicCore(PublicCoreConfig{UnitOfWork: probe})
			err := p.performanceRolledBackError(context.Background(), PublicRequest{}, domain.ErrPerformancePolicyETagConflict)
			var failure PublicFailure
			if !errors.As(err, &failure) || failure.Status != row.want || probe.calls != 1 || strings.Contains(err.Error(), "private") {
				t.Fatalf("mapping=%v calls=%d", err, probe.calls)
			}
		})
	}
}
func (s *policyReadFixture) InspectOriginal(context.Context, domain.Scope, domain.PerformancePolicyOriginalQuery) (domain.PerformancePolicyWrite, error) {
	return s.result, nil
}
func (s *policyReadFixture) GetCurrent(context.Context, domain.Scope) (domain.PerformancePolicySnapshot, error) {
	return s.result.Snapshot, nil
}
func (*policyReadFixture) Write(context.Context, domain.Scope, domain.PersistPerformancePolicy) (domain.PerformancePolicyWrite, error) {
	return domain.PerformancePolicyWrite{}, errors.New("unexpected write")
}
func policyUnitFixture(t *testing.T) (*PerformancePolicyCatalogService, *policyReadFixture, []byte) {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	schema, err := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	validator, err := wire.NewValidator(schema)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/PerformancePolicyWriteResultV1.json"))
	if err != nil {
		t.Fatal(err)
	}
	store := &policyReadFixture{}
	if json.Unmarshal(proof, &store.result) != nil {
		t.Fatal("proof")
	}
	store.result.Snapshot.DefinitionJSON, err = canonical(store.result.Snapshot.DefinitionJSON)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/PerformancePolicyCreateRequest.json"))
	if err != nil {
		t.Fatal(err)
	}
	return NewPerformancePolicyCatalogService(store, validator), store, body
}
func TestPerformancePolicyCatalogVerifiesRecoveredFingerprintFromExactBody(t *testing.T) {
	service, store, _ := policyUnitFixture(t)
	r := store.result.Receipt
	if err := store.result.Snapshot.Validate(); err != nil {
		t.Fatalf("fixture snapshot %v metadata=%+v computedTag=%s", err, store.result.Snapshot.Metadata, domain.PerformancePolicyETag(store.result.Snapshot.Metadata))
	}
	q := domain.PerformancePolicyOriginalQuery{OperationType: r.OperationType, TargetID: r.TargetID, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: r.RequestFingerprint}
	if _, err := service.InspectOriginal(context.Background(), Scope{}, q); err != nil {
		t.Fatal(err)
	}
	q.RequestFingerprint = "sha256:" + strings.Repeat("0", 64)
	store.result.Receipt.RequestFingerprint = q.RequestFingerprint
	if _, err := service.InspectOriginal(context.Background(), Scope{}, q); !errors.Is(err, domain.ErrPerformancePolicyUnavailable) {
		t.Fatalf("corrupt source fingerprint admitted: %v", err)
	}
}
func TestPerformancePolicyCatalogDecodeKeepsRawValidationAndClosedRequiredFields(t *testing.T) {
	service, _, body := policyUnitFixture(t)
	decoded, err := service.DecodeCreate(body)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.ContentHash != "sha256:1ba286080ffe0c6cef40d69dd5846f369fb8636438c69fbc1f7d66f670806622" {
		t.Fatal("golden hash")
	}
	var request map[string]any
	if json.Unmarshal(body, &request) != nil {
		t.Fatal("fixture")
	}
	definition := request["definition"].(map[string]any)
	model := definition["models"].([]any)[0].(map[string]any)
	for _, value := range []any{nil, false, "1", 1.5} {
		model["maxInputTokens"] = value
		raw, _ := json.Marshal(request)
		if _, err := service.DecodeCreate(raw); !errors.Is(err, domain.ErrPerformancePolicyInvalid) {
			t.Fatalf("invalid token %v admitted: %v", value, err)
		}
	}
	model["maxInputTokens"] = 0
	delete(model, "enabled")
	raw, _ := json.Marshal(request)
	if _, err := service.DecodeCreate(raw); !errors.Is(err, domain.ErrPerformancePolicyInvalid) {
		t.Fatal("omitted boolean defaulted")
	}
	if _, err := service.DecodeCreate([]byte(`{"definition":{},"definition":{}}`)); err == nil {
		t.Fatal("duplicate raw keys admitted")
	}
}
