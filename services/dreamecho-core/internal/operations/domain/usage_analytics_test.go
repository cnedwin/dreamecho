package domain

import (
	"testing"
	"time"
)

func TestOperationalObservationCannotCarryBusinessSuccessOrAnUnboundedClock(t *testing.T) {
	now := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	r := UsageEventRequest{SchemaVersion: "1", EventID: "de_usageevent_00000000000000000000000001", EventType: "story_presented", ClientOccurredAt: now}
	if !ValidUsageEvent(r, now) {
		t.Fatal("valid client observation rejected")
	}
	for _, event := range []string{"payment_success", "turn_committed", "profile_confirmed", "model_called", "disclosure_granted"} {
		r.EventType = event
		if ValidUsageEvent(r, now) {
			t.Fatalf("client could assert authoritative %s", event)
		}
	}
	r.EventType = "story_presented"
	for _, when := range []time.Time{now.Add(-24*time.Hour - time.Nanosecond), now.Add(5*time.Minute + time.Nanosecond), {}} {
		r.ClientOccurredAt = when
		if ValidUsageEvent(r, now) {
			t.Fatal("unbounded attribution clock admitted", when)
		}
	}
}

func TestOperationalReportHardWindowAndFutureBounds(t *testing.T) {
	now := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	q := UsageReportQuery{SchemaVersion: "1", From: now.Add(-24 * time.Hour), To: now}
	if !ValidUsageReport(q, now) {
		t.Fatal("valid bounded report rejected")
	}
	q.From = now.Add(-32 * 24 * time.Hour)
	if ValidUsageReport(q, now) {
		t.Fatal("unbounded report admitted")
	}
	q.From = now
	q.To = now.Add(time.Minute + time.Nanosecond)
	if ValidUsageReport(q, now) {
		t.Fatal("future report admitted")
	}
	q.To = q.From
	if ValidUsageReport(q, now) {
		t.Fatal("empty report admitted")
	}
}
