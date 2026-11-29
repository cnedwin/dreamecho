package composition

import (
	"context"
	"sync"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
)

type MemoryLearningSchedulerEvent struct {
	JobID, Disposition, FailureCode string
	Knowledge                       core.Knowledge
}
type MemoryLearningSchedulerConfig struct {
	Context      context.Context
	Worker       *core.MemoryLearningWorker
	PollInterval time.Duration
	Observe      func(MemoryLearningSchedulerEvent)
}
type MemoryLearningScheduler struct {
	cancel context.CancelFunc
	group  sync.WaitGroup
}

// Independent bounded background derivation never occupies a player model
// permit, recreates a turn, charges the user, or replays an external dispatch.
func NewMemoryLearningScheduler(c MemoryLearningSchedulerConfig) (*MemoryLearningScheduler, error) {
	if c.Worker == nil {
		return nil, core.ErrInvalid
	}
	if c.Context == nil {
		c.Context = context.Background()
	}
	if c.PollInterval == 0 {
		c.PollInterval = time.Second
	}
	if c.PollInterval < 100*time.Millisecond || c.PollInterval > 10*time.Second {
		return nil, core.ErrInvalid
	}
	ctx, cancel := context.WithCancel(c.Context)
	s := &MemoryLearningScheduler{cancel: cancel}
	s.group.Add(1)
	go func() {
		defer s.group.Done()
		timer := time.NewTimer(0)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			jobs, err := c.Worker.Discover(ctx, 8)
			if err != nil {
				if c.Observe != nil {
					c.Observe(MemoryLearningSchedulerEvent{FailureCode: "DREAMECHO_MEMORY_DISCOVERY_UNAVAILABLE"})
				}
				timer.Reset(c.PollInterval)
				continue
			}
			for _, job := range jobs {
				if ctx.Err() != nil {
					return
				}
				result, err := c.Worker.Process(ctx, job)
				event := MemoryLearningSchedulerEvent{JobID: job.JobID, Disposition: result.Disposition, Knowledge: result.Knowledge}
				if err != nil {
					event.FailureCode = "DREAMECHO_MEMORY_LEARNING_UNAVAILABLE"
				}
				if c.Observe != nil {
					c.Observe(event)
				}
			}
			timer.Reset(c.PollInterval)
		}
	}()
	return s, nil
}

func (s *MemoryLearningScheduler) Close() {
	if s == nil {
		return
	}
	s.cancel()
	s.group.Wait()
}
