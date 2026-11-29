package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

type StoryProfileTarget = domain.StoryProfileTarget
type StoryProfileTargetQuery = domain.StoryProfileTargetQuery
type StoryProfileCommandRequest = domain.StoryProfileCommandRequest
type StoryProfileCommandOriginalQuery = domain.StoryProfileCommandOriginalQuery
type StoryProfileCommand = domain.StoryProfileCommand
type StoryProfileCommandReceipt = domain.StoryProfileCommandReceipt
type StoryProfileCommandPreview = domain.StoryProfileCommandPreview

const StoryProfileCommandProtocol = domain.StoryProfileCommandProtocol

func StoryProfileCommandTargetBinding(s Scope, q StoryProfileTargetQuery) (string, error) {
	var origin any
	if json.Unmarshal(q.Target.OriginScope, &origin) != nil {
		return "", ErrInvalid
	}
	target := map[string]any{"originScope": origin, "memoryId": q.Target.MemoryID, "memoryRevision": q.Target.MemoryRevision, "layer": q.Target.Layer, "sourceId": q.Target.PrimarySource.SourceID, "sourceRevision": q.Target.PrimarySource.SourceRevision, "contentHash": q.Target.PrimarySource.ContentHash}
	if q.Target.Layer == "l4_semantic" {
		target["factId"] = q.Target.FactID
		target["factRevision"] = q.Target.FactRevision
	} else {
		target["relationshipRevision"] = q.Target.RelationshipRevision
	}
	b, _ := json.Marshal(map[string]any{"kind": StoryProfileCommandProtocol, "scope": map[string]any{"tenantId": s.TenantID, "instanceId": s.InstanceID, "branchId": s.BranchID}, "observerCharacterId": q.ObserverID, "purpose": q.Purpose, "target": target})
	b, e := jsoncanonicalizer.Transform(b)
	if e != nil {
		return "", ErrInvalid
	}
	return bodyHash(string(b)), nil
}
func StoryProfileCommandFingerprint(s Scope, raw []byte) (string, error) {
	var request any
	if json.Unmarshal(raw, &request) != nil {
		return "", ErrInvalid
	}
	b, _ := json.Marshal(map[string]any{"kind": StoryProfileCommandProtocol, "scope": map[string]any{"tenantId": s.TenantID, "instanceId": s.InstanceID, "branchId": s.BranchID}, "request": request})
	b, e := jsoncanonicalizer.Transform(b)
	if e != nil {
		return "", ErrInvalid
	}
	return bodyHash(string(b)), nil
}
func (s *Service) ReadStoryProfileCommandTarget(ctx context.Context, v Scope, q StoryProfileTargetQuery, scene string) (StoryProfileCommandPreview, error) {
	if !s.ready(v) || !domain.ValidStoryProfileTargetQuery(q) || !typedID(scene, "scene") {
		return StoryProfileCommandPreview{}, ErrInvalid
	}
	r, ok := s.repository.(ports.StoryProfileCommandRepository)
	if !ok {
		return StoryProfileCommandPreview{}, ErrBlocked
	}
	return r.ReadStoryProfileCommandTarget(ctx, v, q, scene)
}
func (s *Service) InspectStoryProfileCommand(ctx context.Context, v Scope, q StoryProfileCommandOriginalQuery) (StoryProfileCommandReceipt, error) {
	if !s.ready(v) || q.SchemaVersion != "1" || q.Protocol != StoryProfileCommandProtocol || !typedID(q.ObserverID, "character") || !digest.MatchString(q.TargetBindingHash) || !digest.MatchString(q.RequestFingerprint) || !domain.ValidPreferenceKey(q.IdempotencyKey) {
		return StoryProfileCommandReceipt{}, ErrInvalid
	}
	r, ok := s.repository.(ports.StoryProfileCommandRepository)
	if !ok {
		return StoryProfileCommandReceipt{}, ErrBlocked
	}
	return r.InspectStoryProfileCommand(ctx, v, q)
}
func (s *Service) ApplyStoryProfileCommand(ctx context.Context, v Scope, c StoryProfileCommand) (StoryProfileCommandReceipt, error) {
	if !s.ready(v) || !typedID(c.OperationID, "operation") || !typedID(c.SceneID, "scene") || !domain.ValidPreferenceKey(c.IdempotencyKey) || c.SessionEpoch == 0 || c.AuthorizationVersion == 0 || c.SubjectExpiresAt.IsZero() {
		return StoryProfileCommandReceipt{}, ErrInvalid
	}
	d, e := domain.DecodeStoryProfileCommand(c.RequestJSON)
	if e != nil {
		return StoryProfileCommandReceipt{}, e
	}
	fp, e := StoryProfileCommandFingerprint(v, c.RequestJSON)
	if e != nil || fp != c.RequestFingerprint {
		return StoryProfileCommandReceipt{}, ErrInvalid
	}
	r, ok := s.repository.(ports.StoryProfileCommandRepository)
	if !ok {
		return StoryProfileCommandReceipt{}, ErrBlocked
	}
	return r.ApplyStoryProfileCommand(ctx, v, c, d)
}
