package definition

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	"dreamecho.local/core/platform/wire"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

var _ ports.PlaytestGrantCodec = (*Decoder)(nil)

func (d *Decoder) DecodePlaytestGrantCreate(packageID string, raw []byte) (domain.DecodedPlaytestGrant, error) {
	return d.decodePlaytestGrant(domain.PlaytestGrantCreate, packageID, "", raw)
}

func (d *Decoder) DecodePlaytestGrantRevoke(grantID, ifMatch string, raw []byte) (domain.DecodedPlaytestGrant, error) {
	if ifMatch == "" {
		return domain.DecodedPlaytestGrant{}, domain.ErrPreconditionRequired
	}
	if !domain.ValidPlaytestGrantETag(ifMatch) {
		return domain.DecodedPlaytestGrant{}, domain.ErrInvalid
	}
	return d.decodePlaytestGrant(domain.PlaytestGrantRevoke, grantID, ifMatch, raw)
}

func (d *Decoder) decodePlaytestGrant(kind, target, tag string, raw []byte) (domain.DecodedPlaytestGrant, error) {
	if kind != domain.PlaytestGrantCreate && kind != domain.PlaytestGrantRevoke {
		return domain.DecodedPlaytestGrant{}, domain.ErrInvalid
	}
	name, input, command, targetKind := "CreatePrivatePlaytestGrantRequest", "PrivatePlaytestGrantCreateFingerprintInput", "dreamecho.private_playtest.grant.create.v1", "package"
	if kind == domain.PlaytestGrantRevoke {
		name, input, command, targetKind = "RevokePrivatePlaytestGrantRequest", "PrivatePlaytestGrantRevokeFingerprintInput", "dreamecho.private_playtest.grant.revoke.v1", "playtestgrant"
	}
	if d == nil || d.validator == nil || !domain.TypedID(target, targetKind) || len(raw) == 0 || len(raw) > domain.MaxPlaytestRequestBytes || !utf8.Valid(raw) {
		return domain.DecodedPlaytestGrant{}, domain.ErrInvalid
	}
	original := append([]byte(nil), raw...)
	// Schema validates the exact JSON numbers before JCS IEEE754 formatting can
	// round an out-of-range/fractional counter into an apparently valid integer.
	if d.validator.Validate("#/$defs/"+name, original) != nil {
		return domain.DecodedPlaytestGrant{}, domain.ErrInvalid
	}
	canonical, err := jsoncanonicalizer.Transform(original)
	if err != nil || d.validator.Validate("#/$defs/"+name, canonical) != nil {
		return domain.DecodedPlaytestGrant{}, domain.ErrInvalid
	}
	result := domain.DecodedPlaytestGrant{OperationType: kind, TargetID: target, IfMatch: tag, CanonicalRequest: string(canonical)}
	if kind == domain.PlaytestGrantCreate {
		var request struct {
			Revision    uint64 `json:"revision"`
			ContentHash string `json:"contentHash"`
		}
		if json.Unmarshal(canonical, &request) != nil {
			return domain.DecodedPlaytestGrant{}, domain.ErrInvalid
		}
		result.RequestedRevision, result.ContentHash = request.Revision, request.ContentHash
	}
	envelope := map[string]any{"kind": command, "targetId": target, "request": json.RawMessage(canonical)}
	if kind == domain.PlaytestGrantRevoke {
		envelope["ifMatch"] = tag
	}
	result.RequestFingerprint, err = d.hashPlaytestInput(input, envelope)
	if err != nil {
		return domain.DecodedPlaytestGrant{}, domain.ErrInvalid
	}
	return result, nil
}

func (d *Decoder) hashPlaytestInput(name string, value any) (string, error) {
	if d == nil || d.validator == nil {
		return "", domain.ErrInvalid
	}
	raw, err := json.Marshal(value)
	if err != nil || d.validator.Validate("#/$defs/"+name, raw) != nil {
		return "", domain.ErrInvalid
	}
	hash, err := wire.CanonicalHash(raw)
	if err != nil {
		return "", domain.ErrInvalid
	}
	return hash, nil
}

