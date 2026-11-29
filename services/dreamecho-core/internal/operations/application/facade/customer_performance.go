package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"encoding/json"
	"errors"
	"strings"
)

type CustomerPerformanceCatalog struct {
	Definition  domain.CustomerPerformanceCatalogDefinition `json:"definition"`
	ContentHash string                                      `json:"contentHash"`
	ETag        string                                      `json:"etag"`
}
type CustomerPerformanceService struct {
	store     ports.CustomerPerformancePolicyStore
	validator CanonicalValidator
}

func NewCustomerPerformanceService(store ports.CustomerPerformancePolicyStore, validator CanonicalValidator) *CustomerPerformanceService {
	return &CustomerPerformanceService{store, validator}
}
func (s *CustomerPerformanceService) ready() bool {
	return s != nil && s.store != nil && s.validator != nil
}
func (s *CustomerPerformanceService) LockPublishedPolicyRead(ctx context.Context, scope Scope) error {
	if !s.ready() {
		return domain.ErrPerformancePolicyUnavailable
	}
	return s.store.LockPublishedPolicyRead(ctx, scope)
}

// Private source is returned only inside Core orchestration. Its metadata is
// never part of the catalog definition/hash or any customer response.
func (s *CustomerPerformanceService) Current(ctx context.Context, scope Scope) (CustomerPerformanceCatalog, *domain.PerformancePolicySnapshot, error) {
	empty := CustomerPerformanceCatalog{}
	if !s.ready() {
		return empty, nil, domain.ErrPerformancePolicyUnavailable
	}
	snapshot, err := s.store.GetCurrent(ctx, scope)
	var policy *domain.PerformancePolicy
	var source *domain.PerformancePolicySnapshot
	if err == nil {
		validation := &PerformancePolicyCatalogService{validator: s.validator}
		if validation.validateSnapshot(snapshot) != nil {
			return empty, nil, domain.ErrPerformancePolicyUnavailable
		}
		var definition domain.PerformancePolicyDefinitionV1
		if json.Unmarshal(snapshot.DefinitionJSON, &definition) != nil {
			return empty, nil, domain.ErrPerformancePolicyUnavailable
		}
		policy, err = domain.NewPerformancePolicy(definition)
		if err != nil {
			return empty, nil, err
		}
		source = &snapshot
	} else if !errors.Is(err, domain.ErrPerformancePolicyNotFound) {
		return empty, nil, err
	}
	definition, err := domain.ProjectCustomerPerformanceCatalog(policy)
	if err != nil {
		return empty, nil, err
	}
	raw, err := json.Marshal(definition)
	if err != nil {
		return empty, nil, err
	}
	raw, err = canonical(raw)
	if err != nil || len(raw) > 262144 || s.validator.Validate("#/$defs/CustomerPerformanceCatalogDefinitionV1", raw) != nil {
		return empty, nil, domain.ErrPerformancePolicyUnavailable
	}
	hash := domain.PerformancePolicyRawHash(raw)
	result := CustomerPerformanceCatalog{Definition: definition, ContentHash: hash, ETag: "\"dreamecho-capability-catalog-" + strings.TrimPrefix(hash, "sha256:") + "\""}
	if s.validator.Validate("#/$defs/CustomerPerformanceCatalogV1", mustPolicyJSON(result)) != nil {
		return empty, nil, domain.ErrPerformancePolicyUnavailable
	}
	return result, source, nil
}
func performanceScopeHash(tenant, principal, region string) (string, error) {
	raw, err := canonical(mustPolicyJSON(map[string]string{"tenantId": tenant, "principalId": principal, "region": region}))
	if err != nil {
		return "", err
	}
	return domain.PerformancePolicyRawHash(raw), nil
}
