package facade

import (
	"bytes"
	"context"
	"encoding/json"

	"dreamecho.local/core/internal/world/domain"
	"dreamecho.local/core/internal/world/ports"
)

type BranchForkBasis = ports.BranchForkBasis
type BranchForkCommand = ports.BranchForkCommand
type BranchForkReceipt = ports.BranchForkReceipt
type BranchForkOrigin = ports.BranchForkOrigin

var ErrForkSnapshotUnavailable = ports.ErrForkSnapshotUnavailable

// BranchForkFingerprint binds the instance path as well as the exact canonical
// business request. A retry can never turn an old key into a different branch.
func BranchForkFingerprint(instance string, raw []byte) (string, error) {
	if !typedID(instance, "instance") || len(raw) == 0 || len(raw) > 4096 || !json.Valid(raw) {
		return "", ErrInvalid
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != 3 || fields["fromBranchId"] == nil || fields["forkAtEventSequence"] == nil || fields["expectedWorldRevision"] == nil {
		return "", ErrInvalid
	}
	for _, field := range fields {
		if bytes.Equal(bytes.TrimSpace(field), []byte("null")) {
			return "", ErrInvalid
		}
	}
	var body struct {
		FromBranchID          string `json:"fromBranchId"`
		ForkAtEventSequence   uint64 `json:"forkAtEventSequence"`
		ExpectedWorldRevision uint64 `json:"expectedWorldRevision"`
	}
	if json.Unmarshal(raw, &body) != nil || !typedID(body.FromBranchID, "branch") || body.ForkAtEventSequence > domain.MaxSafeCounter || body.ExpectedWorldRevision > domain.MaxSafeCounter || body.ForkAtEventSequence > body.ExpectedWorldRevision {
		return "", ErrInvalid
	}
	envelope, err := json.Marshal(struct {
		Version   string          `json:"fingerprintVersion"`
		Operation string          `json:"operationType"`
		Target    string          `json:"targetId"`
		Body      json.RawMessage `json:"body"`
	}{"1", "timeline.branch.create", instance, raw})
	if err != nil {
		return "", ErrInvalid
	}
	return hashCanonicalWorldJSON(envelope)
}
func (s *Service) forkRepository() (ports.ForkRepository, error) {
	if s == nil {
		return nil, ErrUnavailable
	}
	r, ok := s.repository.(ports.ForkRepository)
	if !ok {
		return nil, ErrUnavailable
	}
	return r, nil
}
func (s *Service) InspectBranchFork(ctx context.Context, owner OwnerScope, key, fingerprint string) (BranchForkReceipt, error) {
	if !owner.valid() || !creationKey.MatchString(key) || !contentHash.MatchString(fingerprint) {
		return BranchForkReceipt{}, ErrInvalid
	}
	r, e := s.forkRepository()
	if e != nil {
		return BranchForkReceipt{}, e
	}
	return r.InspectBranchFork(ctx, owner.port(), key, fingerprint)
}
func (s *Service) PrepareBranchFork(ctx context.Context, scope Scope, expected, cutoff uint64) (BranchForkBasis, error) {
	if !scope.valid() || cutoff > expected || expected > domain.MaxSafeCounter {
		return BranchForkBasis{}, ErrInvalid
	}
	r, e := s.forkRepository()
	if e != nil {
		return BranchForkBasis{}, e
	}
	return r.PrepareBranchFork(ctx, scope.port(), expected, cutoff)
}
func (s *Service) CreateBranchFork(ctx context.Context, scope Scope, c BranchForkCommand) (BranchForkReceipt, error) {
	if !scope.valid() || !typedID(c.BranchID, "branch") || c.BranchID == scope.BranchID || !creationKey.MatchString(c.IdempotencyKey) || !contentHash.MatchString(c.RequestFingerprint) || !contentHash.MatchString(c.Basis.SnapshotHash) || c.Basis.Sequence > c.ExpectedRevision || c.Basis.CapturedAt.IsZero() {
		return BranchForkReceipt{}, ErrInvalid
	}
	r, e := s.forkRepository()
	if e != nil {
		return BranchForkReceipt{}, e
	}
	return r.CreateBranchFork(ctx, scope.port(), c)
}
func (s *Service) ReadBranchForkOrigin(ctx context.Context, scope Scope) (BranchForkOrigin, error) {
	if !scope.valid() {
		return BranchForkOrigin{}, ErrInvalid
	}
	r, e := s.forkRepository()
	if e != nil {
		return BranchForkOrigin{}, e
	}
	return r.ReadBranchForkOrigin(ctx, scope.port())
}