func playtestOwnerWire(o domain.PlaytestContentOwner) map[string]any {
	return map[string]any{"tenantId": o.TenantID, "principalId": o.PrincipalID, "region": o.Region}
}

func playtestRevisionWire(m domain.RevisionMetadata) map[string]any {
	return map[string]any{"packageId": m.PackageID, "draftId": m.DraftID, "revision": m.Revision, "contentHash": m.ContentHash, "etag": m.ETag, "locale": m.Locale}
}

func playtestVersionInput(o domain.PlaytestContentOwner, v domain.PlaytestVersionMetadata) map[string]any {
	return map[string]any{"kind": "dreamecho.private_playtest.content_version.v1", "contentOwner": playtestOwnerWire(o), "worldVersionId": v.WorldVersionID, "contentRevision": playtestRevisionWire(v.ContentRevision), "compilerPolicy": v.CompilerPolicy, "projectionHash": v.ProjectionHash, "castHash": v.CastHash, "capabilityHash": v.CapabilityHash}
}

func playtestVersionWire(v domain.PlaytestVersionMetadata) map[string]any {
	return map[string]any{"worldVersionId": v.WorldVersionID, "contentRevision": playtestRevisionWire(v.ContentRevision), "compilerPolicy": v.CompilerPolicy, "projectionHash": v.ProjectionHash, "castHash": v.CastHash, "capabilityHash": v.CapabilityHash, "contentVersion": v.ContentVersion}
}

