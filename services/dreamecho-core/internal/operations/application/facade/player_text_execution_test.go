package facade

import (
	"testing"
	"time"
)

func TestPlayerTextWholeActorPlanMustFitOriginalDeadline(t *testing.T) {
	now := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name                        string
		actors                      int
		timeout, reserve, remaining time.Duration
		want                        bool
	}{
		{"single authoritative actor", 1, 20 * time.Second, 5 * time.Second, 30 * time.Second, true},
		{"two actors complete plan", 2, 20 * time.Second, 5 * time.Second, 45 * time.Second, true},
		{"three actors complete plan", 3, 90 * time.Second, 10 * time.Second, 5 * time.Minute, true},
		{"three single calls fit but total cannot", 3, 120 * time.Second, 10 * time.Second, 5 * time.Minute, false},
		{"reserve cannot be borrowed", 2, 20 * time.Second, 6 * time.Second, 45 * time.Second, false},
		{"deadline already reached", 1, time.Second, time.Second, 0, false},
		{"no actor", 0, time.Second, time.Second, time.Minute, false},
		{"too many actors", 4, time.Second, time.Second, time.Minute, false},
		{"no configured reserve", 1, time.Second, 0, time.Minute, false},
		{"overflow cannot create time", 3, time.Duration(1<<63 - 1), time.Second, time.Minute, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := playerTextPlanWindow(now, now.Add(test.remaining), test.actors, test.timeout, test.reserve)
			if (got == nil) != test.want {
				t.Fatalf("whole frozen plan window: %v", got)
			}
		})
	}
}
