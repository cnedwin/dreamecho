package facade

import (
	"context"

	"dreamecho.local/core/internal/operations/domain"
)

type providerBuiltinVoiceErasures interface {
	PendingBuiltinVoiceErasures(context.Context, uint32) ([]domain.ProviderBuiltinVoiceErasure, error)
	CheckBuiltinVoiceErasure(context.Context, Scope, string) error
	AcknowledgeBuiltinVoiceErasure(context.Context, Scope, string, string) error
}
type providerBuiltinPotentialEraser interface {
	ErasePotentialBuiltinStage(context.Context, PlayerMediaTask) (string, error)
}

// Release persists a tombstone even when dispatch consumed but the provider has
// not returned any bytes. Later Stage attempts cannot resurrect the same call.
func (a *PlayerMediaAssetBridge) ErasePotentialBuiltinStage(ctx context.Context, t PlayerMediaTask) (string, error) {
	if a == nil || a.Service == nil || !t.HasConsumed {
		return "", ErrPlayerMediaInvalid
	}
	g, e := mediaStageIdentity(t)
	if e != nil {
		return "", e
	}
	g.Object.ObjectVersionID = "media_" + g.IdentityHash[7:]
	if e = a.Service.Release(ctx, g); e != nil {
		return "", e
	}
	return g.IdentityHash, nil
}

func (s *PlayerMediaExecutionService) processBuiltinVoiceErasures(ctx context.Context, namespace Scope, limit uint32) error {
	store, ok := s.config.Store.(providerBuiltinVoiceErasures)
	if !ok {
		return nil
	}
	eraser, ok := s.config.Assets.(providerBuiltinPotentialEraser)
	if !ok {
		return ErrPlayerMediaUnavailable
	}
	var targets []domain.ProviderBuiltinVoiceErasure
	_, e := s.transaction(ctx, s.config.WorkerUnitOfWork, namespace, func(tx context.Context) error {
		var e error
		targets, e = store.PendingBuiltinVoiceErasures(tx, limit)
		return e
	})
	if e != nil {
		return e
	}
	for _, target := range targets {
		var task PlayerMediaTask
		_, e = s.transaction(ctx, s.config.WorkerUnitOfWork, target.Scope, func(tx context.Context) error {
			if e := store.CheckBuiltinVoiceErasure(tx, target.Scope, target.OperationID); e != nil {
				return e
			}
			var e error
			task, e = s.config.Store.ReadTask(tx, target.Scope, target.OperationID)
			return e
		})
		if e != nil {
			continue
		}
		var digest string
		if task.HasConsumed {
			// The scope and irreversible erase intent were independently checked
			// above. The physical tombstone is idempotent; COMMIT-unknown ack is
			// left pending and can be read/reconciled without another provider call.
			digest, e = eraser.ErasePotentialBuiltinStage(ctx, task)
			if e != nil {
				continue
			}
		}
		_, _ = s.transaction(ctx, s.config.WorkerUnitOfWork, target.Scope, func(tx context.Context) error {
			return store.AcknowledgeBuiltinVoiceErasure(tx, target.Scope, target.OperationID, digest)
		})
		if e = ctx.Err(); e != nil {
			return e
		}
	}
	return nil
}
