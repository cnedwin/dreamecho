package domain

// A quarantine identity binds a real consumed call, not an invented asset or a
// declaration of successful probing. The stage is private until separately
// verified and committed by the actual current source/rights authority.
type ImageVideoStageIdentity struct {
	SchemaVersion     string `json:"schemaVersion"`
	OwnerScopeHash    string `json:"ownerScopeHash"`
	OperationID       string `json:"operationId"`
	ProviderCallID    string `json:"providerCallId"`
	RequestHash       string `json:"requestHash"`
	ConfigurationHash string `json:"configurationHash"`
	InputHash         string `json:"inputHash"`
	SourceHash        string `json:"sourceHash"`
	OutputRightsHash  string `json:"outputRightsHash"`
}
type ImageVideoQuarantineStage struct {
	Identity     ImageVideoStageIdentity `json:"identity"`
	IdentityHash string                  `json:"identityHash"`
	DeclaredMIME string                  `json:"declaredMimeType"`
	Object       StoredObject            `json:"object"`
}

func ValidateImageVideoStageIdentity(v ImageVideoStageIdentity) error {
	if v.SchemaVersion != "2" || !BuiltinVoiceID(v.OperationID, "perfop") || !BuiltinVoiceID(v.ProviderCallID, "providercall") {
		return ErrInvalid
	}
	for _, h := range []string{v.OwnerScopeHash, v.RequestHash, v.ConfigurationHash, v.InputHash, v.SourceHash, v.OutputRightsHash} {
		if !builtinVoiceHash.MatchString(h) {
			return ErrInvalid
		}
	}
	return nil
}