// SealPlaytestVersion verifies a public compiler candidate, not the author's
// ownership, actual revision availability, source lineage or live authorization.
func (d *Decoder) SealPlaytestVersion(owner domain.PlaytestContentOwner, versionID string, revision domain.RevisionMetadata, candidate domain.PlaytestProjection) (domain.PlaytestVersionMetadata, error) {
	if d == nil || d.validator == nil || owner.Validate() != nil || !domain.TypedID(versionID, "worldversion") || revision.Validate() != nil || len(candidate.JSON) == 0 || len(candidate.JSON) > 262144 || !utf8.Valid(candidate.JSON) {
		return domain.PlaytestVersionMetadata{}, domain.ErrInvalid
	}
	raw, err := jsoncanonicalizer.Transform(append([]byte(nil), candidate.JSON...))
	if err != nil || len(raw) > 262144 || d.validator.Validate("#/$defs/SupportedPublicPlaytestProjection", raw) != nil {
		return domain.PlaytestVersionMetadata{}, domain.ErrInvalid
	}
	var body struct {
		CompilerPolicy string
		Scene          struct {
			SceneID                    string
			AuthoredChoices            []domain.AuthoredChoiceTemplate
			AuthoredChoiceConsequences []domain.AuthoredChoiceConsequences
			AuthoredSceneTransitions   []domain.AuthoredSceneTransitions
		}
		NextScene                 struct{ SceneID string }
		Characters                json.RawMessage
		CompatibilityRequirements json.RawMessage
	}
	if json.Unmarshal(raw, &body) != nil || body.Scene.SceneID != candidate.SceneID {
		return domain.PlaytestVersionMetadata{}, domain.ErrInvalid
	}
	compatibilitySchema := "#/$defs/PrivatePlaytestCompatibilityRequirements"
	if body.CompilerPolicy == domain.PlaytestProjectionPolicyV2 || body.CompilerPolicy == domain.PlaytestProjectionPolicyV3 || body.CompilerPolicy == domain.PlaytestProjectionPolicyV4 {
		if len(body.Scene.AuthoredChoices) != 1 || domain.ValidateAuthoredChoiceTemplates(body.Scene.AuthoredChoices) != nil {
			return domain.PlaytestVersionMetadata{}, domain.ErrInvalid
		}
		compatibilitySchema = "#/$defs/PrivatePlaytestCompatibilityRequirementsV2"
	}
	if body.CompilerPolicy == domain.PlaytestProjectionPolicyV5 {
		compatibilitySchema = "#/$defs/PrivatePlaytestCompatibilityRequirementsV5"
	} else if len(raw) > domain.MaxPlaytestProjectionBytes {
		return domain.PlaytestVersionMetadata{}, domain.ErrInvalid
	}
	var actors []struct{ CharacterID string }
	if json.Unmarshal(body.Characters, &actors) != nil {
		return domain.PlaytestVersionMetadata{}, domain.ErrInvalid
	}
	if body.CompilerPolicy == domain.PlaytestProjectionPolicyV5 {
		if validatePublicV5Projection(raw, candidate.CharacterIDs, candidate.SceneID) != nil {
			return domain.PlaytestVersionMetadata{}, domain.ErrInvalid
		}
	} else if len(actors) != 2 || len(candidate.CharacterIDs) != 2 || actors[0].CharacterID >= actors[1].CharacterID || actors[0].CharacterID != candidate.CharacterIDs[0] || actors[1].CharacterID != candidate.CharacterIDs[1] {
		return domain.PlaytestVersionMetadata{}, domain.ErrInvalid
	}
	if body.CompilerPolicy == domain.PlaytestProjectionPolicyV3 || body.CompilerPolicy == domain.PlaytestProjectionPolicyV4 {
		if len(body.Scene.AuthoredChoiceConsequences) != 1 || domain.ValidateAuthoredChoiceConsequences(body.Scene.AuthoredChoices, body.Scene.AuthoredChoiceConsequences, []string{actors[0].CharacterID, actors[1].CharacterID}) != nil {
			return domain.PlaytestVersionMetadata{}, domain.ErrInvalid
		}
	}
	if body.CompilerPolicy == domain.PlaytestProjectionPolicyV4 {
		ids := []string{actors[0].CharacterID, actors[1].CharacterID}
		graph := []domain.AuthoredPublicScene{{SceneID: body.Scene.SceneID, CharacterIDs: ids, Choices: body.Scene.AuthoredChoices, Consequences: body.Scene.AuthoredChoiceConsequences, Transitions: body.Scene.AuthoredSceneTransitions}, {SceneID: body.NextScene.SceneID, CharacterIDs: ids}}
		if domain.ValidateAuthoredSceneGraph(body.Scene.SceneID, graph, ids) != nil {
			return domain.PlaytestVersionMetadata{}, domain.ErrInvalid
		}
	}
	if len(candidate.CompatibilityJSON) == 0 || len(candidate.CompatibilityJSON) > 4096 || !utf8.Valid(candidate.CompatibilityJSON) {
		return domain.PlaytestVersionMetadata{}, domain.ErrInvalid
	}
	compatibility, err := jsoncanonicalizer.Transform(append([]byte(nil), candidate.CompatibilityJSON...))
	if err != nil || d.validator.Validate(compatibilitySchema, compatibility) != nil || !bytes.Equal(compatibility, body.CompatibilityRequirements) {
		return domain.PlaytestVersionMetadata{}, domain.ErrInvalid
	}
	projectionHash, err := wire.CanonicalHash(raw)
	if err != nil || projectionHash != candidate.ProjectionHash {
		return domain.PlaytestVersionMetadata{}, domain.ErrInvalid
	}
	castHash, err := wire.CanonicalHash(body.Characters)
	if err != nil {
		return domain.PlaytestVersionMetadata{}, domain.ErrInvalid
	}
	capabilityHash, err := wire.CanonicalHash(compatibility)
	if err != nil {
		return domain.PlaytestVersionMetadata{}, domain.ErrInvalid
	}
	result := domain.PlaytestVersionMetadata{WorldVersionID: versionID, ContentRevision: revision, CompilerPolicy: body.CompilerPolicy, ProjectionHash: projectionHash, CastHash: castHash, CapabilityHash: capabilityHash}
	result.ContentVersion, err = d.hashPlaytestInput("PrivatePlaytestContentVersionInput", playtestVersionInput(owner, result))
	if err != nil || result.Validate() != nil {
		return domain.PlaytestVersionMetadata{}, domain.ErrInvalid
	}
	return result, nil
}

