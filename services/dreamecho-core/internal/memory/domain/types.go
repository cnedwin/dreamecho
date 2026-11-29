package domain

import (
	"errors"
	"time"
)

var ErrInvalid = errors.New("invalid memory command")
var ErrBlocked = errors.New("memory governance blocks reads or generation")
var ErrNotFound = errors.New("memory object unavailable")
var ErrConflict = errors.New("memory identity conflict")
var ErrBudget = errors.New("context budget cannot hold required projection")

type Scope struct{ TenantID, PrincipalID, Region, InstanceID, BranchID string }
type GovernanceRevision struct {
	ScopeRevision          uint64 `json:"scopeRevision"`
	SourceEpoch            uint64 `json:"sourceEpoch"`
	DeletionEpoch          uint64 `json:"deletionEpoch"`
	SuppressionEpoch       uint64 `json:"suppressionEpoch"`
	PurposeControlRevision uint64 `json:"purposeControlRevision"`
	PermissionRevision     uint64 `json:"permissionRevision"`
}
type Governance struct {
	Revision                        GovernanceRevision
	LearningEnabled                 bool
	SourceSequence, ProfileRevision uint64
	CutoffAt                        time.Time
}
type SourceRef struct {
	SourceID           string             `json:"sourceId"`
	SourceRevision     uint64             `json:"sourceRevision"`
	ContentHash        string             `json:"contentHash"`
	GovernanceRevision GovernanceRevision `json:"governanceRevision"`
}
type SourceManifest struct {
	ManifestHash       string             `json:"manifestHash"`
	Sources            []SourceRef        `json:"sources"`
	GovernanceRevision GovernanceRevision `json:"governanceRevision"`
}
type ManifestRecord struct {
	Manifest                   SourceManifest
	TurnID, RunID, ContextHash string
}
type InputSource struct{ SourceID, Kind, ObserverID, BodyHash, Text, OriginTurnID, OriginRunID string }
type SourceContent struct {
	Ref                    SourceRef
	Kind, ObserverID, Text string
}
type ManifestCommand struct {
	ManifestID, TurnID, RunID, ContextHash string
	Sources                                []SourceRef
	GovernanceRevision                     *GovernanceRevision
}
type Acquisition struct {
	AcquisitionID, SourceID, ObserverID, Kind, ObservationID, Purpose string
	SourceRevision, EventSequence                                     uint64
	AcquiredAt                                                        time.Time
}
type SourceGrant struct {
	GrantID, SourceID, ObserverID, Purpose, Permission string
	SourceRevision, PermissionRevision                 uint64
	ValidUntil                                         time.Time
}
type DisclosureGrant struct {
	GrantID, SourceID, ObserverID, Purpose, AudienceKind, AudienceID string
	SourceRevision                                                   uint64
	ValidUntil                                                       time.Time
}
type EvidenceComponent struct {
	Source        SourceRef `json:"source"`
	Role          string    `json:"role"`
	Text          string    `json:"text"`
	EventSequence uint64    `json:"eventSequence"`
}
type EvidenceComponents struct {
	Claim           EvidenceComponent   `json:"claim"`
	Corrections     []EvidenceComponent `json:"corrections"`
	Negations       []EvidenceComponent `json:"negations"`
	Conditions      []EvidenceComponent `json:"conditions"`
	CounterEvidence []EvidenceComponent `json:"counterEvidence"`
	SubjectBinding  EvidenceComponent   `json:"subjectBinding"`
	TemporalLimits  []EvidenceComponent `json:"temporalLimits"`
}

// Group admission is internal Core evidence, never a model/public permission claim.
type EvidenceGroup struct {
	GroupID, SceneID, ObserverID, Purpose string
	Public                                bool
	Components                            EvidenceComponents
	ValidFrom                             time.Time
	ValidUntil                            *time.Time
}
type WorldPerception struct {
	SceneID                                                              string
	WorldRevision                                                        uint64
	VisibleCharacterIDs, VisibleItemIDs, AllowedActions, ObservationRefs []string
	Sources                                                              []SourceRef
}
type Watermark struct {
	SourceSequence     uint64             `json:"sourceSequence"`
	ProfileRevision    uint64             `json:"profileRevision"`
	GovernanceRevision GovernanceRevision `json:"governanceRevision"`
	CutoffAt           time.Time          `json:"cutoffAt"`
}
type CompileCommand struct {
	PersonaLearningPolicy                                                                                  string
	RelationshipLearningPolicy                                                                             string
	ContextID, RunID, TurnID, SceneID, Role, Projection, ObserverID, Purpose, PolicyVersion, BudgetVersion string
	ParticipantCharacterIDs                                                                                []string
	World                                                                                                  WorldPerception
	MaxBytes                                                                                               int
	FromWatermark                                                                                          *Watermark
}
type CompiledContext struct {
	JSON           []byte
	ContextHash    string
	SourceManifest SourceManifest
	Governance     Governance
	Watermark      Watermark
}
type MemoryRecord struct {
	// Explicit reuse purpose for real command secondary evidence; internal only.
	Purpose                                                                       string `json:"-"`
	MemoryID, Layer, SubjectKind, SubjectID, ObserverID, SourceID, EvidenceStatus string
	SourceRevision                                                                uint64
	Projection                                                                    []byte
	EventTime, ValidFrom                                                          time.Time
	ValidUntil                                                                    *time.Time
	CommitTurnID, CommitRunID                                                     string
}
type StoryProfileFact struct {
	FactID, MemoryID, ObserverID, ViewKind, Facet, Purpose, SourceID, CounterEvidenceMemoryID string
	SourceRevision                                                                            uint64
}
type AccountScope struct{ TenantID, PrincipalID, Region string }
type AccountPreference struct {
	FactID, SourceID, SourceKind, BodyHash, Text, Facet, Purpose, ValueKind, TextValue, EvidenceStatus string
	BooleanValue                                                                                       *bool
	IntegerValue                                                                                       *int64
	ValidUntil                                                                                         *time.Time
}
type AccountFact struct {
	FactID, SourceID, Facet, Purpose, ValueKind, TextValue, EvidenceStatus string
	BooleanValue                                                           *bool
	IntegerValue                                                           *int64
	SourceRevision                                                         uint64
}
type AccountSuppression struct{ SuppressionID, Facet, Purpose, SourceID string }
type AccountCorrection struct {
	SuppressionID, OldSourceID string
	Replacement                AccountPreference
}
