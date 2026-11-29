package domain

import (
	"errors"
	"regexp"
	"time"
)

const UsageAnalyticsPurpose = "operational_analytics"

var ErrUsageBudget = errors.New("bounded operational analytics budget exceeded")

type UsageEventRequest struct {
	SchemaVersion    string    `json:"schemaVersion"`
	EventID          string    `json:"eventId"`
	EventType        string    `json:"eventType"`
	ClientOccurredAt time.Time `json:"clientOccurredAt"`
}

type UsageEventReceipt struct {
	SchemaVersion      string    `json:"schemaVersion"`
	EventID            string    `json:"eventId"`
	EventType          string    `json:"eventType"`
	Purpose            string    `json:"purpose"`
	Trust              string    `json:"trust"`
	RequestFingerprint string    `json:"requestFingerprint"`
	RecordedAt         time.Time `json:"recordedAt"`
	ExpiresAt          time.Time `json:"expiresAt"`
}

type UsageEventCommand struct {
	Request                            UsageEventRequest
	RequestJSON                        []byte
	IdempotencyKey, RequestFingerprint string
	SessionEpoch, AuthorizationVersion uint64
	SubjectExpiresAt                   time.Time
}

var usageEventID = regexp.MustCompile(`^de_usageevent_[0-9a-hjkmnp-tv-z]{26}$`)

func ValidUsageEvent(c UsageEventRequest, now time.Time) bool {
	if c.SchemaVersion != "1" || !usageEventID.MatchString(c.EventID) || c.ClientOccurredAt.IsZero() || now.IsZero() || c.ClientOccurredAt.Before(now.Add(-24*time.Hour)) || c.ClientOccurredAt.After(now.Add(5*time.Minute)) {
		return false
	}
	switch c.EventType {
	case "character_library_opened", "story_library_opened", "mode_picker_opened", "memory_panel_opened", "quote_reviewed", "story_presented", "ugc_editor_opened":
		return true
	}
	return false
}

type UsageReportQuery struct {
	SchemaVersion string    `json:"schemaVersion"`
	From          time.Time `json:"from"`
	To            time.Time `json:"to"`
}

func ValidUsageReport(q UsageReportQuery, now time.Time) bool {
	return q.SchemaVersion == "1" && !q.From.IsZero() && !q.To.IsZero() && q.From.Before(q.To) && q.To.Sub(q.From) <= 31*24*time.Hour && !q.To.After(now.Add(time.Minute)) && !q.From.Before(now.Add(-31*24*time.Hour))
}

type UsageFeatureCount struct {
	EventType       string `json:"eventType"`
	Events          uint64 `json:"events"`
	DistinctPlayers uint64 `json:"distinctPlayers"`
}

type UsageReport struct {
	SchemaVersion           string              `json:"schemaVersion"`
	Purpose                 string              `json:"purpose"`
	From                    time.Time           `json:"from"`
	To                      time.Time           `json:"to"`
	IssuedAt                time.Time           `json:"issuedAt"`
	ExpiresAt               time.Time           `json:"expiresAt"`
	Coverage                string              `json:"coverage"`
	ClientTrust             string              `json:"clientTrust"`
	ClientRetentionStartsAt time.Time           `json:"clientRetentionStartsAt"`
	Features                []UsageFeatureCount `json:"features"`
	Business                struct {
		Accepted           uint64  `json:"accepted"`
		Committed          uint64  `json:"committed"`
		Aborted            uint64  `json:"aborted"`
		Reconciling        uint64  `json:"reconciling"`
		Open               uint64  `json:"open"`
		DistinctPlayers    uint64  `json:"distinctPlayers"`
		P95KnownTerminalMs *uint64 `json:"p95KnownTerminalMs"`
	} `json:"business"`
	// Missing finance/provider reconciliation is explicit, never a guessed zero.
	FinanceAvailability string `json:"financeAvailability"`
}
