package facade

import (
	"bytes"
	"context"
	"encoding/json"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

type PerformancePolicyCatalogService struct {
	store     ports.PerformancePolicyCatalogStore
	validator CanonicalValidator
}

func NewPerformancePolicyCatalogService(store ports.PerformancePolicyCatalogStore, validator CanonicalValidator) *PerformancePolicyCatalogService {
	return &PerformancePolicyCatalogService{store: store, validator: validator}
}
func (s *PerformancePolicyCatalogService) ready() bool {
	return s != nil && s.store != nil && s.validator != nil
}
func (s *PerformancePolicyCatalogService) DecodeCreate(raw []byte) (domain.DecodedPerformancePolicy, error) {
	return s.decode(domain.PerformancePolicyCreate, "", "", raw)
}
func (s *PerformancePolicyCatalogService) DecodeUpdate(id, tag string, raw []byte) (domain.DecodedPerformancePolicy, error) {
	return s.decode(domain.PerformancePolicyUpdate, id, tag, raw)
}
func (s *PerformancePolicyCatalogService) decode(kind, id, tag string, raw []byte) (domain.DecodedPerformancePolicy, error) {
	empty := domain.DecodedPerformancePolicy{}
	if !s.ready() {
		return empty, domain.ErrPerformancePolicyUnavailable
	}
	if len(raw) > domain.MaxPerformancePolicyRequestBytes {
		return empty, domain.ErrPerformancePolicyBudget
	}
	name := "CreatePerformancePolicyRequest"
	if kind == domain.PerformancePolicyUpdate {
		name = "UpdatePerformancePolicyRequest"
		if !domain.ValidPerformancePolicyID(id, "policy") || s.validator.Validate("#/$defs/EntityTag", mustPolicyJSON(tag)) != nil {
			return empty, domain.ErrPerformancePolicyInvalid
		}
	}
	// Validate raw input before JCS can normalize number spellings.
	if s.validator.Validate("#/$defs/"+name, raw) != nil {
		return empty, domain.ErrPerformancePolicyInvalid
	}
	canonicalRequest, err := canonical(raw)
	if err != nil {
		return empty, err
	}
	var request struct {
		Definition json.RawMessage `json:"definition"`
	}
	if json.Unmarshal(canonicalRequest, &request) != nil {
		return empty, domain.ErrPerformancePolicyInvalid
	}
	if len(request.Definition) > domain.MaxPerformancePolicyBytes {
		return empty, domain.ErrPerformancePolicyBudget
	}
	var definition domain.PerformancePolicyDefinitionV1
	if json.Unmarshal(request.Definition, &definition) != nil {
		return empty, domain.ErrPerformancePolicyInvalid
	}
	if _, err = domain.NewPerformancePolicy(definition); err != nil {
		return empty, err
	}
	fingerprint, err := performancePolicyFingerprint(kind, id, tag, request.Definition)
	if err != nil {
		return empty, err
	}
	return domain.DecodedPerformancePolicy{CanonicalRequestJSON: canonicalRequest, CanonicalDefinitionJSON: append([]byte{}, request.Definition...), ContentHash: domain.PerformancePolicyRawHash(request.Definition), RequestFingerprint: fingerprint}, nil
}
func mustPolicyJSON(v any) []byte { raw, _ := json.Marshal(v); return raw }
func (s *PerformancePolicyCatalogService) LockCatalog(ctx context.Context, scope Scope, epoch, version uint64) error {
	if !s.ready() {
		return domain.ErrPerformancePolicyUnavailable
	}
	return s.store.LockCatalog(ctx, scope, epoch, version)
}
func (s *PerformancePolicyCatalogService) Current(ctx context.Context, scope Scope) (domain.PerformancePolicySnapshot, error) {
	if !s.ready() {
		return domain.PerformancePolicySnapshot{}, domain.ErrPerformancePolicyUnavailable
	}
	result, err := s.store.GetCurrent(ctx, scope)
	if err != nil {
		return result, err
	}
	if err = s.validateSnapshot(result); err != nil {
		return domain.PerformancePolicySnapshot{}, err
	}
	return result, nil
}
func (s *PerformancePolicyCatalogService) validateSnapshot(v domain.PerformancePolicySnapshot) error {
	if v.Validate() != nil || s.validator.Validate("#/$defs/PerformancePolicySnapshotV1", mustPolicyJSON(v)) != nil {
		return domain.ErrPerformancePolicyUnavailable
	}
	canonicalDefinition, err := canonical(v.DefinitionJSON)
	if err != nil || !bytes.Equal(canonicalDefinition, v.DefinitionJSON) {
		return domain.ErrPerformancePolicyUnavailable
	}
	var definition domain.PerformancePolicyDefinitionV1
	if json.Unmarshal(v.DefinitionJSON, &definition) != nil {
		return domain.ErrPerformancePolicyUnavailable
	}
	if _, err := domain.NewPerformancePolicy(definition); err != nil {
		return domain.ErrPerformancePolicyUnavailable
	}
	return nil
}

func performancePolicyFingerprint(kind, id, tag string, definition []byte) (string, error) {
	value := map[string]any{"request": map[string]any{"definition": json.RawMessage(definition)}}
	switch kind {
	case domain.PerformancePolicyCreate:
		value["kind"] = "dreamecho.operations.performance_policy.create.v1"
	case domain.PerformancePolicyUpdate:
		value["kind"] = "dreamecho.operations.performance_policy.update.v1"
		value["policyId"] = id
		value["ifMatch"] = tag
	default:
		return "", domain.ErrPerformancePolicyInvalid
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return "", domain.ErrPerformancePolicyInvalid
	}
	raw, err = canonical(raw)
	if err != nil {
		return "", domain.ErrPerformancePolicyInvalid
	}
	return domain.PerformancePolicyRawHash(raw), nil
}
func (s *PerformancePolicyCatalogService) InspectOriginal(ctx context.Context, scope Scope, q domain.PerformancePolicyOriginalQuery) (domain.PerformancePolicyWrite, error) {
	if !s.ready() {
		return domain.PerformancePolicyWrite{}, domain.ErrPerformancePolicyUnavailable
	}
	if q.Validate() != nil {
		return domain.PerformancePolicyWrite{}, domain.ErrPerformancePolicyInvalid
	}
	v, err := s.store.InspectOriginal(ctx, scope, q)
	if err == nil {
		err = s.validateWrite(v, q)
	}
	return v, err
}
func (s *PerformancePolicyCatalogService) validateWrite(v domain.PerformancePolicyWrite, q domain.PerformancePolicyOriginalQuery) error {
	r := v.Receipt
	if s.validateSnapshot(v.Snapshot) != nil || r.Metadata != v.Snapshot.Metadata || r.OperationType != q.OperationType || r.TargetID != q.TargetID || r.IdempotencyKey != q.IdempotencyKey || r.RequestFingerprint != q.RequestFingerprint || !domain.ValidPerformancePolicyID(r.OperationID, "operation") {
		return domain.ErrPerformancePolicyUnavailable
	}
	if r.OperationType == domain.PerformancePolicyCreate {
		if r.TargetID != "performance-policies" || r.PreviousMetadata != nil || r.Metadata.Revision != 1 {
			return domain.ErrPerformancePolicyUnavailable
		}
	} else {
		p := r.PreviousMetadata
		if p == nil || p.Validate() != nil || p.PolicyID != r.Metadata.PolicyID || p.Revision >= domain.MaxPerformancePolicyRevision || r.Metadata.Revision != p.Revision+1 || r.TargetID != r.Metadata.PolicyID {
			return domain.ErrPerformancePolicyUnavailable
		}
	}
	previousTag := ""
	if r.PreviousMetadata != nil {
		previousTag = r.PreviousMetadata.ETag
	}
	fingerprint, err := performancePolicyFingerprint(r.OperationType, r.Metadata.PolicyID, previousTag, v.Snapshot.DefinitionJSON)
	if err != nil || fingerprint != r.RequestFingerprint {
		return domain.ErrPerformancePolicyUnavailable
	}
	return nil
}
func (s *PerformancePolicyCatalogService) Create(ctx context.Context, scope Scope, c domain.PerformancePolicyCommand) (domain.PerformancePolicyWrite, error) {
	return s.write(ctx, scope, domain.PerformancePolicyCreate, c)
}
func (s *PerformancePolicyCatalogService) Update(ctx context.Context, scope Scope, c domain.PerformancePolicyCommand) (domain.PerformancePolicyWrite, error) {
	return s.write(ctx, scope, domain.PerformancePolicyUpdate, c)
}
func (s *PerformancePolicyCatalogService) write(ctx context.Context, scope Scope, kind string, c domain.PerformancePolicyCommand) (domain.PerformancePolicyWrite, error) {
	empty := domain.PerformancePolicyWrite{}
	if !s.ready() {
		return empty, domain.ErrPerformancePolicyUnavailable
	}
	if !domain.ValidPerformancePolicyScope(scope) || !domain.ValidPerformancePolicyID(c.OperationID, "operation") || !domain.ValidPerformancePolicyID(c.PolicyID, "policy") {
		return empty, domain.ErrPerformancePolicyInvalid
	}
	decoded, err := s.decode(kind, c.PolicyID, c.IfMatch, c.RequestJSON)
	if err != nil {
		return empty, err
	}
	target := c.PolicyID
	if kind == domain.PerformancePolicyCreate {
		target = "performance-policies"
	}
	q := domain.PerformancePolicyOriginalQuery{OperationType: kind, TargetID: target, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: decoded.RequestFingerprint}
	if q.Validate() != nil {
		return empty, domain.ErrPerformancePolicyInvalid
	}
	v, err := s.store.Write(ctx, scope, domain.PersistPerformancePolicy{Kind: kind, Command: c, Decoded: decoded})
	if err == nil {
		err = s.validateWrite(v, q)
	}
	return v, err
}
