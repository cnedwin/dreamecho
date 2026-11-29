package domain

import "encoding/json"

// Staging retains no raw dialogue or provider credentials. Its durable identity
// is bound to the already consumed original call, never a replacement dispatch.
type GeneratedStage struct {
	IdentityHash        string       `json:"identityHash"`
	OperationID         string       `json:"operationId"`
	ProviderCallID      string       `json:"providerCallId"`
	RequestHash         string       `json:"requestHash"`
	ConfigurationHash   string       `json:"configurationHash"`
	InputHash           string       `json:"inputHash"`
	VoiceProvenanceHash string       `json:"voiceProvenanceHash"`
	MIME                string       `json:"mimeType"`
	DurationMs          uint64       `json:"durationMs"`
	Object              StoredObject `json:"object"`
}
type GeneratedCommit struct {
	Scope                  Scope           `json:"scope"`
	OperationID            string          `json:"operationId"`
	TaskID                 string          `json:"taskId"`
	ClaimID                string          `json:"claimId"`
	LeaseEpoch             uint64          `json:"leaseEpoch"`
	Stage                  GeneratedStage  `json:"stage"`
	VoiceGrantID           string          `json:"voiceGrantId"`
	LicensorPrincipalID    string          `json:"licensorPrincipalId"`
	OriginalLicenseID      string          `json:"originalLicenseId"`
	OriginalLicenseVersion string          `json:"originalLicenseVersion"`
	AuthorizationID        string          `json:"authorizationId"`
	AuthorizationRevision  uint64          `json:"authorizationRevision"`
	ManifestID             string          `json:"manifestId"`
	SourceID               string          `json:"sourceId"`
	SourceRevision         uint64          `json:"sourceRevision"`
	SourceManifest         json.RawMessage `json:"sourceManifest"`
	Audience               json.RawMessage `json:"audience"`
	TextHash               string          `json:"textHash"`
}
