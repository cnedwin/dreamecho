package facade

import (
	"bytes"
	"context"
	"dreamecho.local/core/internal/world/domain"
	"dreamecho.local/core/internal/world/ports"
	"encoding/json"
)

type PlaytestWorldCommand = domain.PlaytestWorldCommand
type PlaytestCreationReceipt = domain.PlaytestCreationReceipt
type EntryBinding = domain.EntryBinding

var ErrPlaytestGrantConsumed = domain.ErrPlaytestGrantConsumed

func PlaytestCreationFingerprint(grant string, request []byte) (string, error) {
	if !typedID(grant, "playtestgrant") || len(request) == 0 || len(request) > 16384 {
		return "", ErrInvalid
	}
	raw, e := json.Marshal(map[string]any{"kind": "dreamecho.private_playtest.world.create.v1", "targetId": grant, "request": json.RawMessage(request)})
	if e != nil {
		return "", ErrInvalid
	}
	return hashCanonicalWorldJSON(raw)
}
func PlaytestEntryBindingHash(binding []byte) (string, error) {
	var value map[string]json.RawMessage
	if json.Unmarshal(binding, &value) != nil || string(value["kind"]) != `"private_playtest"` {
		return "", ErrInvalid
	}
	delete(value, "bindingHash")
	value["kind"] = json.RawMessage(`"dreamecho.private_playtest.entry_binding.v1"`)
	raw, e := json.Marshal(value)
	if e != nil {
		return "", ErrInvalid
	}
	return hashCanonicalWorldJSON(raw)
}
func (s *Service) playtest(owner OwnerScope) (ports.PlaytestRepository, error) {
	if s == nil || !owner.valid() {
		return nil, ErrInvalid
	}
	r, ok := s.repository.(ports.PlaytestRepository)
	if !ok {
		return nil, ErrUnavailable
	}
	return r, nil
}
func (s *Service) CreatePlaytestWorld(ctx context.Context, owner OwnerScope, c PlaytestWorldCommand) (PlaytestCreationReceipt, error) {
	r, e := s.playtest(owner)
	if e != nil {
		return PlaytestCreationReceipt{}, e
	}
	fp, e := PlaytestCreationFingerprint(c.GrantID, c.RequestJSON)
	if e != nil || fp != c.RequestFingerprint || !creationKey.MatchString(c.IdempotencyKey) || !typedID(c.OperationID, "operation") || !typedID(c.InstanceID, "instance") || !typedID(c.RootBranchID, "branch") || !typedID(c.IngressSourceID, "source") || len(c.OriginJSON) == 0 || len(c.OriginJSON) > 16384 || len(c.ProjectionJSON) == 0 || len(c.ProjectionJSON) > 65536 || len(c.CompatibilityJSON) == 0 || len(c.CompatibilityJSON) > 65536 || !json.Valid(c.OriginJSON) || !json.Valid(c.ProjectionJSON) || !json.Valid(c.CompatibilityJSON) {
		return PlaytestCreationReceipt{}, ErrInvalid
	}
	// Request and projection remain exact owned snapshots through this call.
	c.OriginJSON = bytes.Clone(c.OriginJSON)
	c.ProjectionJSON = bytes.Clone(c.ProjectionJSON)
	c.RequestJSON = bytes.Clone(c.RequestJSON)
	c.CompatibilityJSON = bytes.Clone(c.CompatibilityJSON)
	return r.CreatePlaytestWorld(ctx, Scope{owner.TenantID, owner.PrincipalID, owner.Region, c.InstanceID, c.RootBranchID}.port(), c)
}
func (s *Service) InspectPlaytestCreation(ctx context.Context, owner OwnerScope, grant, key, fp string) (PlaytestCreationReceipt, error) {
	r, e := s.playtest(owner)
	if e != nil {
		return PlaytestCreationReceipt{}, e
	}
	if !typedID(grant, "playtestgrant") || !creationKey.MatchString(key) || !contentHash.MatchString(fp) {
		return PlaytestCreationReceipt{}, ErrInvalid
	}
	return r.InspectPlaytestCreation(ctx, owner.port(), grant, key, fp)
}
func (s *Service) ReadEntryBinding(ctx context.Context, scope Scope) (EntryBinding, error) {
	if !s.ready(scope) {
		return EntryBinding{}, ErrInvalid
	}
	r, e := s.playtest(OwnerScope{scope.TenantID, scope.PrincipalID, scope.Region})
	if e != nil {
		return EntryBinding{}, e
	}
	return r.ReadEntryBinding(ctx, scope.port())
}
