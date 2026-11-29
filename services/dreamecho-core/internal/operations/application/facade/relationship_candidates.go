package facade

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"

	memory "dreamecho.local/core/internal/memory/application/facade"
)

const relationshipLearningPolicy = "dreamecho.relationship_learning.public_evidence.v1"

var relationshipGroupID = regexp.MustCompile(`^de_evidencegroup_[0-9a-hjkmnp-tv-z]{26}$`)
var relationshipSourceID = regexp.MustCompile(`^de_source_[0-9a-hjkmnp-tv-z]{26}$`)
var relationshipCharacterID = regexp.MustCompile(`^de_character_[0-9a-hjkmnp-tv-z]{26}$`)
var relationshipHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func relationshipManifestValid(m memory.SourceManifest, g memory.GovernanceRevision) bool {
	if m.GovernanceRevision != g || m.Sources == nil || !relationshipHash.MatchString(m.ManifestHash) {
		return false
	}
	for i, ref := range m.Sources {
		if !relationshipSourceID.MatchString(ref.SourceID) || ref.SourceRevision == 0 || !relationshipHash.MatchString(ref.ContentHash) || (i > 0 && m.Sources[i-1].SourceID >= ref.SourceID) {
			return false
		}
	}
	raw, err := json.Marshal(map[string]any{"sources": m.Sources, "governanceRevision": g})
	if err != nil {
		return false
	}
	hash, err := canonicalHash(raw)
	return err == nil && hash == m.ManifestHash
}

