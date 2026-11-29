package domain

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

const StoryProfileCommandProtocol = "dreamecho.story_profile.command.v1"

// CommandOperationID is populated only in a Core-loaded snapshot, never model
// candidate JSON. A statement source remains memory: it contributes no World
// turn or independent-interaction count and must not claim an event sequence.
func learningEvidenceOriginAdmitted(b LearningEvidence) bool {
	world := b.CommandOperationID == "" && PreferenceID(b.OriginTurnID, "turn") && PreferenceID(b.OriginRunID, "run")
	statement := PreferenceID(b.CommandOperationID, "operation") && b.Kind == "memory" && b.OriginTurnID == "" && b.OriginRunID == "" && b.EventSequence == 0
	return world || statement
}

type StoryProfileTarget struct {
	MemoryID             string          `json:"memoryId"`
	MemoryRevision       uint64          `json:"memoryRevision"`
	OriginScope          json.RawMessage `json:"originScope"`
	RecordHash           string          `json:"recordHash"`
	PrimarySource        SourceRef       `json:"primarySource"`
	Layer                string          `json:"layer"`
	FactID               string          `json:"factId,omitempty"`
	FactRevision         uint64          `json:"factRevision,omitempty"`
	RelationshipRevision *uint64         `json:"relationshipRevision,omitempty"`
}
type StoryProfileTargetQuery struct {
	SchemaVersion string             `json:"schemaVersion"`
	Protocol      string             `json:"protocol"`
	ObserverID    string             `json:"observerCharacterId"`
	Purpose       string             `json:"purpose"`
	WorldRevision uint64             `json:"expectedWorldRevision"`
	Target        StoryProfileTarget `json:"target"`
}
type StoryProfileCommandRequest struct {
	StoryProfileTargetQuery
	AnnotationRevision uint64 `json:"expectedAnnotationRevision"`
	Action             string `json:"action"`
	Statement          string `json:"statement"`
}
type StoryProfileCommandOriginalQuery struct {
	SchemaVersion      string `json:"schemaVersion"`
	Protocol           string `json:"protocol"`
	ObserverID         string `json:"observerCharacterId"`
	TargetBindingHash  string `json:"targetBindingHash"`
	IdempotencyKey     string `json:"idempotencyKey"`
	RequestFingerprint string `json:"requestFingerprint"`
}
type StoryProfileCommand struct {
	OperationID, IdempotencyKey, RequestFingerprint, SceneID string
	RequestJSON                                              []byte
	SessionEpoch, AuthorizationVersion                       uint64
	SubjectExpiresAt                                         time.Time
}
type StoryProfileCommandReceipt struct {
	SchemaVersion              string                    `json:"schemaVersion"`
	Protocol                   string                    `json:"protocol"`
	OperationID                string                    `json:"operationId"`
	OperationType              string                    `json:"operationType"`
	Scope                      map[string]any            `json:"scope"`
	ObserverID                 string                    `json:"observerCharacterId"`
	TargetBindingHash          string                    `json:"targetBindingHash"`
	Action                     string                    `json:"action"`
	IdempotencyKey             string                    `json:"idempotencyKey"`
	RequestFingerprint         string                    `json:"requestFingerprint"`
	PreviousAnnotationRevision uint64                    `json:"previousAnnotationRevision"`
	AnnotationRevision         uint64                    `json:"annotationRevision"`
	MemoryID                   string                    `json:"memoryId"`
	FactID                     *string                   `json:"factId"`
	ResultKind                 string                    `json:"resultKind"`
	StatementSource            CommittedExperienceSource `json:"statementSource"`
	ObservationID              string                    `json:"observationId"`
	AcquisitionID              string                    `json:"acquisitionId"`
	CreatedAt                  time.Time                 `json:"createdAt"`
}
type StoryProfileCommandPreview struct {
	Target              StoryProfileTarget
	TargetBindingHash   string
	AnnotationRevision  uint64
	Manifest            SourceManifest
	IssuedAt, ExpiresAt time.Time
}

func DecodeStoryProfileCommand(raw []byte) (StoryProfileCommandRequest, error) {
	var c StoryProfileCommandRequest
	if len(raw) == 0 || len(raw) > 16384 || !utf8.Valid(raw) {
		return c, ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil {
		return c, ErrInvalid
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return c, ErrInvalid
	}
	if !ValidStoryProfileTargetQuery(c.StoryProfileTargetQuery) || c.AnnotationRevision >= PreferenceMaxCounter || utf8.RuneCountInString(c.Statement) < 1 || utf8.RuneCountInString(c.Statement) > 320 || strings.TrimSpace(c.Statement) == "" {
		return c, ErrInvalid
	}
	if c.Target.Layer == "l4_semantic" {
		if c.Action != "confirm" && c.Action != "correct" {
			return c, ErrInvalid
		}
	} else if c.Action != "relationship_feedback" {
		return c, ErrInvalid
	}
	return c, nil
}
func ValidStoryProfileTargetQuery(c StoryProfileTargetQuery) bool {
	if c.SchemaVersion != "1" || c.Protocol != StoryProfileCommandProtocol || !PreferenceID(c.ObserverID, "character") || (c.Purpose != "story_generation" && c.Purpose != "character_response") || c.WorldRevision > PreferenceMaxCounter || !PreferenceID(c.Target.MemoryID, "memory") || c.Target.MemoryRevision == 0 || c.Target.MemoryRevision >= PreferenceMaxCounter || !preferenceHash.MatchString(c.Target.RecordHash) || !PreferenceID(c.Target.PrimarySource.SourceID, "source") || c.Target.PrimarySource.SourceRevision == 0 || !preferenceHash.MatchString(c.Target.PrimarySource.ContentHash) {
		return false
	}
	var scope struct {
		TenantID   string `json:"tenantId"`
		InstanceID string `json:"instanceId"`
		BranchID   string `json:"branchId"`
	}
	d := json.NewDecoder(bytes.NewReader(c.Target.OriginScope))
	d.DisallowUnknownFields()
	if d.Decode(&scope) != nil || !PreferenceID(scope.TenantID, "tenant") || !PreferenceID(scope.InstanceID, "instance") || !PreferenceID(scope.BranchID, "branch") {
		return false
	}
	return c.Target.Layer == "l4_semantic" && PreferenceID(c.Target.FactID, "fact") && c.Target.FactRevision > 0 && c.Target.RelationshipRevision == nil || c.Target.Layer == "l5_relationship" && c.Target.FactID == "" && c.Target.FactRevision == 0 && c.Target.RelationshipRevision != nil
}
