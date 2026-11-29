package domain

import (
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrLearningInvalid = errors.New("invalid governed memory learning input")

const MaxLearningCandidates = 64
const MaxLearningEvidence = 128

// These snapshots come from Core's governed repository. Candidate JSON cannot
// supply acquisition, committed-origin or permission assertions.
type LearningEvidence struct {
	// Core repository proof only; never part of job/candidate/wire JSON.
	CommandOperationID                                            string `json:"-"`
	Source                                                        SourceRef
	ObservationID, AcquisitionID, OriginTurnID, OriginRunID, Kind string
	EventSequence                                                 uint64
	ObservedAt                                                    time.Time
	ValidUntil                                                    *time.Time
	Acquired, GenerationAllowed, Complete, CounterEvidence        bool
	EvidenceGroupID                                               string
}

type LearningCandidate struct {
	CandidateID, Layer, ObserverID, ViewKind, Facet, Purpose, Summary string
	EvidenceGroupIDs, SourceIDs                                       []string
	CounterEvidenceGroupIDs                                           []string
	ValidUntil                                                        *time.Time
	ValidFrom                                                         *time.Time
	Value                                                             json.RawMessage
	IneligibleReason                                                  string
}

type LearningSuppression struct {
	Facet, Purpose, SourceID string
	DisableFutureLearning    bool
	ConclusionEvidenceOnly   bool
}

type LearningPolicy struct {
	Version                                         string
	MinSemanticSources, MinRelationshipObservations int
	WorkingTTL, InferredTTL                         time.Duration
}

func DefaultLearningPolicy() LearningPolicy {
	return LearningPolicy{Version: "dreamecho.memory.learning.v1", MinSemanticSources: 2,
		MinRelationshipObservations: 2, WorkingTTL: 5 * time.Minute, InferredTTL: 30 * 24 * time.Hour}
}

func (p LearningPolicy) Valid() bool {
	return p.Version == "dreamecho.memory.learning.v1" && p.MinSemanticSources >= 1 && p.MinSemanticSources <= 32 &&
		p.MinRelationshipObservations >= 1 && p.MinRelationshipObservations <= 32 &&
		p.WorkingTTL >= time.Second && p.WorkingTTL <= 5*time.Minute &&
		p.InferredTTL >= time.Hour && p.InferredTTL <= 365*24*time.Hour
}

type LearningSnapshot struct {
	Scope                     Scope
	ObserverID, TurnID, RunID string
	Now, RunDeadline          time.Time
	Governance                Governance
	Evidence                  []LearningEvidence
	Suppressions              []LearningSuppression
}

type LearningDecision struct {
	CandidateID, MemoryID, FactID, Layer, ViewKind, Facet, Purpose string
	Disposition, Reason, EvidenceStatus                            string
	Summary                                                        string
	EvidenceGroupIDs, ObservationIDs, AcquisitionIDs               []string
	Sources                                                        []SourceRef
	ValidFrom                                                      time.Time
	ValidUntil                                                     *time.Time
	IndependentSources                                             int
	AnchorObservationID, AnchorAcquisitionID                       string
	EventSequence                                                  uint64
}

func learningIdentity(kind string, values ...string) string {
	h := sha256.Sum256([]byte(strings.Join(append([]string{"dreamecho.memory.learning.v1", kind}, values...), "\x00")))
	encoded := base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(h[:])
	return "de_" + kind + "_" + encoded[:26]
}

func learningID(value, kind string) bool { return PreferenceID(value, kind) }

func uniqueLearningValues(values []string, kind string, maximum int) ([]string, bool) {
	if len(values) < 1 || len(values) > maximum {
		return nil, false
	}
	seen := map[string]bool{}
	out := append([]string(nil), values...)
	for _, value := range out {
		if !learningID(value, kind) || seen[value] {
			return nil, false
		}
		seen[value] = true
	}
	sort.Strings(out)
	return out, true
}

// PlanLearning is a deterministic admission policy, not storage/send authority.
// All qualifiers remain in the referenced evidence groups; a summary alone is
// never an independent new observation or a real-account identity claim.
func PlanLearning(p LearningPolicy, s LearningSnapshot, c LearningCandidate) (LearningDecision, error) {
	d := LearningDecision{CandidateID: c.CandidateID, Layer: c.Layer, ViewKind: c.ViewKind,
		Facet: c.Facet, Purpose: c.Purpose, Disposition: "held", Reason: "insufficient_evidence"}
	if !p.Valid() || !learningID(s.Scope.TenantID, "tenant") || !learningID(s.Scope.PrincipalID, "principal") ||
		!learningID(s.Scope.InstanceID, "instance") || !learningID(s.Scope.BranchID, "branch") || len(s.Scope.Region) < 1 || len(s.Scope.Region) > 64 ||
		!learningID(s.ObserverID, "character") || c.ObserverID != s.ObserverID || !learningID(s.TurnID, "turn") || !learningID(s.RunID, "run") ||
		!learningID(c.CandidateID, "candidate") || s.Now.IsZero() || s.Governance.CutoffAt.IsZero() ||
		len(s.Evidence) > MaxLearningEvidence || !utf8.ValidString(c.Summary) || utf8.RuneCountInString(c.Summary) > 4096 || strings.TrimSpace(c.Summary) == "" ||
		len(c.Facet) < 1 || len(c.Facet) > 128 || (c.Purpose != "story_generation" && c.Purpose != "character_response") {
		return d, ErrLearningInvalid
	}
	if !s.Governance.LearningEnabled {
		d.Reason = "learning_disabled"
		return d, nil
	}
	if c.IneligibleReason == "semantic_requires_profile_candidate" || c.IneligibleReason == "unsupported_profile_value" {
		d.Disposition = "rejected"
		d.Reason = c.IneligibleReason
		return d, nil
	}
	if c.ViewKind != "STORY_PERSONA" && c.ViewKind != "CHARACTER_PERSPECTIVE" {
		d.Disposition = "rejected"
		d.Reason = "account_learning_requires_explicit_account_command"
		return d, nil
	}
	switch c.Layer {
	case "L1", "L2", "L3", "L4", "L5":
	default:
		return d, ErrLearningInvalid
	}
	if c.Layer == "L5" && c.ViewKind != "CHARACTER_PERSPECTIVE" {
		return d, ErrLearningInvalid
	}
	groups, ok := uniqueLearningValues(c.EvidenceGroupIDs, "evidencegroup", 32)
	if !ok {
		return d, ErrLearningInvalid
	}
	if len(c.CounterEvidenceGroupIDs) > 32 {
		return d, ErrLearningInvalid
	}
	sourceIDs, ok := uniqueLearningValues(c.SourceIDs, "source", 32)
	if !ok {
		return d, ErrLearningInvalid
	}
	sourceSet := map[string]bool{}
	groupSet := map[string]bool{}
	for _, id := range sourceIDs {
		sourceSet[id] = true
	}
	for _, id := range groups {
		groupSet[id] = true
	}
	for _, id := range c.CounterEvidenceGroupIDs {
		if !groupSet[id] {
			return d, ErrLearningInvalid
		}
	}
	for _, control := range s.Suppressions {
		if control.ConclusionEvidenceOnly {
			if (c.Layer == "L4" || c.Layer == "L5") && control.Purpose == c.Purpose && control.Facet == c.Facet && sourceSet[control.SourceID] {
				d.Reason = "profile_suppressed"
				return d, nil
			}
			continue
		}
		if control.Purpose == c.Purpose && (control.Facet == c.Facet || control.Facet == "*" || control.Facet == "all" || sourceSet[control.SourceID]) {
			d.Reason = "profile_suppressed"
			return d, nil
		}
	}
	bySource := map[string]SourceRef{}
	observations := map[string]bool{}
	acquisitions := map[string]bool{}
	selectedGroups := map[string]bool{}
	independent := map[string]bool{}
	primaryObservations := map[string]bool{}
	relationshipInteractions := map[string]bool{}
	conflicted := len(c.CounterEvidenceGroupIDs) > 0
	first := s.Now
	for _, basis := range s.Evidence {
		if !groupSet[basis.EvidenceGroupID] {
			continue
		}
		if !sourceSet[basis.Source.SourceID] {
			d.Reason = "incomplete_evidence_group"
			return d, nil
		}
		if !basis.Complete || !basis.Acquired || !basis.GenerationAllowed || basis.ObservedAt.IsZero() || basis.ObservedAt.After(s.Now) ||
			!learningID(basis.ObservationID, "observation") || !learningID(basis.AcquisitionID, "acquisition") ||
			basis.Source.SourceRevision < 1 || basis.Source.SourceRevision > PreferenceMaxCounter || !preferenceHash.MatchString(basis.Source.ContentHash) ||
			!learningEvidenceOriginAdmitted(basis) || basis.EventSequence > PreferenceMaxCounter {
			d.Reason = "evidence_not_currently_admitted"
			return d, nil
		}
		if prior, found := bySource[basis.Source.SourceID]; found && prior != basis.Source {
			return d, ErrLearningInvalid
		}
		bySource[basis.Source.SourceID] = basis.Source
		selectedGroups[basis.EvidenceGroupID] = true
		observations[basis.ObservationID] = true
		acquisitions[basis.AcquisitionID] = true
		// Derivatives, mirrored copies and repeated summaries from one turn are
		// one independent interaction, never multiple confirmations.
		if basis.Kind == "message" || basis.Kind == "event" {
			independent[basis.OriginTurnID] = true
		}
		if basis.Kind == "message" || basis.Kind == "event" || basis.Kind == "delivery" {
			primaryObservations[basis.ObservationID] = true
			relationshipInteractions[basis.OriginTurnID] = true
		}
		if basis.CommandOperationID == "" && learningID(basis.OriginTurnID, "turn") && learningID(basis.OriginRunID, "run") && (d.AnchorObservationID == "" || basis.ObservationID < d.AnchorObservationID) {
			d.AnchorObservationID = basis.ObservationID
			d.AnchorAcquisitionID = basis.AcquisitionID
			d.EventSequence = basis.EventSequence
		}
		if basis.CounterEvidence {
			conflicted = true
		}
		if basis.ObservedAt.Before(first) {
			first = basis.ObservedAt
		}
	}
	if len(bySource) != len(sourceSet) || len(selectedGroups) != len(groupSet) {
		d.Reason = "incomplete_evidence_group"
		return d, nil
	}
	d.IndependentSources = len(independent)
	if c.ValidUntil != nil && !c.ValidUntil.After(s.Now) {
		d.Reason = "evidence_expired"
		return d, nil
	}
	if c.Layer == "L4" && len(independent) < p.MinSemanticSources {
		return d, nil
	}
	if c.Layer == "L5" && len(relationshipInteractions) < p.MinRelationshipObservations {
		return d, nil
	}
	if c.Layer == "L5" && len(observations) > 32 {
		d.Reason = "observation_budget_exceeded"
		return d, nil
	}
	if (c.Layer == "L3" || c.Layer == "L5") && len(primaryObservations) == 0 {
		d.Reason = "summary_is_not_an_observation"
		return d, nil
	}
	if conflicted && c.Layer == "L4" {
		d.Reason = "counterevidence_requires_resolution"
		d.EvidenceStatus = "conflicted"
		return d, nil
	}
	until := s.Now.Add(p.InferredTTL)
	if c.Layer == "L1" {
		if s.RunDeadline.IsZero() || !s.Now.Before(s.RunDeadline) {
			d.Reason = "run_expired"
			return d, nil
		}
		until = s.Now.Add(p.WorkingTTL)
		if s.RunDeadline.Before(until) {
			until = s.RunDeadline
		}
	}
	// Layer policy can shorten a source lease but can never extend it.
	for _, basis := range s.Evidence {
		if groupSet[basis.EvidenceGroupID] && basis.ValidUntil != nil && basis.ValidUntil.Before(until) {
			until = *basis.ValidUntil
		}
	}
	if c.ValidUntil != nil && c.ValidUntil.Before(until) {
		until = *c.ValidUntil
	}
	if c.ValidFrom != nil && c.ValidFrom.After(first) {
		first = *c.ValidFrom
	}
	if !until.After(first) || !until.After(s.Now) {
		d.Reason = "effective_period_outside_policy"
		return d, nil
	}
	d.ValidFrom = first
	d.ValidUntil = &until
	d.Summary = c.Summary
	d.EvidenceGroupIDs = groups
	for _, id := range sourceIDs {
		d.Sources = append(d.Sources, bySource[id])
	}
	for id := range observations {
		d.ObservationIDs = append(d.ObservationIDs, id)
	}
	sort.Strings(d.ObservationIDs)
	for id := range acquisitions {
		d.AcquisitionIDs = append(d.AcquisitionIDs, id)
	}
	sort.Strings(d.AcquisitionIDs)
	d.MemoryID = learningIdentity("memory", s.Scope.TenantID, s.Scope.PrincipalID, s.Scope.Region, s.Scope.InstanceID, s.Scope.BranchID, s.ObserverID, c.CandidateID, c.Layer, p.Version)
	if c.Layer == "L4" {
		d.FactID = learningIdentity("fact", d.MemoryID, c.ViewKind, c.Facet)
	}
	d.EvidenceStatus = "inferred"
	if c.Layer == "L3" {
		d.EvidenceStatus = "observed"
	}
	d.Disposition = "accepted"
	d.Reason = "governed_committed_evidence"
	return d, nil
}
