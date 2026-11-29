package domain

import (
	"strings"
	"testing"
	"time"
)

func TestCapabilityPollUsesIndependentFrozenSupplierPool(t *testing.T) {
	p, h, now := procurementFixture()
	p.Pool.ReadOnlyPollCallLimit = 2
	p.Pool.ReadOnlyPollUpperBoundMinor = 25
	g := procurementUnknown(h, now.Add(-time.Second))
	g.Execution = "complete"
	g.OutputState = "pending"
	job := CapabilityProviderJob{OperationID: "de_perfop_" + strings.Repeat("0", 26), PlanHash: h, ModelIndex: 0, OriginalProviderCallID: g.ProviderCallID, OriginalRequestHash: g.RequestHash, ProviderJobID: "actual-job-000001", ObservationHash: h, RecordedAt: now.Add(-time.Second), MinIntervalMs: 250}
	d, e := DecideCapabilityPoll(p, h, job, []CapabilityAttemptHistory{g}, nil, now)
	if e != nil || d.Sequence != 1 || d.ReservedSupplierUpperBoundMinor != 125 || d.RetainedUnknownLiabilityMinor != 100 {
		t.Fatalf("poll not independently reserved: %+v %v", d, e)
	}
	poll := CapabilityPollHistory{ProviderCallID: "de_providercall_" + strings.Repeat("0", 25) + "2", DispatchID: "de_dispatch_" + strings.Repeat("0", 25) + "2", ProviderIdempotencyKey: "actual-poll-1", RequestHash: h, OriginalProviderCallID: g.ProviderCallID, ProviderJobID: job.ProviderJobID, Sequence: 1, UpperBoundMinor: 25, Execution: "unknown", ConsumedAt: now}
	d, e = DecideCapabilityPoll(p, h, job, []CapabilityAttemptHistory{g}, []CapabilityPollHistory{poll}, now.Add(time.Second))
	if e != nil || d.Sequence != 2 || d.ReservedSupplierUpperBoundMinor != 150 || d.RetainedUnknownLiabilityMinor != 125 {
		t.Fatalf("unknown poll liability lost: %+v %v", d, e)
	}
	poll.ProviderJobID = "other-job"
	if _, e = DecideCapabilityPoll(p, h, job, []CapabilityAttemptHistory{g}, []CapabilityPollHistory{poll}, now.Add(time.Second)); e == nil {
		t.Fatal("poll migrated to another provider job")
	}
}
func TestCapabilityPollDoesNotTurnUnknownCreationIntoKnownJob(t *testing.T) {
	p, h, now := procurementFixture()
	p.Pool.ReadOnlyPollCallLimit = 2
	p.Pool.ReadOnlyPollUpperBoundMinor = 25
	g := procurementUnknown(h, now.Add(-time.Second))
	job := CapabilityProviderJob{OperationID: "de_perfop_" + strings.Repeat("0", 26), PlanHash: h, OriginalProviderCallID: g.ProviderCallID, OriginalRequestHash: h, ProviderJobID: "invented-job-0001", ObservationHash: h, RecordedAt: now.Add(-time.Second), MinIntervalMs: 250}
	if _, e := DecideCapabilityPoll(p, h, job, []CapabilityAttemptHistory{g}, nil, now); e == nil {
		t.Fatal("unknown create was permitted to invent a job")
	}
}
func TestCapabilityPrimaryWithPaidPollDoesNotRequireBackupConsent(t *testing.T) {
	p, _, _ := procurementFixture()
	p.Models = p.Models[:1]
	p.Pool.ExplicitBackupConsent = false
	p.Pool.NormalCallLimit = 1
	p.Pool.ExtraCallLimit = 0
	p.Pool.ReadOnlyPollCallLimit = 2
	p.Pool.ReadOnlyPollUpperBoundMinor = 25
	p.Pool.MaxUnknownLiabilityMinor = 150
	p.Pool.UpperBoundMinor = 150
	if e := p.Validate(); e != nil {
		t.Fatalf("primary plus paid polling rejected: %v", e)
	}
	p.Pool.ReadOnlyPollUpperBoundMinor = 0
	if p.Validate() == nil {
		t.Fatal("poll defaulted to free without procurement evidence")
	}
}
