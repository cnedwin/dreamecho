package postgres

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestQueryBudgetAdmitsExactlyTheConcurrentLimit(t *testing.T) {
	b := &queryBudget{maximum: 31, until: time.Now().Add(time.Hour)}
	var admitted atomic.Int32
	var unexpected atomic.Bool
	var workers sync.WaitGroup
	for range 128 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			err := b.take()
			if err == nil {
				admitted.Add(1)
			} else if !errors.Is(err, ErrQueryBudget) {
				unexpected.Store(true)
			}
		}()
	}
	workers.Wait()
	if admitted.Load() != 31 || b.started.Load() != 31 || unexpected.Load() {
		t.Fatalf("query admissions %d, recorded %d", admitted.Load(), b.started.Load())
	}
}

func TestExpiredQueryBudgetCannotAdmitAnotherQuery(t *testing.T) {
	b := &queryBudget{maximum: 4, until: time.Now().Add(-time.Second)}
	if !errors.Is(b.take(), ErrQueryBudget) || b.started.Load() != 0 {
		t.Fatal("expired budget admitted a query")
	}
}
