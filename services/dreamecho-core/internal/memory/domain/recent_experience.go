package domain

const RecentSessionPolicy = "committed_recent_session.v1"
const RecentSessionMaxGroupBytes = 32768
const RecentSessionMaxStatementRunes = 16384

// Recent admission is actual observation/use metadata and a complete L2 group.
// It does not promote L3, infer facts, or depend on long-term learning being on.
type RecentExperienceResult struct {
	ObservationID  string   `json:"observationId"`
	ObserverID     string   `json:"observerId"`
	SourceID       string   `json:"sourceId"`
	Disposition    string   `json:"disposition"` // admitted, whole_group_excluded, held
	Reason         string   `json:"reason"`
	GroupIDs       []string `json:"groupIds"`
	AcquisitionIDs []string `json:"acquisitionIds"`
}
type CommittedExperienceProjectionResult struct {
	ObservationID string                     `json:"observationId"`
	ObserverID    string                     `json:"observerId"`
	Disposition   string                     `json:"disposition"` // complete, whole_group_excluded, held
	Reason        string                     `json:"reason"`
	Result        *CommittedExperienceResult `json:"result,omitempty"`
}

type CommittedExperienceProjectionSummary struct {
	Complete, WholeGroupExcluded, Held, Unprocessed uint64
}
type CommittedExperienceBatchResult struct {
	Next           int
	CursorComplete bool // every certificate has a disposition; not all promoted
	Summary        CommittedExperienceProjectionSummary
}
