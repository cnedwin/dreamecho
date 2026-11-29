package facade

import (
	"context"
	"encoding/json"
	"regexp"
	"time"

	"dreamecho.local/core/internal/world/ports"
)

type OwnerScope struct{ TenantID, PrincipalID, Region string }
type WorldInstance struct {
	InstanceID, ContentVersion, RootBranchID string
	Revision                                 uint64
	CreatedAt, UpdatedAt                     time.Time
}
type CreateWorldCommand struct {
	IdempotencyKey, RequestFingerprint, InstanceID, RootBranchID, PublishedContentVersion, Locale string
	RequestJSON, CompatibilityJSON                                                                []byte
	Setup                                                                                         SetupCommand
}
type CreationReceipt struct {
	Instance          WorldInstance
	CompatibilityJSON []byte
	Replayed          bool
}

var creationKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
var contentHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
var localePattern = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$`)

func (s OwnerScope) valid() bool {
	return typedID(s.TenantID, "tenant") && typedID(s.PrincipalID, "principal") && len(s.Region) > 0 && len(s.Region) <= 64
}
func (s OwnerScope) port() ports.OwnerScope {
	return ports.OwnerScope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}
}
func (s *Service) discovery(scope OwnerScope) (ports.DiscoveryRepository, error) {
	if s == nil || !scope.valid() {
		return nil, ErrInvalid
	}
	r, ok := s.repository.(ports.DiscoveryRepository)
	if !ok {
		return nil, ErrUnavailable
	}
	return r, nil
}
func publicInstance(v ports.InstanceRecord) WorldInstance {
	return WorldInstance{v.InstanceID, v.ContentVersion, v.RootBranchID, v.Revision, v.CreatedAt, v.UpdatedAt}
}
func publicCreation(v ports.CreationReceipt) CreationReceipt {
	return CreationReceipt{publicInstance(v.Instance), append([]byte(nil), v.CompatibilityJSON...), v.Replayed}
}

// CreateWorld claims an original request key and creates its private fixture in
// the same unit of work. Only explicit development setup is currently supported:
// production requires a future unforgeable Content authorization, not a supplied
// version ID. The transport must validate canonical request/compatibility schemas.
func (s *Service) CreateWorld(ctx context.Context, owner OwnerScope, c CreateWorldCommand) (CreationReceipt, error) {
	r, err := s.discovery(owner)
	if err != nil {
		return CreationReceipt{}, err
	}
	if !creationKey.MatchString(c.IdempotencyKey) || !contentHash.MatchString(c.RequestFingerprint) || !contentHash.MatchString(c.PublishedContentVersion) || !typedID(c.InstanceID, "instance") || !typedID(c.RootBranchID, "branch") || len(c.Locale) > 35 || !localePattern.MatchString(c.Locale) || len(c.RequestJSON) == 0 || len(c.RequestJSON) > 262144 || len(c.CompatibilityJSON) == 0 || len(c.CompatibilityJSON) > 65536 || !json.Valid(c.RequestJSON) || !json.Valid(c.CompatibilityJSON) {
		return CreationReceipt{}, ErrInvalid
	}
	if !c.Setup.DevelopmentFixture || c.Setup.WorldVersionID != "" {
		return CreationReceipt{}, ErrUnavailable
	}
	state, rules, err := validatedSetup(c.Setup)
	if err != nil {
		return CreationReceipt{}, err
	}
	scope := Scope{owner.TenantID, owner.PrincipalID, owner.Region, c.InstanceID, c.RootBranchID}
	got, err := r.CreateWorld(ctx, scope.port(), ports.CreationRecord{IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, PublishedContentVersion: c.PublishedContentVersion, Locale: c.Locale, RequestJSON: append([]byte(nil), c.RequestJSON...), CompatibilityJSON: append([]byte(nil), c.CompatibilityJSON...), State: state, Rules: rules})
	return publicCreation(got), err
}
func (s *Service) FindWorld(ctx context.Context, owner OwnerScope, instanceID string) (WorldInstance, error) {
	r, err := s.discovery(owner)
	if err != nil {
		return WorldInstance{}, err
	}
	if !typedID(instanceID, "instance") {
		return WorldInstance{}, ErrInvalid
	}
	v, err := r.FindWorld(ctx, owner.port(), instanceID)
	return publicInstance(v), err
}
func (s *Service) LocateBranch(ctx context.Context, owner OwnerScope, branchID string) (Scope, error) {
	r, err := s.discovery(owner)
	if err != nil {
		return Scope{}, err
	}
	if !typedID(branchID, "branch") {
		return Scope{}, ErrInvalid
	}
	v, err := r.LocateBranch(ctx, owner.port(), branchID)
	return Scope{v.TenantID, v.PrincipalID, v.Region, v.InstanceID, v.BranchID}, err
}

// InspectCreation is read-only original lookup. ErrNotFound is never evidence of
// a failed COMMIT and must not cause an automatic new key or duplicate creation.
func (s *Service) InspectCreation(ctx context.Context, owner OwnerScope, key, fingerprint string) (CreationReceipt, error) {
	r, err := s.discovery(owner)
	if err != nil {
		return CreationReceipt{}, err
	}
	if !creationKey.MatchString(key) || !contentHash.MatchString(fingerprint) {
		return CreationReceipt{}, ErrInvalid
	}
	v, err := r.InspectCreation(ctx, owner.port(), key, fingerprint)
	return publicCreation(v), err
}
