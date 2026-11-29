package httptransport

import (
	"sync"
	"testing"
)

func TestHTTPAdmissionIsSharedAndReleaseIsIdempotent(t *testing.T) {
	b, err := NewAdmissionBudget(AdmissionBudgetConfig{MaxConcurrentRequests: 1})
	if err != nil {
		t.Fatal(err)
	}
	release, ok := b.enter()
	if !ok {
		t.Fatal("first request denied")
	}
	if _, ok = b.enter(); ok {
		t.Fatal("concurrent request bypassed shared limit")
	}
	release()
	release()
	if b.active != 0 {
		t.Fatal("request release decremented twice")
	}
}

func TestHTTPUnknownLengthReservesWholeRouteBudget(t *testing.T) {
	b, _ := NewAdmissionBudget(AdmissionBudgetConfig{MaxBodyBytesReserved: 1048576})
	release, ok := b.reserveBody(-1, 1048576)
	if !ok {
		t.Fatal("first body denied")
	}
	if _, ok = b.reserveBody(1, 1048576); ok {
		t.Fatal("unknown-length body was not reserved")
	}
	release()
	release()
	if b.reserved != 0 {
		t.Fatal("body release decremented twice")
	}
	if _, ok = b.reserveBody(0, 1048576); !ok {
		t.Fatal("bodyless read unnecessarily denied")
	}
}

func TestHTTPBodyReservationsRemainBoundedUnderConcurrentRelease(t *testing.T) {
	b, _ := NewAdmissionBudget(AdmissionBudgetConfig{MaxBodyBytesReserved: 1048576})
	var wait sync.WaitGroup
	for i := 0; i < 64; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			if release, ok := b.reserveBody(65536, 1048576); ok {
				release()
			}
		}()
	}
	wait.Wait()
	if b.reserved != 0 {
		t.Fatal("payload reservation leaked")
	}
}
