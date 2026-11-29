package domain

import (
	"errors"
	"regexp"
	"sort"
	"sync"
	"time"
)

// Runtime metrics contain no player identifiers, URLs, query strings, prompts,
// text, tokens, request IDs, provider keys, or business/financial conclusions.
type RuntimeMetricBucket struct {
	UpperMilliseconds *uint64 `json:"upperMilliseconds"`
	Count             uint64  `json:"count"`
}
type RuntimeMetricSeries struct {
	OperationID          string                `json:"operationId"`
	Role                 string                `json:"role"`
	Completed            uint64                `json:"completed"`
	Responses2xx         uint64                `json:"responses2xx"`
	Responses3xx         uint64                `json:"responses3xx"`
	Responses4xx         uint64                `json:"responses4xx"`
	Responses5xx         uint64                `json:"responses5xx"`
	WrittenBytes         uint64                `json:"writtenBytes"`
	DurationMilliseconds uint64                `json:"durationMilliseconds"`
	Buckets              []RuntimeMetricBucket `json:"buckets"`
}
type RuntimeMetricSnapshot struct {
	SchemaVersion  string                `json:"schemaVersion"`
	Kind           string                `json:"kind"`
	Coverage       string                `json:"coverage"`
	InstanceID     string                `json:"instanceId"`
	TenantID       string                `json:"tenantId"`
	Region         string                `json:"region"`
	StartedAt      time.Time             `json:"startedAt"`
	IssuedAt       time.Time             `json:"issuedAt"`
	ExpiresAt      time.Time             `json:"expiresAt"`
	Availability   string                `json:"availability"`
	CountersCapped bool                  `json:"countersCapped"`
	Series         []RuntimeMetricSeries `json:"series"`
}
type metricValues struct {
	completed, classes2, classes3, classes4, classes5, bytes, duration uint64
	buckets                                                            [8]uint64
}
type metricPartition struct {
	started time.Time
	capped  bool
	values  map[string]*metricValues
}
type RuntimeMetrics struct {
	mu         sync.Mutex
	instanceID string
	started    time.Time
	registry   map[string]string
	partitions map[string]*metricPartition
}

var metricOperationPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,127}$`)
var metricHashPattern = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
var metricTenantPattern = regexp.MustCompile(`^de_tenant_[0-9a-hjkmnp-tv-z]{26}$`)
var metricRegionPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)
var metricBounds = [...]uint64{5, 25, 100, 250, 1000, 5000, 30000}

func NewRuntimeMetrics(instanceID string, now time.Time) (*RuntimeMetrics, error) {
	if !metricHashPattern.MatchString(instanceID) || now.IsZero() {
		return nil, errors.New("invalid runtime metric instance")
	}
	return &RuntimeMetrics{instanceID: instanceID, started: now.UTC(), registry: map[string]string{}, partitions: map[string]*metricPartition{}}, nil
}

// Register admits only canonical fixed operation IDs. A URL or user-provided
// label can never create a metric dimension. Registry capacity fails at boot.
func (m *RuntimeMetrics) Register(operationID, role string) error {
	if m == nil || !metricOperationPattern.MatchString(operationID) || (role != "PLAYER" && role != "AUTHOR" && role != "OPERATOR") {
		return errors.New("invalid metric route")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if prior, ok := m.registry[operationID]; ok {
		if prior != role {
			return errors.New("conflicting metric route")
		}
		return nil
	}
	if len(m.registry) >= 512 {
		return errors.New("metric route capacity exceeded")
	}
	m.registry[operationID] = role
	return nil
}
func metricAdd(target *uint64, value uint64, p *metricPartition) {
	if 9007199254740991-*target < value {
		*target = 9007199254740991
		p.capped = true
	} else {
		*target += value
	}
}

// Record receives scope only after the real transport authentication succeeds.
// A saturated metric partition never rejects or retries the business request.
func (m *RuntimeMetrics) Record(tenant, region, operationID, role string, status int, written uint64, elapsed time.Duration, now time.Time) {
	if m == nil || !metricTenantPattern.MatchString(tenant) || !metricRegionPattern.MatchString(region) || status < 200 || status > 599 || elapsed < 0 || now.IsZero() {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.registry[operationID] != role {
		return
	}
	key := tenant + "\x00" + region
	p := m.partitions[key]
	if p == nil {
		if len(m.partitions) >= 64 {
			return
		}
		p = &metricPartition{started: now.UTC(), values: map[string]*metricValues{}}
		m.partitions[key] = p
	}
	v := p.values[operationID]
	if v == nil {
		v = &metricValues{}
		p.values[operationID] = v
	}
	metricAdd(&v.completed, 1, p)
	metricAdd(&v.bytes, written, p)
	switch status / 100 {
	case 2:
		metricAdd(&v.classes2, 1, p)
	case 3:
		metricAdd(&v.classes3, 1, p)
	case 4:
		metricAdd(&v.classes4, 1, p)
	case 5:
		metricAdd(&v.classes5, 1, p)
	}
	ms := uint64(elapsed / time.Millisecond)
	metricAdd(&v.duration, ms, p)
	for i, bound := range metricBounds {
		if elapsed <= time.Duration(bound)*time.Millisecond {
			metricAdd(&v.buckets[i], 1, p)
		}
	}
	metricAdd(&v.buckets[7], 1, p)
}
func metricDecimal(n uint64) uint64 { return n }
func (m *RuntimeMetrics) Snapshot(tenant, region string, now time.Time) (RuntimeMetricSnapshot, error) {
	if m == nil || !metricTenantPattern.MatchString(tenant) || !metricRegionPattern.MatchString(region) || now.IsZero() {
		return RuntimeMetricSnapshot{}, errors.New("metric snapshot unavailable")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := RuntimeMetricSnapshot{SchemaVersion: "1", Kind: "runtime_metrics", Coverage: "authenticated_canonical_json_http_single_process", InstanceID: m.instanceID, TenantID: tenant, Region: region, StartedAt: m.started, IssuedAt: now.UTC(), ExpiresAt: now.UTC().Add(15 * time.Second), Availability: "not_observed", Series: []RuntimeMetricSeries{}}
	p := m.partitions[tenant+"\x00"+region]
	if p == nil {
		return out, nil
	}
	out.StartedAt = p.started
	out.Availability = "observed"
	out.CountersCapped = p.capped
	for id, v := range p.values {
		row := RuntimeMetricSeries{OperationID: id, Role: m.registry[id], Completed: metricDecimal(v.completed), Responses2xx: metricDecimal(v.classes2), Responses3xx: metricDecimal(v.classes3), Responses4xx: metricDecimal(v.classes4), Responses5xx: metricDecimal(v.classes5), WrittenBytes: metricDecimal(v.bytes), DurationMilliseconds: metricDecimal(v.duration), Buckets: []RuntimeMetricBucket{}}
		for i, count := range v.buckets {
			var bound *uint64
			if i < len(metricBounds) {
				n := metricBounds[i]
				bound = &n
			}
			row.Buckets = append(row.Buckets, RuntimeMetricBucket{bound, metricDecimal(count)})
		}
		out.Series = append(out.Series, row)
	}
	sort.Slice(out.Series, func(i, j int) bool { return out.Series[i].OperationID < out.Series[j].OperationID })
	return out, nil
}
