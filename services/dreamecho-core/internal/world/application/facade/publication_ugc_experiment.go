package facade

import (
	"context"
	"dreamecho.local/core/internal/world/domain"
	"dreamecho.local/core/internal/world/ports"
	"encoding/json"
)

type ApprovedExperimentWorldCommand = domain.ApprovedExperimentWorldCommand
type ApprovedExperimentWorldReceipt = domain.ApprovedExperimentWorldReceipt

// NewServiceWithPublicationHasher explicitly enables publication fingerprinting.
// Other World commands retain their existing constructor and permissions.
func NewServiceWithPublicationHasher(repository ports.Repository, hasher ports.PublicationHasher) *Service {
	return &Service{repository: repository, publicationHasher: hasher}
}

func (s *Service) ApprovedExperimentWorldFingerprint(raw []byte) (string, error) {
	if s == nil || s.publicationHasher == nil {
		return "", ErrUnavailable
	}
	return ApprovedExperimentWorldFingerprint(raw, s.publicationHasher)
}

func ApprovedExperimentWorldFingerprint(raw []byte, hasher ports.PublicationHasher) (string, error) {
	if hasher == nil {
		return "", ErrUnavailable
	}
	var q map[string]json.RawMessage
	if json.Unmarshal(raw, &q) != nil {
		return "", ErrInvalid
	}
	v, _ := json.Marshal(map[string]any{"kind": "dreamecho.approved_experiment.world.create.v1", "request": json.RawMessage(raw)})
	return hasher.CanonicalHash(v)
}
func ApprovedExperimentBindingHash(raw []byte, hasher ports.PublicationHasher) (string, error) {
	if hasher == nil {
		return "", ErrUnavailable
	}
	var b map[string]json.RawMessage
	if json.Unmarshal(raw, &b) != nil {
		return "", ErrInvalid
	}
	delete(b, "bindingHash")
	v, _ := json.Marshal(map[string]any{"kind": "dreamecho.approved_experiment.entry_binding.v1", "binding": b})
	return hasher.CanonicalHash(v)
}
func (s *Service) CreateApprovedExperimentWorld(ctx context.Context, owner OwnerScope, c ApprovedExperimentWorldCommand) (ApprovedExperimentWorldReceipt, error) {
	if s == nil || s.repository == nil || !owner.valid() || !typedID(c.InstanceID, "instance") || !typedID(c.RootBranchID, "branch") || !typedID(c.OperationID, "operation") || !typedID(c.IngressSourceID, "source") || !typedID(c.GrantID, "contentgrant") {
		return ApprovedExperimentWorldReceipt{}, ErrInvalid
	}
	r, ok := s.repository.(ports.ApprovedExperimentRepository)
	if !ok {
		return ApprovedExperimentWorldReceipt{}, ErrInvalid
	}
	sc := Scope{TenantID: owner.TenantID, PrincipalID: owner.PrincipalID, Region: owner.Region, InstanceID: c.InstanceID, BranchID: c.RootBranchID}
	return r.CreateApprovedExperimentWorld(ctx, sc.port(), c)
}
func (s *Service) InspectApprovedExperimentWorld(ctx context.Context, owner OwnerScope, key, fp string) (ApprovedExperimentWorldReceipt, error) {
	if s == nil || s.repository == nil || !owner.valid() {
		return ApprovedExperimentWorldReceipt{}, ErrInvalid
	}
	r, ok := s.repository.(ports.ApprovedExperimentRepository)
	if !ok {
		return ApprovedExperimentWorldReceipt{}, ErrInvalid
	}
	return r.InspectApprovedExperimentWorld(ctx, owner.port(), key, fp)
}
