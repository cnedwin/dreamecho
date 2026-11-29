package domain

import (
	"encoding/json"
	"time"
)

// Generated visuals have their own real origin. AUTHOR references deliberately
// have neither a World SourceRef nor a voice/upload identity.
type ImageVideoAssetReference struct {
	Kind           string `json:"kind"`
	AssetID        string `json:"assetId"`
	AssetVersion   uint64 `json:"assetVersion"`
	OwnerScopeHash string `json:"ownerScopeHash"`
	ContentHash    string `json:"contentHash"`
}
type ImageVideoProducedAsset struct {
	Reference            ImageVideoAssetReference
	ProviderCallID       string
	StageJSON            json.RawMessage
	ProbeJSON            json.RawMessage
	CanonicalPayloadJSON json.RawMessage
	ResultSourceJSON     json.RawMessage
	TerminalHash         string
	FundingJSON          json.RawMessage
	CreatedAt            time.Time
}
type ImageVideoFinancialTerminal struct {
	Hash           string
	Funding        json.RawMessage
	ResultSource   json.RawMessage
	ControlVersion uint64
}

type ImageVideoResultExclusion struct {
	Hash                                       string
	ControlVersion, Fence, AuthorityGeneration uint64
	Reason                                     string
}

type ImageVideoAdoptionRequest struct {
	SchemaVersion          string                   `json:"schemaVersion"`
	OperationID            string                   `json:"operationId"`
	Asset                  ImageVideoAssetReference `json:"asset"`
	Target                 json.RawMessage          `json:"target"`
	Slot                   string                   `json:"slot"`
	ExpectedBindingVersion uint64                   `json:"expectedBindingVersion"`
}
type ImageVideoAdoptionReceipt struct {
	SchemaVersion      string                    `json:"schemaVersion"`
	IdempotencyKey     string                    `json:"idempotencyKey"`
	RequestFingerprint string                    `json:"requestFingerprint"`
	BindingID          string                    `json:"bindingId"`
	BindingVersion     uint64                    `json:"bindingVersion"`
	Request            ImageVideoAdoptionRequest `json:"request"`
	ResultSource       json.RawMessage           `json:"resultSource"`
	CreatedAt          time.Time                 `json:"createdAt"`
}

type ImageVideoAdoptionOriginal struct {
	Kind    string                     `json:"kind"`
	Receipt *ImageVideoAdoptionReceipt `json:"receipt,omitempty"`
}
type ImageVideoAdoptionHeadQuery struct {
	SchemaVersion string          `json:"schemaVersion"`
	Target        json.RawMessage `json:"target"`
	Slot          string          `json:"slot"`
}
type ImageVideoAdoptionHead struct {
	SchemaVersion  string `json:"schemaVersion"`
	BindingVersion uint64 `json:"bindingVersion"`
}
