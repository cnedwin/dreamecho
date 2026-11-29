package domain

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

const MaxSafeCounter uint64 = 9007199254740991

var (
	ErrInvalid             = errors.New("invalid world value or intent")
	ErrUnavailable         = errors.New("action is unavailable in current world")
	ErrUnjustifiedProposal = errors.New("proposal is not justified by Core action and rules")
	ErrOverflow            = errors.New("world counter overflow")
)
var suffixPattern = regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{26}$`)

func validID(v, kind string) bool {
	p := "de_" + kind + "_"
	return len(v) == len(p)+26 && v[:len(p)] == p && suffixPattern.MatchString(v[len(p):])
}
func safeSigned(v int64) bool { return v >= -int64(MaxSafeCounter) && v <= int64(MaxSafeCounter) }

// Intent is sealed: authoritative actions are derived from these typed player
// commands, never parsed from generated prose or a model's action claim.
type Intent interface{ isPlayerIntent() }
type SayIntent struct{ Text string }
type ChooseIntent struct{ DecisionPointID, OptionID string }
type UseItemIntent struct{ ItemID, TargetCharacterID string }
type ObserveIntent struct{ SceneID, HotspotID string }

// ExploreIntent is the canonical wire name. Observation is its internal action.
type ExploreIntent = ObserveIntent

func (SayIntent) isPlayerIntent()     {}
func (ChooseIntent) isPlayerIntent()  {}
func (UseItemIntent) isPlayerIntent() {}
func (ObserveIntent) isPlayerIntent() {}

type InventoryItem struct {
	ItemID   string
	Quantity uint64
}
type ChoiceOption struct {
	ID             string
	Available      bool
	RequiredItemID string
}
type DecisionPoint struct {
	ID       string
	Resolved bool
	Options  []ChoiceOption
}
type Hotspot struct {
	ID, SceneID string
	Visible     bool
}
type RelationshipMetric string

const (
	Trust    RelationshipMetric = "trust"
	Affinity RelationshipMetric = "affinity"
	Tension  RelationshipMetric = "tension"
)

func (m RelationshipMetric) valid() bool { return m == Trust || m == Affinity || m == Tension }

type RelationshipState struct {
	CharacterID string
	Metric      RelationshipMetric
	Value       int64
	Revision    uint64
}
type WorldState struct {
	SceneCatalog   []StoryScene
	DecisionScenes []StoryDecisionScene
	// V4-only fields are absent from every legacy state and public wire union.
	PresentationSceneID string
	SceneTransitions    []SceneTransitionRule
	Revision            uint64
	SceneID             string
	Inventory           []InventoryItem
	PresentCharacterIDs []string
	Decisions           []DecisionPoint
	Hotspots            []Hotspot
	Relationships       []RelationshipState
}
type ActionKind string

const (
	ActionSaid     ActionKind = "said"
	ActionChose    ActionKind = "chose"
	ActionUsedItem ActionKind = "used_item"
	ActionObserved ActionKind = "observed"
)

type Action struct {
	Kind                  ActionKind
	ObjectID, CharacterID string
}
type RelationshipRule struct {
	RuleID                       string
	Trigger                      ActionKind
	TriggerObjectID, CharacterID string
	Metric                       RelationshipMetric
	Delta, Minimum, Maximum      int64
}
type RelationshipProposal struct {
	RuleID, CharacterID string
	Metric              RelationshipMetric
	Delta               int64
}
type Proposal struct {
	PerformedActions    []Action
	RelationshipChanges []RelationshipProposal
}
type RelationshipChange struct {
	RuleID, CharacterID  string
	Metric               RelationshipMetric
	Before, After, Delta int64
	Revision             uint64
}
type RuleResult struct {
	SceneTransition     *SceneTransition
	State               WorldState
	Actions             []Action
	RelationshipChanges []RelationshipChange
}

func (w WorldState) validate() error {
	if validateSceneState(w) != nil {
		return ErrInvalid
	}
	if w.Revision > MaxSafeCounter || !validID(w.SceneID, "scene") || len(w.Inventory) > 1024 || len(w.PresentCharacterIDs) > 128 || len(w.Decisions) > 128 || len(w.Hotspots) > 1024 || len(w.Relationships) > 512 {
		return ErrInvalid
	}
	inventory := make(map[string]bool, len(w.Inventory))
	for _, i := range w.Inventory {
		if !validID(i.ItemID, "item") || i.Quantity > MaxSafeCounter || inventory[i.ItemID] {
			return ErrInvalid
		}
		inventory[i.ItemID] = true
	}
	characters := make(map[string]bool, len(w.PresentCharacterIDs))
	for _, c := range w.PresentCharacterIDs {
		if !validID(c, "character") || characters[c] {
			return ErrInvalid
		}
		characters[c] = true
	}
	decisions := make(map[string]bool, len(w.Decisions))
	options := make(map[string]bool)
	for _, d := range w.Decisions {
		if !validID(d.ID, "decisionpoint") || decisions[d.ID] || len(d.Options) == 0 || len(d.Options) > 128 {
			return ErrInvalid
		}
		decisions[d.ID] = true
		for _, o := range d.Options {
			if !validID(o.ID, "option") || options[o.ID] || (o.RequiredItemID != "" && !validID(o.RequiredItemID, "item")) {
				return ErrInvalid
			}
			options[o.ID] = true
		}
	}
	hotspots := make(map[string]bool, len(w.Hotspots))
	for _, h := range w.Hotspots {
		if !validID(h.ID, "item") || !validID(h.SceneID, "scene") || hotspots[h.ID] {
			return ErrInvalid
		}
		hotspots[h.ID] = true
	}
	relationships := make(map[string]bool, len(w.Relationships))
	for _, r := range w.Relationships {
		key := r.CharacterID + ":" + string(r.Metric)
		if !validID(r.CharacterID, "character") || !r.Metric.valid() || !safeSigned(r.Value) || r.Revision > MaxSafeCounter || relationships[key] {
			return ErrInvalid
		}
		relationships[key] = true
	}
	return nil
}
func (w WorldState) clone() WorldState {
	w.DecisionScenes = append([]StoryDecisionScene{}, w.DecisionScenes...)
	w.SceneCatalog = append([]StoryScene{}, w.SceneCatalog...)
	for i := range w.SceneCatalog {
		w.SceneCatalog[i].CharacterIDs = append([]string{}, w.SceneCatalog[i].CharacterIDs...)
	}
	w.SceneTransitions = append([]SceneTransitionRule(nil), w.SceneTransitions...)
	w.Inventory = append([]InventoryItem(nil), w.Inventory...)
	w.PresentCharacterIDs = append([]string(nil), w.PresentCharacterIDs...)
	w.Hotspots = append([]Hotspot(nil), w.Hotspots...)
	w.Relationships = append([]RelationshipState(nil), w.Relationships...)
	original := w.Decisions
	w.Decisions = make([]DecisionPoint, len(original))
	for n, d := range original {
		w.Decisions[n] = d
		w.Decisions[n].Options = append([]ChoiceOption(nil), d.Options...)
	}
	return w
}
func (w WorldState) hasItem(id string) bool {
	for _, i := range w.Inventory {
		if i.ItemID == id && i.Quantity > 0 {
			return true
		}
	}
	return false
}
func (w WorldState) hasCharacter(id string) bool {
	for _, c := range w.PresentCharacterIDs {
		if c == id {
			return true
		}
	}
	return false
}

func deriveAction(w *WorldState, intent Intent) (Action, error) {
	switch i := intent.(type) {
	case SayIntent:
		if !utf8.ValidString(i.Text) || utf8.RuneCountInString(i.Text) > 8192 || strings.TrimSpace(i.Text) == "" {
			return Action{}, ErrInvalid
		}
		return Action{Kind: ActionSaid}, nil
	case ChooseIntent:
		if !validID(i.DecisionPointID, "decisionpoint") || !validID(i.OptionID, "option") {
			return Action{}, ErrInvalid
		}
		for n, d := range w.Decisions {
			if d.ID != i.DecisionPointID {
				continue
			}
			if d.Resolved || !storyDecisionCurrent(*w, d.ID) {
				return Action{}, ErrUnavailable
			}
			for _, o := range d.Options {
				if o.ID != i.OptionID {
					continue
				}
				if !o.Available || (o.RequiredItemID != "" && !w.hasItem(o.RequiredItemID)) {
					return Action{}, ErrUnavailable
				}
				w.Decisions[n].Resolved = true
				return Action{Kind: ActionChose, ObjectID: o.ID}, nil
			}
		}
		return Action{}, ErrUnavailable
	case UseItemIntent:
		if !validID(i.ItemID, "item") || (i.TargetCharacterID != "" && !validID(i.TargetCharacterID, "character")) {
			return Action{}, ErrInvalid
		}
		if i.TargetCharacterID != "" && !w.hasCharacter(i.TargetCharacterID) {
			return Action{}, ErrUnavailable
		}
		for n, item := range w.Inventory {
			if item.ItemID == i.ItemID && item.Quantity > 0 {
				w.Inventory[n].Quantity--
				return Action{Kind: ActionUsedItem, ObjectID: i.ItemID, CharacterID: i.TargetCharacterID}, nil
			}
		}
		return Action{}, ErrUnavailable
	case ObserveIntent:
		if !validID(i.SceneID, "scene") || !validID(i.HotspotID, "item") {
			return Action{}, ErrInvalid
		}
		if w.SceneID != i.SceneID {
			return Action{}, ErrUnavailable
		}
		for _, h := range w.Hotspots {
			if h.ID == i.HotspotID && h.SceneID == i.SceneID && h.Visible {
				return Action{Kind: ActionObserved, ObjectID: h.ID}, nil
			}
		}
		return Action{}, ErrUnavailable
	default:
		return Action{}, ErrInvalid
	}
}
func validateRules(rules []RelationshipRule) error {
	if len(rules) > 128 {
		return ErrInvalid
	}
	seen := make(map[string]bool, len(rules))
	for _, r := range rules {
		kind := "item"
		if r.Trigger == ActionChose {
			kind = "option"
		} else if r.Trigger != ActionUsedItem && r.Trigger != ActionObserved {
			return ErrInvalid
		}
		if !validID(r.RuleID, "rule") || seen[r.RuleID] || !validID(r.TriggerObjectID, kind) || !validID(r.CharacterID, "character") || !r.Metric.valid() || !safeSigned(r.Minimum) || !safeSigned(r.Maximum) || !safeSigned(r.Delta) || r.Minimum > r.Maximum {
			return ErrInvalid
		}
		seen[r.RuleID] = true
	}
	return nil
}

// Evaluate validates a current authoritative snapshot and produces a new value.
// The adapter supplies only Core-approved rules and performs the version CAS,
// authorization, resource locks and event/ledger transaction outside the domain.
func Evaluate(before WorldState, intent Intent, proposal Proposal, rules []RelationshipRule) (RuleResult, error) {
	if e := before.validate(); e != nil {
		return RuleResult{}, e
	}
	if e := validateRules(rules); e != nil {
		return RuleResult{}, e
	}
	if len(proposal.PerformedActions) > 1 || len(proposal.RelationshipChanges) > 128 {
		return RuleResult{}, ErrUnjustifiedProposal
	}
	if before.Revision == MaxSafeCounter {
		return RuleResult{}, ErrOverflow
	}
	next := before.clone()
	action, e := deriveAction(&next, intent)
	if e != nil {
		return RuleResult{}, e
	}
	transition, sceneErr := applySceneAction(before, &next, action)
	if sceneErr != nil {
		return RuleResult{}, sceneErr
	}
	for _, claim := range proposal.PerformedActions {
		if claim != action {
			return RuleResult{}, ErrUnjustifiedProposal
		}
	}
	changes := make([]RelationshipChange, 0)
	for _, r := range rules {
		if r.Trigger != action.Kind || r.TriggerObjectID != action.ObjectID || (action.Kind == ActionUsedItem && action.CharacterID != r.CharacterID) {
			continue
		}
		index := -1
		state := RelationshipState{CharacterID: r.CharacterID, Metric: r.Metric}
		for n, v := range next.Relationships {
			if v.CharacterID == r.CharacterID && v.Metric == r.Metric {
				index = n
				state = v
				break
			}
		}
		if state.Value < r.Minimum || state.Value > r.Maximum {
			return RuleResult{}, ErrInvalid
		}
		value := state.Value + r.Delta
		if value < r.Minimum {
			value = r.Minimum
		}
		if value > r.Maximum {
			value = r.Maximum
		}
		delta := value - state.Value
		if delta == 0 {
			continue
		}
		if index < 0 && len(next.Relationships) >= 512 {
			return RuleResult{}, ErrInvalid
		}
		if state.Revision == MaxSafeCounter {
			return RuleResult{}, ErrOverflow
		}
		state.Revision++
		changes = append(changes, RelationshipChange{RuleID: r.RuleID, CharacterID: r.CharacterID, Metric: r.Metric, Before: state.Value, After: value, Delta: delta, Revision: state.Revision})
		state.Value = value
		if index < 0 {
			next.Relationships = append(next.Relationships, state)
		} else {
			next.Relationships[index] = state
		}
	}
	claims := make(map[string]bool, len(proposal.RelationshipChanges))
	for _, p := range proposal.RelationshipChanges {
		if claims[p.RuleID] {
			return RuleResult{}, ErrUnjustifiedProposal
		}
		claims[p.RuleID] = true
		matched := false
		for _, c := range changes {
			if p.RuleID == c.RuleID && p.CharacterID == c.CharacterID && p.Metric == c.Metric && p.Delta == c.Delta {
				matched = true
				break
			}
		}
		if !matched {
			return RuleResult{}, ErrUnjustifiedProposal
		}
	}
	next.Revision++
	return RuleResult{State: next, Actions: []Action{action}, RelationshipChanges: changes, SceneTransition: transition}, nil
}
