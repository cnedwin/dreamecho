package domain

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

const PlayerMemoryControlOperation = "memory.control.v1"

type PlayerMemorySourceQuery struct {
	SchemaVersion string    `json:"schemaVersion"`
	ObserverID    string    `json:"observerCharacterId"`
	Source        SourceRef `json:"source"`
}
type PlayerMemorySourceResult struct {
	Kind           string          `json:"kind"`
	MemoryID       string          `json:"memoryId"`
	ObserverID     string          `json:"observerCharacterId"`
	MemoryRevision uint64          `json:"memoryRevision,omitempty"`
	Source         *SourceRef      `json:"source,omitempty"`
	PrimarySource  *SourceRef      `json:"primarySource,omitempty"`
	SourceKind     string          `json:"sourceKind,omitempty"`
	Purpose        string          `json:"purpose,omitempty"`
	Text           string          `json:"text,omitempty"`
	Manifest       *SourceManifest `json:"sourceManifest,omitempty"`
	Reason         string          `json:"reason,omitempty"`
	IssuedAt       *time.Time      `json:"issuedAt,omitempty"`
	ExpiresAt      *time.Time      `json:"expiresAt,omitempty"`
}
type PlayerMemoryCorrection struct {
	MemoryID         string `json:"memoryId"`
	ExpectedRevision uint64 `json:"expectedRevision"`
	Correction       string `json:"correction"`
	Reason           string `json:"reason"`
}
type PlayerMemoryErasure struct {
	Selection struct {
		Kind      string   `json:"kind"`
		SourceIDs []string `json:"sourceIds"`
	} `json:"selection"`
	IncludeDerivedAssets bool `json:"includeDerivedAssets"`
}
type PlayerMemoryControlRequest struct {
	SchemaVersion    string                  `json:"schemaVersion"`
	ObserverID       string                  `json:"observerCharacterId"`
	Purpose          string                  `json:"purpose"`
	Kind             string                  `json:"kind"`
	Correction       *PlayerMemoryCorrection `json:"correction,omitempty"`
	ExpectedRevision uint64                  `json:"expectedRevision,omitempty"`
	Erasure          *PlayerMemoryErasure    `json:"erasure,omitempty"`
}

func (c PlayerMemoryControlRequest) Revision() uint64 {
	if c.Correction != nil {
		return c.Correction.ExpectedRevision
	}
	return c.ExpectedRevision
}
func DecodePlayerMemoryControl(raw []byte, memoryID string) (PlayerMemoryControlRequest, error) {
	var c PlayerMemoryControlRequest
	if len(raw) == 0 || len(raw) > 65536 || !utf8.Valid(raw) {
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
	if c.SchemaVersion != "1" || !PreferenceID(memoryID, "memory") || !PreferenceID(c.ObserverID, "character") || (c.Purpose != "story_generation" && c.Purpose != "character_response") || c.Revision() == 0 || c.Revision() >= PreferenceMaxCounter {
		return c, ErrInvalid
	}
	if c.Kind == "correct" {
		if c.Correction == nil || c.Erasure != nil || c.ExpectedRevision != 0 || c.Correction.MemoryID != memoryID || utf8.RuneCountInString(c.Correction.Correction) < 1 || utf8.RuneCountInString(c.Correction.Correction) > 4096 || strings.TrimSpace(c.Correction.Correction) == "" {
			return c, ErrInvalid
		}
		switch c.Correction.Reason {
		case "inaccurate", "outdated", "wrong_subject", "wrong_scope":
		default:
			return c, ErrInvalid
		}
	} else if c.Kind == "forget" {
		if c.Correction != nil || c.Erasure == nil || !c.Erasure.IncludeDerivedAssets || c.Erasure.Selection.Kind != "sources" || len(c.Erasure.Selection.SourceIDs) != 1 || !PreferenceID(c.Erasure.Selection.SourceIDs[0], "source") {
			return c, ErrInvalid
		}
	} else {
		return c, ErrInvalid
	}
	return c, nil
}

type PlayerMemoryControlCommand struct {
	MemoryID, OperationID, IdempotencyKey, RequestFingerprint string
	RequestJSON                                               []byte
	SessionEpoch, AuthorizationVersion                        uint64
	SubjectExpiresAt                                          time.Time
}
type PlayerMemoryControlReceipt struct {
	SchemaVersion       string                     `json:"schemaVersion"`
	OperationID         string                     `json:"operationId"`
	OperationType       string                     `json:"operationType"`
	InstanceID          string                     `json:"instanceId"`
	BranchID            string                     `json:"branchId"`
	MemoryID            string                     `json:"memoryId"`
	ObserverID          string                     `json:"observerCharacterId"`
	Kind                string                     `json:"kind"`
	IdempotencyKey      string                     `json:"idempotencyKey"`
	RequestFingerprint  string                     `json:"requestFingerprint"`
	PreviousRevision    uint64                     `json:"previousRevision"`
	Revision            uint64                     `json:"revision"`
	ReplacementMemoryID *string                    `json:"replacementMemoryId"`
	CorrectionSource    *CommittedExperienceSource `json:"correctionSource"`
	ErasedSourceID      *string                    `json:"erasedSourceId"`
	CreatedAt           time.Time                  `json:"createdAt"`
}
type PlayerMemoryControlOriginalQuery struct {
	SchemaVersion      string `json:"schemaVersion"`
	ObserverID         string `json:"observerCharacterId"`
	IdempotencyKey     string `json:"idempotencyKey"`
	RequestFingerprint string `json:"requestFingerprint"`
}
