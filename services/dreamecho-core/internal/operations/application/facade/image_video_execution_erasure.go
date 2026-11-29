package facade

import (
	"context"
	asset "dreamecho.local/core/internal/asset/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
)

func (s *ImageVideoExecutionService) drainVisualErasures(ctx context.Context, namespace Scope, limit uint32) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// One sweep owns the shared tenant/region cursor. Other worker lanes may
	// continue their jobs; logical erasure checks still gate every result/read.
	if !s.erasureMu.TryLock() {
		return ctx.Err()
	}
	defer s.erasureMu.Unlock()
	key := namespace.TenantID + ":" + namespace.Region
	var scopes []domain.Scope
	k, e := s.config.WorkerUnitOfWork.Within(ctx, namespace, func(tx context.Context) error {
		var e error
		scopes, e = s.config.Store.DiscoverErasureScopes(tx, s.erasureAfter[key], limit)
		return e
	})
	if e != nil {
		return e
	}
	if k != Committed {
		return domain.ErrImageVideoUnknown
	}
	// Advance even when one physical removal fails, so another owner's revoked
	// bytes are not starved. Failed rows remain pending and are revisited.
	var first error
	for _, scope := range scopes {
		if e = s.ErasePending(ctx, scope, limit); e != nil && first == nil {
			first = e
		}
		s.erasureAfter[key] = scope.PrincipalID
	}
	if len(scopes) < int(limit) {
		s.erasureAfter[key] = ""
	}
	return first
}

// Scope comes from the actual assigned-worker discovery adapter, never a
// caller-supplied cross-account selector. Failed physical removal stays pending.
func (s *ImageVideoExecutionService) ErasePending(ctx context.Context, scope domain.Scope, limit uint32) error {
	if e := s.ready(); e != nil {
		return e
	}
	var pending []domain.ImageVideoStageIntent
	_, e := s.transaction(ctx, s.config.WorkerUnitOfWork, scope, func(tx context.Context) error {
		var e error
		pending, e = s.config.Store.PendingStageErasures(tx, scope, limit)
		return e
	})
	if e != nil {
		return e
	}
	for _, intent := range pending {
		var id asset.ImageVideoStageIdentity
		if json.Unmarshal(intent.Identity, &id) != nil {
			return domain.ErrImageVideoConflict
		}
		if e = s.config.Stages.Erase(ctx, id); e != nil {
			return e
		}
		hash, e := asset.ImageVideoIdentityHash(id)
		if e != nil {
			return e
		}
		ack := mustPolicyJSON(map[string]any{"schemaVersion": "2", "kind": "physical_visual_erasure", "identity": id, "identityHash": hash, "permanentTombstone": true, "objectAbsent": true, "journalAbsent": true})
		if _, e = s.transaction(ctx, s.config.WorkerUnitOfWork, scope, func(tx context.Context) error { return s.config.Store.RecordStageErasure(tx, scope, intent, ack) }); e != nil {
			return e
		}
	}
	return nil
}
