package domain

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"time"
)

// A real World stage identity. No performance operation or deployment identity
// can be substituted for its independently registered runtime authorization.
type ActorPrivateResolutionBinding struct {
	ScopeHash                    string    `json:"scopeHash"`
	InstanceID                   string    `json:"instanceId"`
	BranchID                     string    `json:"branchId"`
	TurnID                       string    `json:"turnId"`
	RunID                        string    `json:"runId"`
	ActorCharacterID             string    `json:"actorCharacterId"`
	Stage                        string    `json:"stage"`
	DispatchID                   string    `json:"dispatchId"`
	ProviderCallID               string    `json:"providerCallId"`
	RequestHash                  string    `json:"requestHash"`
	ProviderIdentity             string    `json:"providerIdentity"`
	ProviderIdempotencyKey       string    `json:"providerIdempotencyKey"`
	RuntimeAuthorizationID       string    `json:"runtimeAuthorizationId"`
	RuntimeAuthorizationRevision uint64    `json:"runtimeAuthorizationRevision"`
	PhysicalBindingHash          string    `json:"physicalBindingHash"`
	Fence                        uint64    `json:"fence"`
	AuthorityGeneration          uint64    `json:"authorityGeneration"`
	ConsumedAt                   time.Time `json:"consumedAt"`
}
type ActorPrivateResolutionEvidence struct {
	SchemaVersion string                        `json:"schemaVersion"`
	Kind          string                        `json:"kind"`
	Audience      string                        `json:"audience"`
	Issuer        string                        `json:"issuer"`
	KeyID         string                        `json:"keyId"`
	Binding       ActorPrivateResolutionBinding `json:"binding"`
	Outcome       string                        `json:"outcome"`
	NoExecution   bool                          `json:"noExecution"`
	NoOutput      bool                          `json:"noOutput"`
	IssuedAt      time.Time                     `json:"issuedAt"`
	ExpiresAt     time.Time                     `json:"expiresAt"`
}
type ActorPrivateResolutionEnvelope struct {
	SchemaVersion string                         `json:"schemaVersion"`
	Evidence      ActorPrivateResolutionEvidence `json:"evidence"`
	Signature     string                         `json:"signature"`
}
type ActorPrivateResolutionLookup struct {
	Scope     Scope
	Authority CapabilityExecutionResolutionAuthority
	Binding   ActorPrivateResolutionBinding
}

// Only this verifier can construct a usable receipt. A Runtime response, elapsed
// timeout, deletion or invoice is never an exclusion proof or financial credit.
type VerifiedActorPrivateResolution struct {
	raw       []byte
	evidence  ActorPrivateResolutionEvidence
	authority CapabilityExecutionResolutionAuthority
}

func (v VerifiedActorPrivateResolution) Envelope() []byte                         { return bytes.Clone(v.raw) }
func (v VerifiedActorPrivateResolution) Evidence() ActorPrivateResolutionEvidence { return v.evidence }
func (v VerifiedActorPrivateResolution) Hash() string                             { return PerformancePolicyRawHash(v.raw) }
func (v VerifiedActorPrivateResolution) AuthorityID() string                      { return v.authority.AuthorityID }
func (v VerifiedActorPrivateResolution) AuthorityRevision() uint64                { return v.authority.Revision }
func (v VerifiedActorPrivateResolution) ConfigurationHash() string {
	return v.authority.ConfigurationHash
}
func VerifyActorPrivateResolution(v CapabilityExecutionResolutionValidator, canonicalize ResolutionCanonicalizer, raw []byte, a CapabilityExecutionResolutionAuthority, b ActorPrivateResolutionBinding, now time.Time) (VerifiedActorPrivateResolution, error) {
	var zero VerifiedActorPrivateResolution
	if canonicalize == nil || v == nil || len(raw) < 2 || len(raw) > 16384 || v.Validate("#/$defs/ActorPrivateResolutionEnvelopeV1", raw) != nil || len(a.PublicKey) != ed25519.PublicKeySize || PerformancePolicyRawHash(a.PublicKey) != a.PublicKeyHash || a.Revision < 1 || a.AuthorityID == "" || !validCapabilityProcurementHash(a.ConfigurationHash) || !validCapabilityProcurementHash(a.EndpointBindingHash) || a.ProviderIdentity != b.ProviderIdentity || now.Before(a.ValidFrom) || !now.Before(a.ValidUntil) {
		return zero, ErrActorPrivateUnavailable
	}
	var envelope ActorPrivateResolutionEnvelope
	if json.Unmarshal(raw, &envelope) != nil {
		return zero, ErrActorPrivateRejected
	}
	e := envelope.Evidence
	if envelope.SchemaVersion != "1" || e.SchemaVersion != "1" || e.Kind != "dreamecho.world_actor.execution_exclusion.v1" || e.Audience != "dreamecho.core.world_actor_resolution.v1" || e.Issuer != a.Issuer || e.KeyID != a.KeyID || e.Binding != b || !e.NoExecution || !e.NoOutput || (e.Outcome != "not_sent" && e.Outcome != "rejected_not_executed") || e.IssuedAt.Before(b.ConsumedAt) || e.IssuedAt.Before(a.ValidFrom) || e.IssuedAt.After(now) || !now.Before(e.ExpiresAt) || e.ExpiresAt.After(a.ValidUntil) || e.ExpiresAt.Sub(e.IssuedAt) > 5*time.Minute {
		return zero, ErrActorPrivateRejected
	}
	canonical, e1 := capabilityResolutionCanonical(canonicalize, envelope)
	signed, e2 := capabilityResolutionCanonical(canonicalize, e)
	signature, e3 := base64.RawURLEncoding.Strict().DecodeString(envelope.Signature)
	if e1 != nil || e2 != nil || e3 != nil || !bytes.Equal(canonical, raw) || !ed25519.Verify(ed25519.PublicKey(a.PublicKey), signed, signature) {
		return zero, ErrActorPrivateRejected
	}
	return VerifiedActorPrivateResolution{bytes.Clone(raw), e, a}, nil
}
