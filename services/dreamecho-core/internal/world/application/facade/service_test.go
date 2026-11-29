package facade_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"dreamecho.local/core/internal/world/application/facade"
	"dreamecho.local/core/internal/world/domain"
	"dreamecho.local/core/internal/world/ports"
)

func id(kind string) string { return "de_" + kind + "_" + strings.Repeat("0", 26) }
func testScope() facade.Scope {
	return facade.Scope{TenantID: id("tenant"), PrincipalID: id("principal"), Region: "world-test", InstanceID: id("instance"), BranchID: id("branch")}
}

type memoryRepository struct {
	state  domain.WorldState
	rules  []domain.RelationshipRule
	active string
	writes int
}

func (r *memoryRepository) LockBranch(context.Context, ports.Scope) (ports.BranchSnapshot, error) {
	return ports.BranchSnapshot{Revision: r.state.Revision, ActiveTurnID: r.active}, nil
}
func (r *memoryRepository) Read(context.Context, ports.Scope) (domain.WorldState, []domain.RelationshipRule, error) {
	return r.state, r.rules, nil
}
func (r *memoryRepository) Setup(_ context.Context, _ ports.Scope, w domain.WorldState, rules []domain.RelationshipRule) error {
	r.state = w
	r.rules = rules
	return nil
}
func (r *memoryRepository) SetActiveTurn(_ context.Context, _ ports.Scope, revision uint64, expected, next string) error {
	if r.state.Revision != revision || r.active != expected {
		return ports.ErrConflict
	}
	r.active = next
	return nil
}
func (r *memoryRepository) Commit(_ context.Context, _ ports.Scope, c ports.CommitRecord) error {
	if r.state.Revision != c.ExpectedRevision || r.active != c.TurnID {
		return ports.ErrConflict
	}
	r.state = c.Result.State
	r.active = ""
	r.writes++
	return nil
}
func fixture() facade.SetupCommand {
	return facade.SetupCommand{DevelopmentFixture: true, State: facade.WorldState{SceneID: id("scene"), PresentCharacterIDs: []string{id("character"), "de_character_" + strings.Repeat("1", 26)}, Inventory: []facade.InventoryItem{{ItemID: id("item"), Quantity: 1}}, Decisions: []facade.DecisionPoint{{ID: id("decisionpoint"), Options: []facade.ChoiceOption{{ID: id("option"), Available: true, RequiredItemID: id("item")}}}}, Hotspots: []facade.Hotspot{{ID: id("item"), SceneID: id("scene"), Visible: true}}, Relationships: []facade.RelationshipState{{CharacterID: id("character"), Metric: "trust", Value: 20}}}, Rules: []facade.RelationshipRule{{RuleID: id("rule"), Trigger: "used_item", TriggerObjectID: id("item"), CharacterID: id("character"), Metric: "trust", Delta: 5, Minimum: 0, Maximum: 100}}}
}
func TestFacadeKeepsDialogueClaimsNonAuthoritative(t *testing.T) {
	ctx := context.Background()
	r := &memoryRepository{}
	s := facade.NewService(r)
	scope := testScope()
	if err := s.Setup(ctx, scope, fixture()); err != nil {
		t.Fatal(err)
	}
	approved, err := s.ValidateAction(ctx, scope, facade.Intent{Kind: "say", Text: "I gave you the key and you trust me"}, facade.Proposal{})
	if err != nil {
		t.Fatal(err)
	}
	if approved.State().Inventory[0].Quantity != 1 || approved.State().Relationships[0].Value != 20 || approved.Actions()[0].Kind != "said" {
		t.Fatal("dialogue became a performed action")
	}
	_, err = s.ValidateAction(ctx, scope, facade.Intent{Kind: "say", Text: "I gave it"}, facade.Proposal{PerformedActions: []facade.Action{{Kind: "used_item", ObjectID: id("item"), CharacterID: id("character")}}})
	if !errors.Is(err, facade.ErrUnjustifiedProposal) {
		t.Fatalf("invented model action accepted: %v", err)
	}
	if r.writes != 0 {
		t.Fatal("validation persisted state")
	}
}
func TestFacadeApprovalIsScopedAndImmutableAndCommitsOnce(t *testing.T) {
	ctx := context.Background()
	r := &memoryRepository{}
	s := facade.NewService(r)
	scope := testScope()
	if err := s.Setup(ctx, scope, fixture()); err != nil {
		t.Fatal(err)
	}
	if err := s.SetActiveTurn(ctx, scope, 0, "", id("turn")); err != nil {
		t.Fatal(err)
	}
	approved, err := s.ValidateAction(ctx, scope, facade.Intent{Kind: "use_item", ItemID: id("item"), TargetCharacterID: id("character")}, facade.Proposal{})
	if err != nil {
		t.Fatal(err)
	}
	public := approved.State()
	public.Inventory[0].Quantity = 100
	public.Relationships[0].Value = 999
	public.Decisions[0].Options[0].Available = false
	c := facade.CommitCommand{ExpectedRevision: 0, TurnID: id("turn"), RunID: id("run"), EventID: id("event"), Approved: approved}
	foreign := scope
	foreign.BranchID = "de_branch_" + strings.Repeat("1", 26)
	if _, err = s.CommitApproved(ctx, foreign, c); !errors.Is(err, facade.ErrInvalid) {
		t.Fatalf("approval escaped scope: %v", err)
	}
	zero := c
	zero.Approved = facade.Approved{}
	if _, err = s.CommitApproved(ctx, scope, zero); !errors.Is(err, facade.ErrInvalid) {
		t.Fatalf("zero approval accepted: %v", err)
	}
	result, err := s.CommitApproved(ctx, scope, c)
	if err != nil {
		t.Fatal(err)
	}
	if result.AfterRevision != 1 || result.EventID != id("event") || r.state.Inventory[0].Quantity != 0 || r.state.Relationships[0].Value != 25 || !r.state.Decisions[0].Options[0].Available {
		t.Fatal("approved rule result was aliased or not committed")
	}
	if _, err = s.CommitApproved(ctx, scope, c); !errors.Is(err, facade.ErrConflict) {
		t.Fatalf("approval replay committed: %v", err)
	}
	if r.writes != 1 {
		t.Fatal("duplicate world commit")
	}
}
func TestFacadeRejectsUnknownIntentAndInvalidFixtureScope(t *testing.T) {
	ctx := context.Background()
	s := facade.NewService(&memoryRepository{})
	scope := testScope()
	if err := s.Setup(ctx, scope, fixture()); err != nil {
		t.Fatal(err)
	}
	for _, intent := range []facade.Intent{{Kind: "state_patch"}, {Kind: "say", Text: ""}, {Kind: "say", Text: "hi", ItemID: id("item")}} {
		if _, err := s.ValidateAction(ctx, scope, intent, facade.Proposal{}); !errors.Is(err, facade.ErrInvalid) {
			t.Fatalf("invalid intent accepted: %+v %v", intent, err)
		}
	}
	scope.PrincipalID = "untyped"
	if _, err := s.Read(ctx, scope); !errors.Is(err, facade.ErrInvalid) {
		t.Fatalf("invalid scope accepted: %v", err)
	}
}
func TestFacadePreservesLegacyTrustBoundsInSoleMetricAuthority(t *testing.T) {
	ctx := context.Background()
	s := facade.NewService(&memoryRepository{})
	scope := testScope()
	command := fixture()
	command.State.Relationships[0].Value = 10001
	if err := s.Setup(ctx, scope, command); !errors.Is(err, facade.ErrInvalid) {
		t.Fatalf("trust value exceeded retained D0 policy: %v", err)
	}
	command = fixture()
	command.Rules[0].Maximum = 10001
	if err := s.Setup(ctx, scope, command); !errors.Is(err, facade.ErrInvalid) {
		t.Fatalf("trust rule exceeded retained D0 policy: %v", err)
	}
}
func (r *memoryRepository) CreateInstance(ctx context.Context, s ports.Scope, _ string, w domain.WorldState, rules []domain.RelationshipRule) error {
	return r.Setup(ctx, s, w, rules)
}
func TestWorldCreationRequiresExplicitFixtureOrAuthorizedVersionReference(t *testing.T) {
	s := facade.NewService(&memoryRepository{})
	command := fixture()
	command.DevelopmentFixture = false
	if err := s.CreateInstance(context.Background(), testScope(), command); !errors.Is(err, facade.ErrInvalid) {
		t.Fatalf("unidentified fixture accepted: %v", err)
	}
	command.WorldVersionID = "sha256:" + strings.Repeat("a", 64)
	if err := s.CreateInstance(context.Background(), testScope(), command); !errors.Is(err, facade.ErrInvalid) {
		t.Fatalf("untyped version accepted: %v", err)
	}
}