func (d *Decoder) HashPlaytestViewerBinding(binding domain.PlaytestViewerBinding) (string, error) {
	if binding.Validate() != nil {
		return "", domain.ErrInvalid
	}
	p := binding.Pairing
	pairing := map[string]any{"kind": "dreamecho.private_playtest.pairing_binding.v1", "tenantId": p.TenantID, "region": p.Region, "issuerPrincipalId": p.IssuerPrincipalID, "viewerPrincipalId": p.ViewerPrincipalID, "pairingConfigurationHash": p.PairingConfigurationHash, "coreLogin": p.CoreLogin, "issuerMembershipId": p.IssuerMembershipID, "viewerMembershipId": p.ViewerMembershipID}
	if _, err := d.hashPlaytestInput("PrivatePlaytestPairingBindingInput", pairing); err != nil {
		return "", domain.ErrInvalid
	}
	i, v := binding.Issuer, binding.Viewer
	return d.hashPlaytestInput("PrivatePlaytestViewerBindingHashInput", map[string]any{"kind": "dreamecho.private_playtest.viewer_binding.v1", "pairing": pairing, "issuerControlRevision": i.ControlRevision, "viewerControlRevision": v.ControlRevision, "issuerSessionEpoch": i.SessionEpoch, "viewerSessionEpoch": v.SessionEpoch, "issuerAuthorizationVersion": i.AuthorizationVersion, "viewerAuthorizationVersion": v.AuthorizationVersion, "issuerAuthorityGeneration": i.AuthorityGeneration, "viewerAuthorityGeneration": v.AuthorityGeneration})
}

func playtestGrantWire(m domain.PlaytestGrantMetadata) map[string]any {
	l := m.Limits
	return map[string]any{"grantId": m.GrantID, "version": playtestVersionWire(m.Version), "viewerBindingHash": m.ViewerBindingHash, "createdAt": m.CreatedAt.UTC().Format(time.RFC3339Nano), "expiresAt": m.ExpiresAt.UTC().Format(time.RFC3339Nano), "limits": map[string]any{"grantDurationSeconds": l.GrantDurationSeconds, "maxWorldInstances": l.MaxWorldInstances, "maxRootBranches": l.MaxRootBranches, "maxAcceptedTurns": l.MaxAcceptedTurns, "maxProjectionBytes": l.MaxProjectionBytes, "maxActors": l.MaxActors, "maxScenes": l.MaxScenes}}
}

// This is only a mathematical metadata seal. It cannot turn a guessed pair,
// witness, projection or owner into an actual transaction-bound grant.
func (d *Decoder) PlaytestGrantETag(owner domain.PlaytestContentOwner, binding domain.PlaytestViewerBinding, metadata domain.PlaytestGrantMetadata, revision uint64) (string, error) {
	if owner.Validate() != nil || binding.Validate() != nil || metadata.Validate() != nil || (revision != 1 && revision != 2) || owner.TenantID != binding.Pairing.TenantID || owner.PrincipalID != binding.Pairing.IssuerPrincipalID || owner.Region != binding.Pairing.Region {
		return "", domain.ErrInvalid
	}
	viewerHash, err := d.HashPlaytestViewerBinding(binding)
	if err != nil || viewerHash != metadata.ViewerBindingHash {
		return "", domain.ErrInvalid
	}
	versionHash, err := d.hashPlaytestInput("PrivatePlaytestContentVersionInput", playtestVersionInput(owner, metadata.Version))
	if err != nil || versionHash != metadata.Version.ContentVersion {
		return "", domain.ErrInvalid
	}
	seal, err := d.hashPlaytestInput("PrivatePlaytestGrantEtagInput", map[string]any{"kind": "dreamecho.private_playtest.grant_etag.v1", "grant": playtestGrantWire(metadata), "grantRevision": revision})
	if err != nil {
		return "", domain.ErrInvalid
	}
	digest, err := hex.DecodeString(strings.TrimPrefix(seal, "sha256:"))
	if err != nil || len(digest) != 32 {
		return "", domain.ErrInvalid
	}
	tag := `"de-playtest-` + base64.RawURLEncoding.EncodeToString(digest) + `"`
	if !domain.ValidPlaytestGrantETag(tag) {
		return "", domain.ErrInvalid
	}
	return tag, nil
}
