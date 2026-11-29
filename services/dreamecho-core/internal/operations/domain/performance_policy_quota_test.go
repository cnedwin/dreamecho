package domain

import (
	"testing"
	"time"
)

func TestPerformanceQuotaSeparatesHardCapsAndFreeAllowances(t *testing.T) {
	base := PerformanceQuotaPolicyV1{Key: "quota", Capability: PerformanceChatText, Scope: "account_capability"}
	cases := []struct {
		name                                   string
		hardDay, hardMonth, freeDay, freeMonth *uint64
		usage                                  PerformanceQuotaUsage
		allowed, free                          bool
	}{
		{"all null means paid allowed", nil, nil, nil, nil, PerformanceQuotaUsage{}, true, false},
		{"zero hard day disables", performanceNumber(0), nil, performanceNumber(9), nil, PerformanceQuotaUsage{}, false, false},
		{"zero hard month disables", nil, performanceNumber(0), nil, nil, PerformanceQuotaUsage{}, false, false},
		{"free zero is not free", nil, nil, performanceNumber(0), nil, PerformanceQuotaUsage{}, true, false},
		{"both free windows need balance", nil, nil, performanceNumber(1), performanceNumber(1), PerformanceQuotaUsage{MonthlyFreeUsed: 1}, true, false},
		{"free allowance available", performanceNumber(2), performanceNumber(4), performanceNumber(1), performanceNumber(1), PerformanceQuotaUsage{}, true, true},
		{"reservation counts against hard", performanceNumber(1), nil, nil, nil, PerformanceQuotaUsage{DailyReserved: 1}, false, false},
		{"reservation counts against free", nil, nil, performanceNumber(1), nil, PerformanceQuotaUsage{DailyFreeReserved: 1}, true, false},
		{"lower new limit never resets existing use", performanceNumber(2), nil, nil, nil, PerformanceQuotaUsage{DailyUsed: 3}, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := base
			q.DailyHardLimit = tc.hardDay
			q.MonthlyHardLimit = tc.hardMonth
			q.DailyFreeLimit = tc.freeDay
			q.MonthlyFreeLimit = tc.freeMonth
			got, e := EvaluatePerformanceQuota(q, tc.usage)
			if e != nil || got.Allowed != tc.allowed || got.Free != tc.free {
				t.Fatalf("got %+v %v", got, e)
			}
		})
	}
}

func TestPerformanceQuotaWindowsUseActualUTCDayAndCalendarMonth(t *testing.T) {
	offset := time.FixedZone("caller +08", 8*3600)
	now := time.Date(2028, 3, 1, 0, 15, 0, 0, offset)
	w := PerformanceQuotaWindows(now)
	if w.Day.Key != "2028-02-29" || w.Month.Key != "2028-02" || !w.Day.End.Equal(time.Date(2028, 3, 1, 0, 0, 0, 0, time.UTC)) || !w.Month.Start.Equal(time.Date(2028, 2, 1, 0, 0, 0, 0, time.UTC)) || !w.Month.End.Equal(time.Date(2028, 3, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("not UTC calendar windows: %+v", w)
	}
	after := PerformanceQuotaWindows(w.Day.End)
	if after.Day.Key != "2028-03-01" || after.Month.Key != "2028-03" {
		t.Fatalf("boundary did not advance: %+v", after)
	}
}
