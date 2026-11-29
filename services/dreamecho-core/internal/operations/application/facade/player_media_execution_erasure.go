package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

func (s *PlayerMediaExecutionService) processStageErasures(ctx context.Context, namespace Scope, limit uint32) error {
	var pending []domain.PlayerMediaStageErasure
	k, e := s.config.WorkerUnitOfWork.Within(ctx, namespace, func(tx context.Context) error {
		var e error
		pending, e = s.config.Store.PendingStageErasures(tx, limit)
		return e
	})
	if e != nil {
		return e
	}
	if k != Committed {
		return ErrPlayerMediaUnknown
	}
	for _, item := range pending {
		var task PlayerMediaTask
		_, e = s.transaction(ctx, s.config.WorkerUnitOfWork, item.Scope, func(tx context.Context) error {
			var e error
			task, e = s.config.Store.ReadTask(tx, item.Scope, item.OperationID)
			return e
		})
		if e != nil {
			continue
		}
		if e = s.config.Assets.EraseStage(ctx, task, item.Record); e != nil {
			continue
		}
		_, e = s.transaction(ctx, s.config.WorkerUnitOfWork, item.Scope, func(tx context.Context) error { return s.config.Store.AcknowledgeStageErasure(tx, task, item.Record) })
		if e != nil {
			continue
		}
	}
	return nil
}
