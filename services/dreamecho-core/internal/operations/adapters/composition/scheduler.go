package composition

import (
	"context"
	core "dreamecho.local/core/internal/operations/application/facade"
	"sync"
)

type ScheduledEngine interface {
	Process(context.Context, core.Scope, core.Identity) (core.PhaseResult, error)
}
type ScheduledResult func(core.Scope, core.Identity, core.PhaseResult, error)
type localJob struct {
	ctx      context.Context
	scope    core.Scope
	identity core.Identity
}
type LocalScheduler struct {
	engine  ScheduledEngine
	results ScheduledResult
	queue   chan localJob
	done    chan struct{}
	lock    sync.Mutex
	runs    map[string]bool
	closed  bool
	workers sync.WaitGroup
}

func NewLocalScheduler(engine ScheduledEngine, workers, queued int, onResult ScheduledResult) (*LocalScheduler, error) {
	if engine == nil || workers < 1 || workers > 4 || queued < 1 || queued > 64 {
		return nil, core.ErrInvalid
	}
	s := &LocalScheduler{engine: engine, results: onResult, queue: make(chan localJob, queued), done: make(chan struct{}), runs: map[string]bool{}}
	for n := 0; n < workers; n++ {
		s.workers.Add(1)
		go s.work()
	}
	return s, nil
}
func (s *LocalScheduler) Schedule(ctx context.Context, scope core.Scope, id core.Identity) bool {
	s.lock.Lock()
	defer s.lock.Unlock()
	if s.closed {
		return false
	}
	if s.runs[id.RunID] {
		return true
	}
	job := localJob{context.WithoutCancel(ctx), scope, id}
	select {
	case s.queue <- job:
		s.runs[id.RunID] = true
		return true
	default:
		return false
	}
}
func (s *LocalScheduler) work() {
	defer s.workers.Done()
	for {
		select {
		case <-s.done:
			return
		case job := <-s.queue:
			result, e := s.engine.Process(job.ctx, job.scope, job.identity)
			if s.results != nil {
				s.results(job.scope, job.identity, result, e)
			}
			s.lock.Lock()
			delete(s.runs, job.identity.RunID)
			s.lock.Unlock()
		}
	}
}
func (s *LocalScheduler) Close() {
	s.lock.Lock()
	if !s.closed {
		s.closed = true
		close(s.done)
	}
	s.lock.Unlock()
	s.workers.Wait()
}
