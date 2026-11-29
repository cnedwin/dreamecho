package httptransport

import (
	"errors"
	"sync"
)

// AdmissionBudget bounds concurrent JSON handling and reserved raw-body bytes.
// It is process-local and shared by the player, author and operator listeners.
// This is a payload budget, not an assertion about Go's total heap or DB state.
type AdmissionBudget struct {
	mu                 sync.Mutex
	active, maxActive  int
	reserved, maxBytes int64
}

type AdmissionBudgetConfig struct {
	MaxConcurrentRequests int
	MaxBodyBytesReserved  int64
}

func NewAdmissionBudget(c AdmissionBudgetConfig) (*AdmissionBudget, error) {
	if c.MaxConcurrentRequests == 0 {
		c.MaxConcurrentRequests = 64
	}
	if c.MaxBodyBytesReserved == 0 {
		c.MaxBodyBytesReserved = 64 * 1048576
	}
	if c.MaxConcurrentRequests < 1 || c.MaxConcurrentRequests > 256 || c.MaxBodyBytesReserved < 1048576 || c.MaxBodyBytesReserved > 64*1048576 {
		return nil, errors.New("bounded HTTP request/body admission required")
	}
	return &AdmissionBudget{maxActive: c.MaxConcurrentRequests, maxBytes: c.MaxBodyBytesReserved}, nil
}

func (b *AdmissionBudget) enter() (func(), bool) {
	if b == nil {
		return nil, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.active >= b.maxActive {
		return nil, false
	}
	b.active++
	var once sync.Once
	return func() { once.Do(func() { b.mu.Lock(); b.active--; b.mu.Unlock() }) }, true
}

// A known HTTP Content-Length is enforced by net/http; chunked/unknown requests
// reserve their entire route limit. The wire reader still enforces that limit.
func (b *AdmissionBudget) reserveBody(contentLength, routeLimit int64) (func(), bool) {
	if b == nil || routeLimit < 1 || routeLimit > 10*1048576 || contentLength < -1 {
		return nil, false
	}
	need := routeLimit
	if contentLength >= 0 && contentLength < need {
		need = contentLength
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if need > b.maxBytes-b.reserved {
		return nil, false
	}
	b.reserved += need
	var once sync.Once
	return func() { once.Do(func() { b.mu.Lock(); b.reserved -= need; b.mu.Unlock() }) }, true
}
