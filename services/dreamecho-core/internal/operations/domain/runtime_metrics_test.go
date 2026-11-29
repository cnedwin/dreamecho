package domain

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func metricsForTest(t *testing.T) *RuntimeMetrics {
	t.Helper()
	m, e := NewRuntimeMetrics("sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	if e = m.Register("createTurn", "PLAYER"); e != nil {
		t.Fatal(e)
	}
	return m
}

const metricTestTenant = "de_tenant_00000000000000000000000001"

func TestRuntimeMetricsBoundLabelsAndPartitionByRealScope(t *testing.T) {
	m := metricsForTest(t)
	now := time.Now()
	m.Record(metricTestTenant, "integration", "createTurn", "PLAYER", 201, 128, 5900*time.Microsecond, now)
	m.Record(metricTestTenant, "integration", "attackerURLprincipal123", "PLAYER", 200, 128, time.Millisecond, now)
	m.Record(metricTestTenant, "integration", "createTurn", "OPERATOR", 200, 128, time.Millisecond, now)
	r, e := m.Snapshot(metricTestTenant, "integration", now)
	if e != nil || len(r.Series) != 1 || r.Series[0].Completed != 1 || r.Series[0].WrittenBytes != 128 {
		t.Fatalf("incorrect bounded metric: %+v %v", r, e)
	}
	if r.Series[0].Buckets[0].Count != 0 || r.Series[0].Buckets[1].Count != 1 {
		t.Fatal("5.9ms rounded into <=5ms histogram")
	}
	for _, scope := range [][2]string{{"de_tenant_00000000000000000000000002", "integration"}, {metricTestTenant, "another-region"}} {
		v, e := m.Snapshot(scope[0], scope[1], now)
		if e != nil || v.Availability != "not_observed" || len(v.Series) != 0 {
			t.Fatal("foreign tenant/region metric leaked")
		}
	}
}
func TestRuntimeMetricsCounterPrecisionAndSnapshotDetachment(t *testing.T) {
	m := metricsForTest(t)
	now := time.Now()
	var workers sync.WaitGroup
	for range 128 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			m.Record(metricTestTenant, "integration", "createTurn", "PLAYER", 503, 1, time.Millisecond, now)
		}()
	}
	workers.Wait()
	r, _ := m.Snapshot(metricTestTenant, "integration", now)
	if r.Series[0].Responses5xx != 128 || r.Series[0].Completed != 128 {
		t.Fatal("concurrent response counts lost")
	}
	r.Series[0].Buckets[0].Count = 0
	*r.Series[0].Buckets[0].UpperMilliseconds = 999
	fresh, _ := m.Snapshot(metricTestTenant, "integration", now)
	if fresh.Series[0].Buckets[0].Count != 128 || *fresh.Series[0].Buckets[0].UpperMilliseconds != 5 {
		t.Fatal("snapshot mutated live collector")
	}
	m.mu.Lock()
	m.partitions[metricTestTenant+"\x00integration"].values["createTurn"].bytes = 9007199254740991
	m.mu.Unlock()
	m.Record(metricTestTenant, "integration", "createTurn", "PLAYER", 200, 1, time.Millisecond, now)
	fresh, _ = m.Snapshot(metricTestTenant, "integration", now)
	if !fresh.CountersCapped || fresh.Series[0].WrittenBytes != 9007199254740991 {
		t.Fatal("metric escaped exact integer range")
	}
}
func TestRuntimeMetricsCapacityCannotRejectBusinessOrInventZeroEvidence(t *testing.T) {
	m := metricsForTest(t)
	now := time.Now()
	for i := 1; i <= 64; i++ {
		m.Record(fmt.Sprintf("de_tenant_%026d", i), "integration", "createTurn", "PLAYER", 200, 0, time.Millisecond, now)
	}
	last := fmt.Sprintf("de_tenant_%026d", 65)
	m.Record(last, "integration", "createTurn", "PLAYER", 200, 0, time.Millisecond, now)
	r, e := m.Snapshot(last, "integration", now)
	if e != nil || r.Availability != "not_observed" || len(r.Series) != 0 || len(m.partitions) != 64 {
		t.Fatal("capacity must remain bounded with unavailable observations")
	}
}