// The public retail model may only propose a relationship from complete,
// currently supplied public groups. This does not authorize its eventual use;
// the memory worker independently rechecks the underlying evidence.
func validatePlayerTextRelationshipCandidates(contextJSON, proposalJSON []byte) error {
	if !json.Valid(contextJSON) {
		return fmt.Errorf("relationship context JSON: %w", ErrInvalid)
	}
	if _, e := canonicalHash(contextJSON); e != nil {
		return fmt.Errorf("relationship context JSON: %w", ErrInvalid)
	}
	if !json.Valid(proposalJSON) {
		return fmt.Errorf("relationship proposal JSON: %w", ErrInvalid)
	}
	if _, e := canonicalHash(proposalJSON); e != nil {
		return fmt.Errorf("relationship proposal JSON: %w", ErrInvalid)
	}
	var ctx struct {
		Role, ProjectionKind string
		ReadScope            struct {
			Kind, Purpose, ObserverCharacterID string
			GovernanceRevision                 *memory.GovernanceRevision
		} `json:"readScope"`
		OutputAudience struct {
			Kind                    string
			ParticipantCharacterIDs []string
		} `json:"outputAudience"`
		GovernanceRevision *memory.GovernanceRevision `json:"governanceRevision"`
		Directive          *struct {
			SchemaVersion, PolicyVersion, ObserverCharacterID string
			GovernanceRevision                                *memory.GovernanceRevision
			AllowedLayers                                     []string
			MaxCandidates                                     int
		} `json:"relationshipLearning"`
		Groups []struct {
			GroupID, Completeness string
			GovernanceRevision    *memory.GovernanceRevision
			SourceManifest        memory.SourceManifest
			Components            json.RawMessage
		} `json:"publicEvidenceGroups"`
	}
	var proposal struct {
		Items []json.RawMessage `json:"items"`
	}
	if json.Unmarshal(contextJSON, &ctx) != nil || json.Unmarshal(proposalJSON, &proposal) != nil || proposal.Items == nil {
		return fmt.Errorf("relationship typed envelope: %w", ErrInvalid)
	}
	count, dialogues := 0, 0
	for _, raw := range proposal.Items {
		var item struct {
			Kind, Layer, ObserverCharacterID string
			EvidenceGroupIDs                 []string
			SourceManifest                   memory.SourceManifest
		}
		if json.Unmarshal(raw, &item) != nil {
			return fmt.Errorf("relationship typed item: %w", ErrInvalid)
		}
		if item.Kind == "profile_candidate" {
			return fmt.Errorf("relationship public profile denied: %w", ErrInvalid)
		}
		if item.Kind == "dialogue" {
			dialogues++
		}
		if item.Kind != "memory_candidate" {
			continue
		}
		count++
		d := ctx.Directive
		if count > 1 || d == nil || ctx.GovernanceRevision == nil || d.GovernanceRevision == nil || *d.GovernanceRevision != *ctx.GovernanceRevision || ctx.ReadScope.GovernanceRevision == nil || *ctx.ReadScope.GovernanceRevision != *ctx.GovernanceRevision || ctx.Role != "actor" || ctx.ProjectionKind != "public" || ctx.ReadScope.Kind != "character" || ctx.ReadScope.Purpose != "character_response" || ctx.OutputAudience.Kind != "public_scene" || ctx.ReadScope.ObserverCharacterID != d.ObserverCharacterID || !relationshipCharacterID.MatchString(d.ObserverCharacterID) || !relationshipParticipant(ctx.OutputAudience.ParticipantCharacterIDs, d.ObserverCharacterID) || d.SchemaVersion != "1" || d.PolicyVersion != relationshipLearningPolicy || len(d.AllowedLayers) != 1 || d.AllowedLayers[0] != "l5_relationship" || d.MaxCandidates != 1 || item.Layer != "l5_relationship" || item.ObserverCharacterID != d.ObserverCharacterID || len(item.EvidenceGroupIDs) == 0 {
			return fmt.Errorf("relationship directive binding: %w", ErrInvalid)
		}
		g := *ctx.GovernanceRevision
		if !relationshipManifestValid(item.SourceManifest, g) {
			return fmt.Errorf("relationship candidate manifest: %w", ErrInvalid)
		}
		groups := make(map[string]int, len(ctx.Groups))
		for i, group := range ctx.Groups {
			if !relationshipGroupID.MatchString(group.GroupID) {
				return fmt.Errorf("relationship group identity: %w", ErrInvalid)
			}
			if _, exists := groups[group.GroupID]; exists {
				return fmt.Errorf("relationship duplicate group: %w", ErrInvalid)
			}
			groups[group.GroupID] = i
		}
		seen := map[string]bool{}
		refs := map[string]memory.SourceRef{}
		for _, id := range item.EvidenceGroupIDs {
			index, ok := groups[id]
			if !ok || seen[id] {
				return fmt.Errorf("relationship group selection: %w", ErrInvalid)
			}
			seen[id] = true
			group := ctx.Groups[index]
			if group.Completeness != "complete" || group.GovernanceRevision == nil || *group.GovernanceRevision != g || !relationshipManifestValid(group.SourceManifest, g) || len(group.SourceManifest.Sources) == 0 || !relationshipComponentsMatch(group.Components, group.SourceManifest, g) {
				return fmt.Errorf("relationship complete group closure: %w", ErrInvalid)
			}
			for _, ref := range group.SourceManifest.Sources {
				if prior, exists := refs[ref.SourceID]; exists && prior != ref {
					return fmt.Errorf("relationship conflicting sources: %w", ErrInvalid)
				}
				refs[ref.SourceID] = ref
			}
		}
		union := make([]memory.SourceRef, 0, len(refs))
		for _, ref := range refs {
			union = append(union, ref)
		}
		sort.Slice(union, func(i, j int) bool { return union[i].SourceID < union[j].SourceID })
		if len(union) != len(item.SourceManifest.Sources) {
			return fmt.Errorf("relationship source union size: %w", ErrInvalid)
		}
		for i := range union {
			if union[i] != item.SourceManifest.Sources[i] {
				return fmt.Errorf("relationship source union equality: %w", ErrInvalid)
			}
		}
	}
	if count > 0 && dialogues == 0 {
		return fmt.Errorf("relationship dialogue required: %w", ErrInvalid)
	}
	return nil
}
