package domain

import "encoding/json"

const MaxGenerationAdoptionRequestBytes = 1048576

// A target is an explicit CAS, not permission or a generated result reference.
type GenerationAdoptionTarget struct {
	Kind             string `json:"kind"`
	CharacterAssetID string `json:"characterAssetId,omitempty"`
	PackageID        string `json:"packageId,omitempty"`
	DraftID          string `json:"draftId,omitempty"`
	Revision         uint64 `json:"revision"`
	ContentHash      string `json:"contentHash"`
	ETag             string `json:"etag"`
	Locale           string `json:"locale,omitempty"`
}

func (t GenerationAdoptionTarget) Validate() error {
	if t.Revision < 1 || t.Revision > MaxRevision || !ValidHash(t.ContentHash) {
		return ErrInvalid
	}
	switch t.Kind {
	case "character_asset":
		if !TypedID(t.CharacterAssetID, "characterasset") || t.PackageID != "" || t.DraftID != "" || t.Locale != "" || !ValidCharacterETag(t.ETag) {
			return ErrInvalid
		}
	case "world_draft":
		if t.CharacterAssetID != "" || !TypedID(t.PackageID, "package") || !TypedID(t.DraftID, "draft") || len(t.Locale) > 35 || !locale.MatchString(t.Locale) || !ValidDraftETag(t.ETag) {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}

type GenerationAdoptionSourceQuery struct {
	OwnerScopeHash       string `json:"ownerScopeHash"`
	OperationID          string `json:"operationId"`
	AdmissionContentHash string `json:"admissionContentHash"`
	TerminalContentHash  string `json:"terminalContentHash"`
	ResultID             string `json:"resultId"`
	ResultContentHash    string `json:"resultContentHash"`
}

func (q GenerationAdoptionSourceQuery) Validate() error {
	if !ValidHash(q.OwnerScopeHash) || !TypedID(q.OperationID, "perfop") || !ValidHash(q.AdmissionContentHash) || !ValidHash(q.TerminalContentHash) || !TypedID(q.ResultID, "perfresult") || !ValidHash(q.ResultContentHash) {
		return ErrInvalid
	}
	return nil
}

type GenerationAdoptionRequest struct {
	OwnerScopeHash string                        `json:"ownerScopeHash"`
	Source         GenerationAdoptionSourceQuery `json:"source"`
	Target         GenerationAdoptionTarget      `json:"target"`
	Field          string                        `json:"field"`
	Definition     json.RawMessage               `json:"definition"`
}

func (r GenerationAdoptionRequest) Validate() error {
	if !ValidHash(r.OwnerScopeHash) || r.Source.Validate() != nil || r.OwnerScopeHash != r.Source.OwnerScopeHash || r.Target.Validate() != nil || len(r.Definition) < 2 || len(r.Definition) > MaxCanonicalDefinitionBytes {
		return ErrInvalid
	}
	if r.Target.Kind == "world_draft" {
		if r.Field != "synopsis" {
			return ErrInvalid
		}
	} else if r.Field != "publicDescription" && r.Field != "tags" {
		return ErrInvalid
	}
	return nil
}

type GenerationAdoptionOriginalQuery struct {
	OwnerScopeHash     string `json:"ownerScopeHash"`
	IdempotencyKey     string `json:"idempotencyKey"`
	RequestFingerprint string `json:"requestFingerprint"`
}
type GenerationAdoptionReceipt struct {
	OperationID        string                        `json:"operationId"`
	OwnerScopeHash     string                        `json:"ownerScopeHash"`
	IdempotencyKey     string                        `json:"idempotencyKey"`
	RequestFingerprint string                        `json:"requestFingerprint"`
	Source             GenerationAdoptionSourceQuery `json:"source"`
	ResultSource       GenerationSourceReference     `json:"resultSource"`
	Field              string                        `json:"field"`
	Previous           GenerationAdoptionTarget      `json:"previous"`
	Metadata           GenerationAdoptionTarget      `json:"metadata"`
	DefinitionHash     string                        `json:"definitionHash"`
	CreatedAt          string                        `json:"createdAt"`
}
type StoredGenerationAdoption struct {
	Receipt              GenerationAdoptionReceipt
	CanonicalReceiptJSON []byte
	Replayed             bool
}
type GenerationAdoptionCommand struct {
	Actor                                           GenerationSourceActor
	OperationID, IdempotencyKey, RequestFingerprint string
	Request                                         GenerationAdoptionRequest
	// This reference must come from the actual governed terminal, never the client.
	ResultSource GenerationSourceReference
}
type PreparedGenerationAdoption struct {
	Command                 GenerationAdoptionCommand
	CanonicalDefinitionJSON []byte
	DefinitionHash          string
}
