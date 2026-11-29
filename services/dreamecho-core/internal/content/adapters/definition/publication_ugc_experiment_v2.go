package definition

import (
	"dreamecho.local/core/internal/content/adapters/publicationhash"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

// CompileApprovedExperimentV2 consumes the exact immutable reviewed public
// preview. The separate private behavior path must be admitted by Content;
// public compilation never retrieves or redacts an AUTHOR definition.
func (d *Decoder) CompileApprovedExperimentV2(p domain.ApprovedExperimentPublication) (domain.ApprovedExperimentCompiledV2, error) {
	var out domain.ApprovedExperimentCompiledV2
	if d == nil || d.validator == nil || p.Binding.Validate(publicationhash.Hasher{}) != nil || p.Binding.Target.Kind != "world" || !domain.TypedID(p.PublicationID, "publication") || !domain.TypedID(p.WorldVersionID, "worldversion") || !domain.ValidHash(p.PublicationHash) {
		return out, domain.ErrInvalid
	}
	// Actor configuration and supported gameplay have independent V2 paths.
	// Media/knowledge/source/director features need their own full authority.
	for _, feature := range p.UnsupportedFeatures {
		switch feature {
		case "actor_configuration", "multiple_scenes", "gameplay":
		default:
			return out, domain.ApprovedExperimentUnsupported{Feature: feature}
		}
	}
	var wrapper struct {
		Kind       string
		Projection json.RawMessage
	}
	if json.Unmarshal(p.Preview, &wrapper) != nil || wrapper.Kind != "world" || d.validator.Validate("#/$defs/PublicPlaytestProjectionV5", wrapper.Projection) != nil {
		return out, domain.ApprovedExperimentUnsupported{Feature: "v5_source_required"}
	}
	h, e := wire.CanonicalHash(p.Preview)
	if e != nil || h != p.Binding.ProjectionHash {
		return out, domain.ErrConflict
	}
	var source domain.PublicWorldProjectionV5
	if json.Unmarshal(wrapper.Projection, &source) != nil || source.SchemaVersion != "5" || source.CompilerPolicy != domain.PlaytestProjectionPolicyV5 {
		return out, domain.ErrInvalid
	}
	ids := make([]string, len(source.Characters))
	for i, c := range source.Characters {
		ids[i] = c.CharacterID
	}
	// Existing validation examines the real complete scene graph, public cast,
	// choices, consequences, transitions and deterministic gameplay semantics.
	if validatePublicV5Projection(wrapper.Projection, ids, source.Scene.SceneID) != nil {
		return out, domain.ErrInvalid
	}
	if source.WorldStory.DirectorConfiguration != nil {
		return out, domain.ApprovedExperimentUnsupported{Feature: "director"}
	}
	projection := domain.ApprovedExperimentProjectionV2{SchemaVersion: "2", CompilerPolicy: domain.ApprovedExperimentPolicyV2, PublicationID: p.PublicationID, PublicationHash: p.PublicationHash, PublicationBindingHash: p.Binding.BindingHash, Title: source.Title, Synopsis: source.Synopsis, Scene: source.Scene, Scenes: source.Scenes, Characters: source.Characters, WorldStory: source.WorldStory, CompatibilityRequirements: source.CompatibilityRequirements}
	raw, e := json.Marshal(projection)
	if e != nil {
		return out, e
	}
	raw, e = jsoncanonicalizer.Transform(raw)
	if e != nil || len(raw) > domain.ApprovedExperimentMaxProjectionBytesV2 || d.validator.Validate("#/$defs/ApprovedExperimentProjectionV2", raw) != nil {
		return out, domain.ErrInvalid
	}
	h, e = wire.CanonicalHash(raw)
	if e != nil {
		return out, e
	}
	coverage, e := domain.ApprovedExperimentRequiredCoverageV2(projection)
	if e != nil {
		return out, e
	}
	coverageRaw, e := json.Marshal(coverage)
	if e != nil {
		return out, e
	}
	coverageRaw, e = jsoncanonicalizer.Transform(coverageRaw)
	if e != nil {
		return out, e
	}
	if d.validator.Validate("#/$defs/ApprovedExperimentRequiredCoverageV2", coverageRaw) != nil {
		return out, domain.ErrInvalid
	}
	coverageHash, e := wire.CanonicalHash(coverageRaw)
	if e != nil {
		return out, e
	}
	versionRaw, e := json.Marshal(map[string]any{"kind": "dreamecho.approved_experiment.content_version.v2", "publicationHash": p.PublicationHash, "publicationBindingHash": p.Binding.BindingHash, "projectionHash": h, "compilerPolicy": domain.ApprovedExperimentPolicyV2, "coverageHash": coverageHash})
	if e != nil {
		return out, e
	}
	version, e := wire.CanonicalHash(versionRaw)
	if e != nil {
		return out, e
	}
	compat, e := json.Marshal(source.CompatibilityRequirements)
	if e != nil {
		return out, e
	}
	return domain.ApprovedExperimentCompiledV2{ProjectionJSON: raw, ProjectionHash: h, ContentVersion: version, CompatibilityJSON: compat, CoverageJSON: coverageRaw, CoverageHash: coverageHash, EntrySceneID: source.Scene.SceneID, InitialCharacterIDs: append([]string{}, source.Scene.CharacterIDs...), AllCharacterIDs: ids}, nil
}
