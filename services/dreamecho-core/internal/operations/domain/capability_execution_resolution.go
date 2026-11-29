package domain

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"time"
)

// Independent execution receipts attest non-execution only. They never attest
// supplier cost finality, release money, change an old observation, or replay a
// consumed call. The existing signed supplier receipt remains separate.
type CapabilityExecutionResolutionBinding struct {
	OwnerScopeHash         string    `json:"ownerScopeHash"`
	ProviderCallID         string    `json:"providerCallId"`
	DispatchID             string    `json:"dispatchId"`
	RequestHash            string    `json:"requestHash"`
	ProviderIdentity       string    `json:"providerIdentity"`
	ProviderIdempotencyKey string    `json:"providerIdempotencyKey"`
	DeploymentID           string    `json:"deploymentId"`
	DeploymentRevision     uint64    `json:"deploymentRevision"`
	PhysicalBindingHash    string    `json:"physicalBindingHash"`
	ConsumedAt             time.Time `json:"consumedAt"`
}
type CapabilityExecutionResolutionAuthority struct {
	AuthorityID                                                                            string
	Revision                                                                               uint64
	ConfigurationHash, EndpointBindingHash, Issuer, KeyID, PublicKeyHash, ProviderIdentity string
	PublicKey                                                                              []byte
	ValidFrom, ValidUntil                                                                  time.Time
}
type CapabilityExecutionResolutionEvidence struct {
	SchemaVersion string                               `json:"schemaVersion"`
	Kind          string                               `json:"kind"`
	Audience      string                               `json:"audience"`
	Issuer        string                               `json:"issuer"`
	KeyID         string                               `json:"keyId"`
	Binding       CapabilityExecutionResolutionBinding `json:"binding"`
	Outcome       string                               `json:"outcome"`
	NoExecution   bool                                 `json:"noExecution"`
	NoOutput      bool                                 `json:"noOutput"`
	IssuedAt      time.Time                            `json:"issuedAt"`
	ExpiresAt     time.Time                            `json:"expiresAt"`
}
type CapabilityExecutionResolutionEnvelope struct {
	SchemaVersion string                                `json:"schemaVersion"`
	Evidence      CapabilityExecutionResolutionEvidence `json:"evidence"`
	Signature     string                                `json:"signature"`
}
type CapabilityExecutionResolutionLookup struct {
	Scope     Scope
	Authority CapabilityExecutionResolutionAuthority
	Binding   CapabilityExecutionResolutionBinding
}
type VerifiedCapabilityExecutionResolution struct {
	envelope  []byte
	evidence  CapabilityExecutionResolutionEvidence
	hash      string
	authority CapabilityExecutionResolutionAuthority
}

func (v VerifiedCapabilityExecutionResolution) Envelope() []byte { return bytes.Clone(v.envelope) }
func (v VerifiedCapabilityExecutionResolution) Evidence() CapabilityExecutionResolutionEvidence {
	return v.evidence
}
func (v VerifiedCapabilityExecutionResolution) Hash() string        { return v.hash }
func (v VerifiedCapabilityExecutionResolution) AuthorityID() string { return v.authority.AuthorityID }
func (v VerifiedCapabilityExecutionResolution) AuthorityRevision() uint64 {
	return v.authority.Revision
}
func (v VerifiedCapabilityExecutionResolution) AuthorityConfigurationHash() string {
	return v.authority.ConfigurationHash
}

type CapabilityExecutionResolutionValidator interface{ Validate(string, []byte) error }

type ResolutionCanonicalizer func([]byte) ([]byte, error)

func capabilityResolutionCanonical(canonicalize ResolutionCanonicalizer, value any) ([]byte, error) {
	raw, e := json.Marshal(value)
	if e != nil {
		return nil, e
	}
	return canonicalize(raw)
}
func VerifyCapabilityExecutionResolution(validator CapabilityExecutionResolutionValidator, canonicalize ResolutionCanonicalizer, raw []byte, a CapabilityExecutionResolutionAuthority, b CapabilityExecutionResolutionBinding, now time.Time) (VerifiedCapabilityExecutionResolution, error) {
	var empty VerifiedCapabilityExecutionResolution
	if canonicalize == nil || validator == nil || len(raw) < 2 || len(raw) > 16384 || validator.Validate("#/$defs/CapabilityExecutionResolutionEnvelopeV2", raw) != nil || len(a.PublicKey) != ed25519.PublicKeySize || PerformancePolicyRawHash(a.PublicKey) != a.PublicKeyHash || a.Revision < 1 || a.AuthorityID == "" || !validCapabilityProcurementHash(a.ConfigurationHash) || !validCapabilityProcurementHash(a.EndpointBindingHash) || a.ProviderIdentity != b.ProviderIdentity || now.Before(a.ValidFrom) || !now.Before(a.ValidUntil) {
		return empty, ErrCapabilityFallbackUnproven
	}
	var envelope CapabilityExecutionResolutionEnvelope
	if json.Unmarshal(raw, &envelope) != nil {
		return empty, ErrCapabilityFallbackUnproven
	}
	e := envelope.Evidence
	if envelope.SchemaVersion != "2" || e.SchemaVersion != "2" || e.Kind != "dreamecho.capability.execution_exclusion.v2" || e.Audience != "dreamecho.core.execution_resolution.v2" || e.Issuer != a.Issuer || e.KeyID != a.KeyID || e.Binding != b || !e.NoExecution || !e.NoOutput || (e.Outcome != "not_sent" && e.Outcome != "rejected_not_executed") || e.IssuedAt.Before(b.ConsumedAt) || e.IssuedAt.Before(a.ValidFrom) || e.IssuedAt.After(now) || !now.Before(e.ExpiresAt) || e.ExpiresAt.After(a.ValidUntil) || e.ExpiresAt.Sub(e.IssuedAt) > 5*time.Minute {
		return empty, ErrCapabilityFallbackUnproven
	}
	canonical, e1 := capabilityResolutionCanonical(canonicalize, envelope)
	signed, e2 := capabilityResolutionCanonical(canonicalize, e)
	signature, e3 := base64.RawURLEncoding.Strict().DecodeString(envelope.Signature)
	if e1 != nil || e2 != nil || e3 != nil || !bytes.Equal(canonical, raw) || !ed25519.Verify(ed25519.PublicKey(a.PublicKey), signed, signature) {
		return empty, ErrCapabilityFallbackUnproven
	}
	return VerifiedCapabilityExecutionResolution{bytes.Clone(raw), e, PerformancePolicyRawHash(raw), a}, nil
}
