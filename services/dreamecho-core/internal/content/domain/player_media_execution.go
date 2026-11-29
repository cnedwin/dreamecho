package domain

import (
	"encoding/json"
	"strings"
)

// A World delivery is a governed external DAG boundary, not a fabricated saved
// author draft. SQL checks the entire live Memory closure and entry witness.
type PlayerMediaWorldDependency struct {
	InstanceID string `json:"instanceId"`
	BranchID   string `json:"branchId"`
	Source     struct {
		SourceID           string          `json:"sourceId"`
		SourceRevision     uint64          `json:"sourceRevision"`
		ContentHash        string          `json:"contentHash"`
		GovernanceRevision json.RawMessage `json:"governanceRevision"`
	} `json:"source"`
	SourceManifest     json.RawMessage `json:"sourceManifest"`
	SourceRunID        string          `json:"sourceRunId"`
	TurnID             string          `json:"turnId"`
	PlanID             string          `json:"planId"`
	DeliveryHash       string          `json:"deliveryHash"`
	ApprovedCueID      string          `json:"approvedCueId"`
	SpeakerCharacterID string          `json:"speakerCharacterId"`
	TextHash           string          `json:"textHash"`
}

func DecodePlayerMediaWorldDependency(raw json.RawMessage) (PlayerMediaWorldDependency, error) {
	var d PlayerMediaWorldDependency
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if len(raw) < 2 || len(raw) > 262144 || decoder.Decode(&d) != nil || !TypedID(d.InstanceID, "instance") || !TypedID(d.BranchID, "branch") || !TypedID(d.Source.SourceID, "source") || d.Source.SourceRevision < 1 || d.Source.SourceRevision > MaxRevision || !ValidHash(d.Source.ContentHash) || len(d.Source.GovernanceRevision) < 2 || len(d.SourceManifest) < 2 || !TypedID(d.SourceRunID, "run") || !TypedID(d.TurnID, "turn") || !TypedID(d.PlanID, "plan") || !TypedID(d.ApprovedCueID, "cue") || !TypedID(d.SpeakerCharacterID, "character") || !ValidHash(d.DeliveryHash) || d.DeliveryHash != d.Source.ContentHash || !ValidHash(d.TextHash) {
		return d, ErrGenerationSourceInvalid
	}
	return d, nil
}
