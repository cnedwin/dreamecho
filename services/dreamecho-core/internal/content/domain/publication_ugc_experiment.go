package domain

import (
	"encoding/json"
	"time"
)

const ApprovedExperimentPolicyV1 = "dreamecho.approved_experiment.public_projection.v1"
const ApprovedExperimentSourceKind = "content_approved_experiment_projection"
const ApprovedExperimentMaxProjectionBytes = 131072

type ApprovedExperimentUnsupported struct{ Feature string }

func (e ApprovedExperimentUnsupported) Error() string {
	return "approved experiment capability not supported: " + e.Feature
}
func (e ApprovedExperimentUnsupported) Unwrap() error { return ErrUnsupportedDraft }

// This is public saved data, not an AUTHOR card or private pack later redacted.
type ApprovedExperimentCharacter struct {
	CharacterID       string `json:"characterId"`
	DisplayName       string `json:"displayName"`
	PublicDescription string `json:"publicDescription"`
}
type ApprovedExperimentScene struct {
	SceneID     string `json:"sceneId"`
	Title       string `json:"title"`
	Description string `json:"description"`
}
type ApprovedExperimentStory struct {
	Background     string               `json:"background"`
	PlayerIdentity string               `json:"playerIdentity"`
	Rules          string               `json:"rules"`
	Opening        PublicWorldOpeningV5 `json:"opening"`
}
type ApprovedExperimentProjection struct {
	SchemaVersion             string                        `json:"schemaVersion"`
	CompilerPolicy            string                        `json:"compilerPolicy"`
	PublicationID             string                        `json:"publicationId"`
	PublicationHash           string                        `json:"publicationHash"`
	PublicationBindingHash    string                        `json:"publicationBindingHash"`
	Title                     string                        `json:"title"`
	Synopsis                  string                        `json:"synopsis"`
	Scene                     ApprovedExperimentScene       `json:"scene"`
	Characters                []ApprovedExperimentCharacter `json:"characters"`
	WorldStory                ApprovedExperimentStory       `json:"worldStory"`
	CompatibilityRequirements json.RawMessage               `json:"compatibilityRequirements"`
}
type ApprovedExperimentPublication struct {
	PublicationID              string                `json:"publicationId"`
	AuthorPrincipalID          string                `json:"authorPrincipalId"`
	PublicationHash            string                `json:"publicationHash"`
	WorldVersionID             string                `json:"worldVersionId"`
	Binding                    PublicationUGCBinding `json:"binding"`
	Preview                    json.RawMessage       `json:"preview"`
	UnsupportedFeatures        []string              `json:"unsupportedFeatures"`
	PrivatePlannerCharacterIDs []string              `json:"privatePlannerCharacterIds,omitempty"`
	ValidUntil                 time.Time             `json:"validUntil"`
}
type ApprovedExperimentCompiled struct {
	ProjectionJSON, CompatibilityJSON []byte
	ProjectionHash, ContentVersion    string
	SceneID                           string
	CharacterIDs                      []string
	CoverageJSON                      json.RawMessage
	CoverageHash                      string
	InitialCharacterIDs               []string
}
type ApprovedExperimentGrant struct {
	SchemaVersion          string    `json:"schemaVersion"`
	GrantID                string    `json:"grantId"`
	ViewerPrincipalID      string    `json:"viewerPrincipalId"`
	AuthorPrincipalID      string    `json:"authorPrincipalId"`
	PublicationID          string    `json:"publicationId"`
	PublicationHash        string    `json:"publicationHash"`
	PublicationBindingHash string    `json:"publicationBindingHash"`
	WorldVersionID         string    `json:"worldVersionId"`
	CompilerPolicy         string    `json:"compilerPolicy"`
	Locale                 string    `json:"locale"`
	ProjectionHash         string    `json:"projectionHash"`
	ContentVersion         string    `json:"contentVersion"`
	CoverageHash           string    `json:"coverageHash,omitempty"`
	CreatedAt              time.Time `json:"createdAt"`
	ExpiresAt              time.Time `json:"expiresAt"`
}
type ApprovedExperimentGrantCommand struct {
	Actor                                                                                         PublicationUGCActor
	OperationID, GrantID, InstanceID, BranchID, AuthorPrincipalID, PublicationID, PublicationHash string
	ValidForSeconds                                                                               uint64
	Compiled                                                                                      ApprovedExperimentCompiled
}
type ApprovedExperimentAdmitted struct {
	Grant          ApprovedExperimentGrant `json:"grant"`
	ProjectionJSON json.RawMessage         `json:"projection"`
	DatabaseNow    time.Time               `json:"databaseNow"`
}
type PublicationRehearsalProbeRequest struct {
	SchemaVersion                 string   `json:"schemaVersion"`
	SubmissionID                  string   `json:"submissionId"`
	ExpectedBindingHash           string   `json:"expectedBindingHash"`
	PrivateRehearsalGrantID       string   `json:"privateRehearsalGrantId,omitempty"`
	PrivateRehearsalGrantIDs      []string `json:"privateRehearsalGrantIds,omitempty"`
	ExpectedPrivateProjectionHash string   `json:"expectedPrivateProjectionHash"`
}
type PublicationRehearsalProbeCommand struct {
	Actor                                                     PublicationUGCActor
	OperationID, ReportID, IdempotencyKey, RequestFingerprint string
	Request                                                   PublicationRehearsalProbeRequest
}
