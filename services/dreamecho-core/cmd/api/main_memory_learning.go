package main

import (
	"context"
	"log"
	"time"

	memoryDB "dreamecho.local/core/internal/memory/adapters/postgres"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/internal/operations/adapters/composition"
	core "dreamecho.local/core/internal/operations/application/facade"
	"github.com/jackc/pgx/v5/pgxpool"
)

func installMemoryLearning(ctx context.Context, execution *core.WorkerService, discovery *pgxpool.Pool, mem *memory.Service) (*composition.MemoryLearningScheduler, error) {
	if mem == nil {
		return nil, core.ErrInvalid
	}
	worker, err := core.NewMemoryLearningWorker(core.MemoryLearningWorkerConfig{ExecutionWorker: execution, Discovery: memoryDB.NewLearningDiscovery(discovery), ProjectExperience: func(tx context.Context, v core.Scope, q memory.LearningJob) (int, bool, error) {
		certificates := q.Command.Experiences
		for _, certificate := range certificates {
			if certificate.TurnID != q.Command.TurnID || certificate.RunID != q.Command.RunID {
				return q.NextExperience, false, core.ErrInconsistent
			}
		}
		result, err := mem.ProjectCommittedExperienceBatch(tx, memory.Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, InstanceID: v.InstanceID, BranchID: v.BranchID}, certificates, q.NextExperience, 4)
		return result.Next, result.CursorComplete, err
	}})
	if err != nil {
		return nil, err
	}
	return composition.NewMemoryLearningScheduler(composition.MemoryLearningSchedulerConfig{Context: ctx, Worker: worker, PollInterval: time.Second, Observe: func(e composition.MemoryLearningSchedulerEvent) {
		if e.FailureCode != "" {
			log.Printf("DreamEcho memory job=%s state=%s knowledge=%s code=%s", e.JobID, e.Disposition, e.Knowledge, e.FailureCode)
		}
	}})
}
