package domain

import (
	"encoding/base64"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const PlaytestGrantCreate = "playtest.grant.create"
const PlaytestGrantRevoke = "playtest.grant.revoke"
const MaxPlaytestRequestBytes = 16384
const PlaytestGrantSeconds = 600

// These value DTOs are protocol candidates, never authority or database proofs.
// They contain no mutable buffers, repository handles or authorized flags.
type PlaytestContentOwner struct{ TenantID, PrincipalID, Region string }

type PlaytestPairingBinding struct {
	TenantID, Region, IssuerPrincipalID, ViewerPrincipalID string
	PairingConfigurationHash, CoreLogin                    string
	IssuerMembershipID, ViewerMembershipID                 string
}

type PlaytestParticipantWitness struct {
	ControlRevision, SessionEpoch, AuthorizationVersion, AuthorityGeneration uint64
}

type PlaytestViewerBinding struct {
	Pairing        PlaytestPairingBinding
	Issuer, Viewer PlaytestParticipantWitness
}

type PlaytestVersionMetadata struct {
	WorldVersionID                                                           string
	ContentRevision                                                          RevisionMetadata
	CompilerPolicy, ProjectionHash, CastHash, CapabilityHash, ContentVersion string
}

type PlaytestLimits struct {
	GrantDurationSeconds, MaxWorldInstances, MaxRootBranches, MaxAcceptedTurns uint64
	MaxProjectionBytes, MaxActors, MaxScenes                                   uint64
}

type PlaytestGrantMetadata struct {
	GrantID, ViewerBindingHash string
	Version                    PlaytestVersionMetadata
	CreatedAt, ExpiresAt       time.Time
	Limits                     PlaytestLimits
}

// CanonicalRequest is an immutable owned string. RequestJSON returns a new
// buffer so callers cannot mutate the decoded operation's original identity.
type DecodedPlaytestGrant struct {
	OperationType, TargetID, IfMatch, ContentHash string
	RequestedRevision                             uint64
	CanonicalRequest, RequestFingerprint          string
}

func (d DecodedPlaytestGrant) RequestJSON() []byte { return []byte(d.CanonicalRequest) }

func (o PlaytestContentOwner) Validate() error {
	if !TypedID(o.TenantID, "tenant") || !TypedID(o.PrincipalID, "principal") || !utf8.ValidString(o.Region) || utf8.RuneCountInString(o.Region) < 1 || utf8.RuneCountInString(o.Region) > 64 {
		return ErrInvalid
	}
	return nil
}

var playtestCoreLogin = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

func (p PlaytestPairingBinding) Validate() error {
	if (PlaytestContentOwner{p.TenantID, p.IssuerPrincipalID, p.Region}).Validate() != nil || !TypedID(p.ViewerPrincipalID, "principal") || p.IssuerPrincipalID == p.ViewerPrincipalID || !ValidHash(p.PairingConfigurationHash) || !playtestCoreLogin.MatchString(p.CoreLogin) || !TypedID(p.IssuerMembershipID, "membership") || !TypedID(p.ViewerMembershipID, "membership") || p.IssuerMembershipID == p.ViewerMembershipID {
		return ErrInvalid
	}
	return nil
}

func (w PlaytestParticipantWitness) Validate() error {
	if w.ControlRevision < 1 || w.ControlRevision > MaxRevision || w.SessionEpoch > MaxRevision || w.AuthorizationVersion < 1 || w.AuthorizationVersion > MaxRevision || w.AuthorityGeneration < 1 || w.AuthorityGeneration > MaxRevision {
		return ErrInvalid
	}
	return nil
}

func (b PlaytestViewerBinding) Validate() error {
	if b.Pairing.Validate() != nil || b.Issuer.Validate() != nil || b.Viewer.Validate() != nil {
		return ErrInvalid
	}
	return nil
}

func (v PlaytestVersionMetadata) Validate() error {
	if !TypedID(v.WorldVersionID, "worldversion") || v.ContentRevision.Validate() != nil || (v.CompilerPolicy != PlaytestProjectionPolicy && v.CompilerPolicy != PlaytestProjectionPolicyV2 && v.CompilerPolicy != PlaytestProjectionPolicyV3 && v.CompilerPolicy != PlaytestProjectionPolicyV4 && v.CompilerPolicy != PlaytestProjectionPolicyV5) || !ValidHash(v.ProjectionHash) || !ValidHash(v.CastHash) || !ValidHash(v.CapabilityHash) || !ValidHash(v.ContentVersion) {
		return ErrInvalid
	}
	return nil
}

func FixedPlaytestLimits() PlaytestLimits {
	return PlaytestLimits{GrantDurationSeconds: 600, MaxWorldInstances: 1, MaxRootBranches: 1, MaxAcceptedTurns: 16, MaxProjectionBytes: 65536, MaxActors: 2, MaxScenes: 1}
}

func PlaytestLimitsForPolicy(policy string) PlaytestLimits {
	limits := FixedPlaytestLimits()
	if policy == PlaytestProjectionPolicyV5 {
		limits.MaxProjectionBytes = 262144
		limits.MaxActors = 10
		limits.MaxScenes = 50
		return limits
	}
	if policy == PlaytestProjectionPolicyV4 {
		limits.MaxScenes = 2
	}
	return limits
}
func (m PlaytestGrantMetadata) Validate() error {
	if !TypedID(m.GrantID, "playtestgrant") || !ValidHash(m.ViewerBindingHash) || m.Version.Validate() != nil || m.Limits != PlaytestLimitsForPolicy(m.Version.CompilerPolicy) || m.CreatedAt.IsZero() || m.ExpiresAt.IsZero() || m.CreatedAt.Year() < 1 || m.CreatedAt.Year() > 9999 || m.ExpiresAt.Year() < 1 || m.ExpiresAt.Year() > 9999 || !m.ExpiresAt.Equal(m.CreatedAt.Add(PlaytestGrantSeconds*time.Second)) {
		return ErrInvalid
	}
	return nil
}

func ValidPlaytestGrantETag(value string) bool {
	const prefix = `"de-playtest-`
	if len(value) != len(prefix)+43+1 || !strings.HasPrefix(value, prefix) || value[len(value)-1:] != `"` {
		return false
	}
	encoded := value[len(prefix) : len(value)-1]
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	return err == nil && len(raw) == 32 && base64.RawURLEncoding.EncodeToString(raw) == encoded
}
