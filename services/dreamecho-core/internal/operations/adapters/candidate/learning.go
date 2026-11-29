package candidate

import (
	"encoding/json"
	"strconv"
	"time"

	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
)

var _ core.CandidateLearningDecoder = (*Decoder)(nil)

func (d *Decoder) DecodeLearningCandidates(raw []byte, b core.CandidateBinding, sourceID string) ([]memory.LearningCandidate, error) {
	if _, err := d.DecodeCandidate(raw, b); err != nil {
		return nil, err
	}
	var aggregate Aggregate
	if json.Unmarshal(raw, &aggregate) != nil {
		return nil, core.ErrInvalid
	}
	out := []memory.LearningCandidate{}
	for actorIndex, actorRaw := range aggregate.ActorProposals {
		var actor actorProposal
		if json.Unmarshal(actorRaw, &actor) != nil {
			return nil, core.ErrInvalid
		}
		observer := aggregate.ActorReceipts[actorIndex].ObserverCharacterID
		for ordinal, rawItem := range actor.Items {
			var header struct{ Kind string }
			if json.Unmarshal(rawItem, &header) != nil {
				return nil, core.ErrInvalid
			}
			candidate := memory.LearningCandidate{CandidateID: memory.LearningCandidateID(sourceID, observer, strconv.Itoa(ordinal)), ObserverID: observer, ViewKind: "CHARACTER_PERSPECTIVE", Facet: "current_goal", Purpose: "character_response"}
			switch header.Kind {
			case "memory_candidate":
				var item struct {
					Layer, ObserverCharacterID, Summary string
					EvidenceGroupIDs                    []string
					SourceManifest                      memory.SourceManifest
				}
				if json.Unmarshal(rawItem, &item) != nil || item.ObserverCharacterID != observer {
					return nil, core.ErrInvalid
				}
				candidate.Layer = map[string]string{"l1_working": "L1", "l2_session": "L2", "l3_episodic": "L3", "l4_semantic": "L4", "l5_relationship": "L5"}[item.Layer]
				if candidate.Layer == "" {
					return nil, core.ErrInvalid
				}
				candidate.Summary = item.Summary
				candidate.EvidenceGroupIDs = item.EvidenceGroupIDs
				for _, ref := range item.SourceManifest.Sources {
					candidate.SourceIDs = append(candidate.SourceIDs, ref.SourceID)
				}
				if candidate.Layer == "L4" {
					candidate.IneligibleReason = "semantic_requires_profile_candidate"
				}
				if candidate.Layer == "L5" {
					candidate.Facet = "relationship_impression"
				}
			case "profile_candidate":
				var item struct {
					Fact struct {
						SubjectKind, Facet, Purpose         string
						Value                               json.RawMessage
						SourceRefs                          []memory.SourceRef
						SupportingEvidence, CounterEvidence []string
						ValidPeriod                         struct {
							StartsAt time.Time
							EndsAt   *time.Time
						}
					}
				}
				if json.Unmarshal(rawItem, &item) != nil {
					return nil, core.ErrInvalid
				}
				candidate.Layer = "L4"
				candidate.Facet = item.Fact.Facet
				candidate.Purpose = item.Fact.Purpose
				candidate.Value = item.Fact.Value
				candidate.ValidFrom = &item.Fact.ValidPeriod.StartsAt
				candidate.ValidUntil = item.Fact.ValidPeriod.EndsAt
				candidate.EvidenceGroupIDs = append(append([]string{}, item.Fact.SupportingEvidence...), item.Fact.CounterEvidence...)
				candidate.CounterEvidenceGroupIDs = uniqueLearningIDs(item.Fact.CounterEvidence)
				for _, ref := range item.Fact.SourceRefs {
					candidate.SourceIDs = append(candidate.SourceIDs, ref.SourceID)
				}
				candidate.ViewKind = map[string]string{"real_user": "ACCOUNT_PREFERENCE", "player_persona": "STORY_PERSONA", "character_perspective": "CHARACTER_PERSPECTIVE"}[item.Fact.SubjectKind]
				var value struct {
					Kind, Text, Choice string
					Boolean            *bool
				}
				if json.Unmarshal(item.Fact.Value, &value) != nil {
					return nil, core.ErrInvalid
				}
				candidate.Summary = string(item.Fact.Value)
				if value.Kind == "text" {
					candidate.Summary = value.Text
				}
			default:
				continue
			}
			// Shared groups and sources are sets; the model cannot multiply
			// confidence by repeating the same evidence identifier.
			candidate.SourceIDs = uniqueLearningIDs(candidate.SourceIDs)
			candidate.EvidenceGroupIDs = uniqueLearningIDs(candidate.EvidenceGroupIDs)
			if len(candidate.EvidenceGroupIDs) == 0 || len(candidate.SourceIDs) == 0 {
				continue
			}
			out = append(out, candidate)
		}
	}
	return out, nil
}

func uniqueLearningIDs(ids []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
