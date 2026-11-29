package facade

import (
	"context"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	world "dreamecho.local/core/internal/world/application/facade"
	"encoding/json"
	"sort"
	"strings"
)

// These helpers run only inside original accepted/committed Core transactions.
// They copy bodyless metadata from actual business values; no new fact writer,
// model call, source body, acquisition or observer permission is manufactured.
func (s *Service) recordAcceptedInteractionEvidence(ctx context.Context, v Scope, i Identity, intent world.Intent) error {
	store, ok := s.config.Store.(ports.InteractionEvidenceStore)
	if !ok {
		return ErrInvalid
	}
	before, err := s.config.World.Read(ctx, worldScope(v))
	if err != nil {
		return err
	}
	action := map[string]string{"say": "TEXT", "choose": "CHOICE", "explore": "EXPLORE", "use_item": "USE_ITEM"}[strings.ToLower(intent.Kind)]
	fact := domain.InteractionEvidenceFact{ActionType: action, BeforeSceneID: before.SceneID, PresentBefore: append([]string(nil), before.PresentCharacterIDs...), DecisionPointID: intent.DecisionPointID, ChoiceID: intent.OptionID, ItemID: intent.ItemID}
	return store.RegisterInteractionEvidenceFact(ctx, v, ownIdentity(i), fact)
}
func (s *Service) recordCommittedInteractionEvidence(ctx context.Context, v Scope, i Identity, bound CandidateBinding, intent world.Intent, state world.WorldState, presentation []byte, experiences []memory.CommittedExperienceCertificate, recent []memory.RecentExperienceResult) error {
	store, ok := s.config.Store.(ports.InteractionEvidenceStore)
	if !ok {
		return ErrInvalid
	}
	if bound.Identity != i {
		return ErrInconsistent
	}
	bindingJSON, err := json.Marshal(bound)
	if err != nil {
		return err
	}
	bindingJSON, err = canonical(bindingJSON)
	if err != nil {
		return err
	}
	type audience struct {
		Kind     string `json:"kind"`
		Observer string `json:"observerCharacterId"`
	}
	var plan struct {
		Cues []struct {
			Type     string   `json:"type"`
			Speaker  string   `json:"speakerCharacterId"`
			Audience audience `json:"audience"`
		} `json:"orderedCues"`
		Audience audience `json:"audience"`
	}
	if json.Unmarshal(presentation, &plan) != nil {
		return ErrInconsistent
	}
	speakers, private := map[string]bool{}, map[string]bool{}
	if plan.Audience.Kind == "private_character" {
		private[plan.Audience.Observer] = true
	}
	for _, cue := range plan.Cues {
		if cue.Type == "dialogue" {
			speakers[cue.Speaker] = true
			if cue.Audience.Kind == "private_character" {
				private[cue.Audience.Observer] = true
			}
		}
	}
	keys := func(values map[string]bool) []string {
		out := make([]string, 0, len(values))
		for key := range values {
			if key != "" {
				out = append(out, key)
			}
		}
		sort.Strings(out)
		return out
	}
	fact := domain.InteractionEvidenceFact{AfterSceneID: state.SceneID, PresentationSceneID: state.PresentationSceneID, PresentAfter: append([]string(nil), state.PresentCharacterIDs...), ApprovedSpeakers: keys(speakers), PrivateAudience: keys(private), KnowledgeAcquisitionState: "pending", PreparedBindingHash: hash(bindingJSON)}
	if intent.Kind == "use_item" {
		one := uint64(1)
		fact.Quantity = &one
	}
	observations := map[string]bool{}
	for _, experience := range experiences {
		if experience.TurnID != i.TurnID || experience.RunID != i.RunID {
			return ErrInconsistent
		}
		observations[experience.ObservationID] = true
	}
	fact.ObservedEventRefs = keys(observations)
	acquisitions := map[string]bool{}
	for _, result := range recent {
		if !observations[result.ObservationID] {
			return ErrInconsistent
		}
		for _, id := range result.AcquisitionIDs {
			acquisitions[id] = true
		}
	}
	if recent != nil {
		fact.KnowledgeAcquisitionState = "complete"
		for _, result := range recent {
			if result.Disposition == "held" {
				fact.KnowledgeAcquisitionState = "held"
			}
		}
		fact.KnowledgeAcquisitionRefs = keys(acquisitions)
	}
	// These are actual World observations; acquisition is reported separately
	// from its persisted Memory rows, never inferred from a cue or ReadScope.
	return store.RegisterInteractionEvidenceFact(ctx, v, ownIdentity(i), fact)
}
