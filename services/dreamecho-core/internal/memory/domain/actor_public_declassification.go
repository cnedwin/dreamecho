package domain

import (
	"encoding/json"
	"time"
)

// This is restricted server evidence, never a SourceManifest sent to a model.
// ErasureDependencies are deliberately NOT read or acquisition dependencies.
type ActorPublicDeclassification struct {
	CertificateID, ActorCharacterID, SceneID, PublicSourceID           string
	TurnID, RunID, DispatchID, PrivateContextHash, PrivateManifestHash string
	ReleaseHash, RoleConsentHash, DisclosurePolicyHash                 string
	WorldRevision, Fence, AuthorityGeneration                          uint64
	PublicJSON                                                         json.RawMessage
	PublicIngress                                                      SourceRef
	ErasureDependencies                                                []SourceRef
	ExpiresAt                                                          time.Time
}

type ActorPrivateContextCommand struct {
	Compile     CompileCommand
	ReleaseHash string
}
