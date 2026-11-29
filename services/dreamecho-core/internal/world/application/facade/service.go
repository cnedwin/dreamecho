// Package facade exposes Core world commands and read projections. Private world
// domain objects stay inside this module; generated prose is never a state patch.
package facade

import (
	"context"
	"regexp"
	"strings"

	"dreamecho.local/core/internal/world/domain"
	"dreamecho.local/core/internal/world/ports"
)

var (
	ErrInvalid             = domain.ErrInvalid
	ErrUnavailable         = domain.ErrUnavailable
	ErrUnjustifiedProposal = domain.ErrUnjustifiedProposal
	ErrConflict            = ports.ErrConflict
	ErrNotFound            = ports.ErrNotFound
)

type Scope struct{ TenantID, PrincipalID, Region, InstanceID, BranchID string }
type BranchSnapshot struct {
	Revision     uint64
	ActiveTurnID string
}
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
type RelationshipState struct {
	CharacterID, Metric string
	Value               int64
	Revision            uint64
}
type StoryScene struct {
	SceneID      string
	CharacterIDs []string
}
type StoryDecisionScene struct{ DecisionPointID, SceneID string }
type WorldState struct {
	SceneCatalog        []StoryScene
	DecisionScenes      []StoryDecisionScene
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
type Intent struct{ Kind, Text, DecisionPointID, OptionID, ItemID, TargetCharacterID, SceneID, HotspotID string }
type Action struct{ Kind, ObjectID, CharacterID string }
type RelationshipProposal struct {
	RuleID, CharacterID, Metric string
	Delta                       int64
}
type Proposal struct {
	PerformedActions    []Action
	RelationshipChanges []RelationshipProposal
}
type SceneTransitionRule struct{ DecisionPointID, OptionID, FromSceneID, ToSceneID string }
type RelationshipRule struct {
	RuleID, Trigger, TriggerObjectID, CharacterID, Metric string
	Delta, Minimum, Maximum                               int64
}
type RelationshipChange struct {
	RuleID, CharacterID, Metric string
	Before, After, Delta        int64
	Revision                    uint64
}
type SetupCommand struct {
	// DevelopmentFixture explicitly identifies non-published internal story setup.
	DevelopmentFixture bool
	// WorldVersionID must come from a separately authorized Content facade.
	WorldVersionID string
	State          WorldState
	Rules          []RelationshipRule
}
type CommitCommand struct {
	ExpectedRevision       uint64
	TurnID, RunID, EventID string
	Approved               Approved
}
type CommitResult struct {
	AfterRevision uint64
	EventID       string
}
type Service struct {
	repository        ports.Repository
	publicationHasher ports.PublicationHasher
}

func NewService(repository ports.Repository) *Service { return &Service{repository: repository} }

// Approved is produced only by ValidateAction. Public projections always copy
// its private write set so a caller cannot change a validated result.
type Approved struct {
	owner         *Service
	scope         Scope
	before        uint64
	beforeScene   string
	beforePresent []string
	result        domain.RuleResult
}

func (a Approved) State() WorldState { return publicState(a.result.State) }
func (a Approved) Actions() []Action {
	out := make([]Action, len(a.result.Actions))
	for n, v := range a.result.Actions {
		out[n] = Action{string(v.Kind), v.ObjectID, v.CharacterID}
	}
	return out
}
func (a Approved) RelationshipChanges() []RelationshipChange {
	out := make([]RelationshipChange, len(a.result.RelationshipChanges))
	for n, v := range a.result.RelationshipChanges {
		out[n] = RelationshipChange{v.RuleID, v.CharacterID, string(v.Metric), v.Before, v.After, v.Delta, v.Revision}
	}
	return out
}

var suffix = regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{26}$`)

func typedID(value, kind string) bool {
	prefix := "de_" + kind + "_"
	return len(value) == len(prefix)+26 && strings.HasPrefix(value, prefix) && suffix.MatchString(value[len(prefix):])
}
func (s Scope) valid() bool {
	return typedID(s.TenantID, "tenant") && typedID(s.PrincipalID, "principal") && len(s.Region) > 0 && len(s.Region) <= 64 && typedID(s.InstanceID, "instance") && typedID(s.BranchID, "branch")
}
func (s Scope) port() ports.Scope {
	return ports.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}
}
func (s *Service) ready(scope Scope) bool { return s != nil && s.repository != nil && scope.valid() }
func (s *Service) LockBranch(ctx context.Context, scope Scope) (BranchSnapshot, error) {
	if !s.ready(scope) {
		return BranchSnapshot{}, ErrInvalid
	}
	b, err := s.repository.LockBranch(ctx, scope.port())
	return BranchSnapshot{b.Revision, b.ActiveTurnID}, err
}
func (s *Service) Read(ctx context.Context, scope Scope) (WorldState, error) {
	if !s.ready(scope) {
		return WorldState{}, ErrInvalid
	}
	w, _, err := s.repository.Read(ctx, scope.port())
	if err != nil {
		return WorldState{}, err
	}
	return publicState(w), nil
}

// Setup initializes only an empty private branch. Content authorization belongs
// to the caller; the player API must never accept this internal command's rules.
func (s *Service) Setup(ctx context.Context, scope Scope, command SetupCommand) error {
	if !s.ready(scope) {
		return ErrInvalid
	}
	state, rules, err := validatedSetup(command)
	if err != nil {
		return err
	}
	return s.repository.Setup(ctx, scope.port(), state, rules)
}

// CreateInstance owns private world identity creation. The principal must already
// exist. Development fixtures are explicit; a nonempty immutable version reference
// must have been authorized by Content before this internal command is invoked.
func (s *Service) CreateInstance(ctx context.Context, scope Scope, command SetupCommand) error {
	if !s.ready(scope) {
		return ErrInvalid
	}
	state, rules, err := validatedSetup(command)
	if err != nil {
		return err
	}
	return s.repository.CreateInstance(ctx, scope.port(), command.WorldVersionID, state, rules)
}
func validatedSetup(command SetupCommand) (domain.WorldState, []domain.RelationshipRule, error) {
	invalid := func() (domain.WorldState, []domain.RelationshipRule, error) {
		return domain.WorldState{}, nil, ErrInvalid
	}
	if command.State.Revision != 0 || len(command.State.PresentCharacterIDs) != 2 || (!command.DevelopmentFixture && command.WorldVersionID == "") || (command.WorldVersionID != "" && !typedID(command.WorldVersionID, "version")) {
		return invalid()
	}
	state := privateState(command.State)
	rules := privateRules(command.Rules)
	if !metricPolicy(state, rules) {
		return invalid()
	}
	if _, err := domain.Evaluate(state, domain.SayIntent{Text: "validate private story setup"}, domain.Proposal{}, rules); err != nil {
		return domain.WorldState{}, nil, err
	}
	present := map[string]bool{}
	for _, character := range state.PresentCharacterIDs {
		present[character] = true
	}
	for _, rule := range rules {
		if !present[rule.CharacterID] {
			return invalid()
		}
	}
	for _, relationship := range state.Relationships {
		if !present[relationship.CharacterID] || relationship.Revision != 0 {
			return invalid()
		}
	}
	return state, rules, nil
}
func (s *Service) SetActiveTurn(ctx context.Context, scope Scope, revision uint64, expectedTurnID, newTurnID string) error {
	if !s.ready(scope) || revision > domain.MaxSafeCounter || (expectedTurnID != "" && !typedID(expectedTurnID, "turn")) || (newTurnID != "" && !typedID(newTurnID, "turn")) {
		return ErrInvalid
	}
	return s.repository.SetActiveTurn(ctx, scope.port(), revision, expectedTurnID, newTurnID)
}
func (s *Service) ValidateAction(ctx context.Context, scope Scope, intent Intent, proposal Proposal) (Approved, error) {
	if !s.ready(scope) {
		return Approved{}, ErrInvalid
	}
	i, err := privateIntent(intent)
	if err != nil {
		return Approved{}, err
	}
	state, rules, err := s.repository.Read(ctx, scope.port())
	if err != nil {
		return Approved{}, err
	}
	if !metricPolicy(state, rules) {
		return Approved{}, ErrInvalid
	}
	p := domain.Proposal{}
	for _, a := range proposal.PerformedActions {
		p.PerformedActions = append(p.PerformedActions, domain.Action{Kind: domain.ActionKind(a.Kind), ObjectID: a.ObjectID, CharacterID: a.CharacterID})
	}
	for _, r := range proposal.RelationshipChanges {
		p.RelationshipChanges = append(p.RelationshipChanges, domain.RelationshipProposal{RuleID: r.RuleID, CharacterID: r.CharacterID, Metric: domain.RelationshipMetric(r.Metric), Delta: r.Delta})
	}
	result, err := domain.Evaluate(state, i, p, rules)
	if err != nil {
		return Approved{}, err
	}
	return Approved{owner: s, scope: scope, before: state.Revision, beforeScene: state.SceneID, beforePresent: append([]string(nil), state.PresentCharacterIDs...), result: result}, nil
}
func (s *Service) CommitApproved(ctx context.Context, scope Scope, c CommitCommand) (CommitResult, error) {
	a := c.Approved
	if !s.ready(scope) || a.owner != s || a.scope != scope || a.before != c.ExpectedRevision || !typedID(c.TurnID, "turn") || !typedID(c.RunID, "run") || !typedID(c.EventID, "event") {
		return CommitResult{}, ErrInvalid
	}
	if err := s.repository.Commit(ctx, scope.port(), ports.CommitRecord{ExpectedRevision: c.ExpectedRevision, TurnID: c.TurnID, RunID: c.RunID, EventID: c.EventID, Result: a.result}); err != nil {
		return CommitResult{}, err
	}
	return CommitResult{AfterRevision: a.result.State.Revision, EventID: c.EventID}, nil
}
func privateIntent(i Intent) (domain.Intent, error) {
	// Reject irrelevant fields instead of silently interpreting an ambiguous command.
	clean := i
	clean.Kind = ""
	switch i.Kind {
	case "say":
		clean.Text = ""
		if clean != (Intent{}) {
			return nil, ErrInvalid
		}
		return domain.SayIntent{Text: i.Text}, nil
	case "choose":
		clean.DecisionPointID = ""
		clean.OptionID = ""
		if clean != (Intent{}) {
			return nil, ErrInvalid
		}
		return domain.ChooseIntent{DecisionPointID: i.DecisionPointID, OptionID: i.OptionID}, nil
	case "use_item":
		clean.ItemID = ""
		clean.TargetCharacterID = ""
		if clean != (Intent{}) {
			return nil, ErrInvalid
		}
		return domain.UseItemIntent{ItemID: i.ItemID, TargetCharacterID: i.TargetCharacterID}, nil
	case "explore":
		clean.SceneID = ""
		clean.HotspotID = ""
		if clean != (Intent{}) {
			return nil, ErrInvalid
		}
		return domain.ExploreIntent{SceneID: i.SceneID, HotspotID: i.HotspotID}, nil
	default:
		return nil, ErrInvalid
	}
}
func privateRules(rules []RelationshipRule) []domain.RelationshipRule {
	out := make([]domain.RelationshipRule, len(rules))
	for n, r := range rules {
		out[n] = domain.RelationshipRule{RuleID: r.RuleID, Trigger: domain.ActionKind(r.Trigger), TriggerObjectID: r.TriggerObjectID, CharacterID: r.CharacterID, Metric: domain.RelationshipMetric(r.Metric), Delta: r.Delta, Minimum: r.Minimum, Maximum: r.Maximum}
	}
	return out
}
func privateState(w WorldState) domain.WorldState {
	out := domain.WorldState{Revision: w.Revision, SceneID: w.SceneID, PresentCharacterIDs: append([]string(nil), w.PresentCharacterIDs...)}
	for _, c := range w.SceneCatalog {
		out.SceneCatalog = append(out.SceneCatalog, domain.StoryScene{SceneID: c.SceneID, CharacterIDs: append([]string{}, c.CharacterIDs...)})
	}
	for _, b := range w.DecisionScenes {
		out.DecisionScenes = append(out.DecisionScenes, domain.StoryDecisionScene{DecisionPointID: b.DecisionPointID, SceneID: b.SceneID})
	}
	out.PresentationSceneID = w.PresentationSceneID
	for _, r := range w.SceneTransitions {
		out.SceneTransitions = append(out.SceneTransitions, domain.SceneTransitionRule{DecisionPointID: r.DecisionPointID, OptionID: r.OptionID, FromSceneID: r.FromSceneID, ToSceneID: r.ToSceneID})
	}
	for _, i := range w.Inventory {
		out.Inventory = append(out.Inventory, domain.InventoryItem{ItemID: i.ItemID, Quantity: i.Quantity})
	}
	for _, d := range w.Decisions {
		next := domain.DecisionPoint{ID: d.ID, Resolved: d.Resolved}
		for _, o := range d.Options {
			next.Options = append(next.Options, domain.ChoiceOption{ID: o.ID, Available: o.Available, RequiredItemID: o.RequiredItemID})
		}
		out.Decisions = append(out.Decisions, next)
	}
	for _, h := range w.Hotspots {
		out.Hotspots = append(out.Hotspots, domain.Hotspot{ID: h.ID, SceneID: h.SceneID, Visible: h.Visible})
	}
	for _, r := range w.Relationships {
		out.Relationships = append(out.Relationships, domain.RelationshipState{CharacterID: r.CharacterID, Metric: domain.RelationshipMetric(r.Metric), Value: r.Value, Revision: r.Revision})
	}
	return out
}
func publicState(w domain.WorldState) WorldState {
	out := WorldState{Revision: w.Revision, SceneID: w.SceneID, PresentCharacterIDs: append([]string(nil), w.PresentCharacterIDs...)}
	for _, c := range w.SceneCatalog {
		out.SceneCatalog = append(out.SceneCatalog, StoryScene{SceneID: c.SceneID, CharacterIDs: append([]string{}, c.CharacterIDs...)})
	}
	for _, b := range w.DecisionScenes {
		out.DecisionScenes = append(out.DecisionScenes, StoryDecisionScene{DecisionPointID: b.DecisionPointID, SceneID: b.SceneID})
	}
	out.PresentationSceneID = w.PresentationSceneID
	for _, r := range w.SceneTransitions {
		out.SceneTransitions = append(out.SceneTransitions, SceneTransitionRule{DecisionPointID: r.DecisionPointID, OptionID: r.OptionID, FromSceneID: r.FromSceneID, ToSceneID: r.ToSceneID})
	}
	for _, i := range w.Inventory {
		out.Inventory = append(out.Inventory, InventoryItem{i.ItemID, i.Quantity})
	}
	for _, d := range w.Decisions {
		next := DecisionPoint{ID: d.ID, Resolved: d.Resolved}
		for _, o := range d.Options {
			next.Options = append(next.Options, ChoiceOption{o.ID, o.Available, o.RequiredItemID})
		}
		out.Decisions = append(out.Decisions, next)
	}
	for _, h := range w.Hotspots {
		out.Hotspots = append(out.Hotspots, Hotspot{h.ID, h.SceneID, h.Visible})
	}
	for _, r := range w.Relationships {
		out.Relationships = append(out.Relationships, RelationshipState{r.CharacterID, string(r.Metric), r.Value, r.Revision})
	}
	return out
}

// Trust keeps the D0 score range when moving to the general metric authority.
func metricPolicy(state domain.WorldState, rules []domain.RelationshipRule) bool {
	for _, r := range state.Relationships {
		if r.Metric == domain.Trust && (r.Value < -10000 || r.Value > 10000) {
			return false
		}
	}
	for _, r := range rules {
		if r.Metric == domain.Trust && (r.Minimum < -10000 || r.Maximum > 10000) {
			return false
		}
	}
	return true
}
