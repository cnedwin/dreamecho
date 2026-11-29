package facade

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	interactionports "dreamecho.local/core/internal/interaction/ports"
	memory "dreamecho.local/core/internal/memory/application/facade"
	memorydomain "dreamecho.local/core/internal/memory/domain"
	memoryports "dreamecho.local/core/internal/memory/ports"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	world "dreamecho.local/core/internal/world/application/facade"
	worlddomain "dreamecho.local/core/internal/world/domain"
	worldports "dreamecho.local/core/internal/world/ports"
	"dreamecho.local/core/platform/wire"
)

// These detached fixtures exercise Core binding logic, not a database grant or
// a caller-mintable admission. Actual SQL/RLS/transactions are separate tests.
func choiceAdmissionFixture(t *testing.T) (Scope, EntryAdmission, memory.PlaytestIngress, world.WorldState, []world.PrivatePlaytestChoiceBinding, memory.SourceManifest) {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "contracts/examples/policies/PrivateAuthoredChoiceGoldenCorpus.json"))
	if err != nil {
		t.Fatal(err)
	}
	var gold struct {
		ExpectedProjectionV2                                             json.RawMessage
		ExpectedProjectionHash, ExpectedCastHash, ExpectedCapabilityHash string
	}
	if json.Unmarshal(raw, &gold) != nil {
		t.Fatal("invalid golden")
	}
	projection, err := canonical(gold.ExpectedProjectionV2)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Scene struct {
			SceneID         string
			AuthoredChoices []content.AuthoredChoiceTemplate
		}
		Characters []struct{ CharacterID string }
	}
	if json.Unmarshal(projection, &body) != nil {
		t.Fatal("invalid projection")
	}
	metaRaw, err := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/PrivatePlaytestGrantMetadata.json"))
	if err != nil {
		t.Fatal(err)
	}
	var metadata content.PlaytestGrantMetadata
	if json.Unmarshal(metaRaw, &metadata) != nil {
		t.Fatal("invalid metadata")
	}
	metadata.Version.CompilerPolicy = content.PlaytestProjectionPolicyV2
	metadata.Version.ProjectionHash = gold.ExpectedProjectionHash
	metadata.Version.CastHash = gold.ExpectedCastHash
	metadata.Version.CapabilityHash = gold.ExpectedCapabilityHash
	scope, _, _ := playtestIdentityFixture()
	scope.InstanceID = "de_instance_00000000000000000000000001"
	scope.BranchID = "de_branch_00000000000000000000000001"
	gate := &PrivatePlaytestGate{}
	proof := &entryAdmissionProof{gate: gate, scope: scope, grantID: metadata.GrantID}
	proof.grant.Metadata = metadata
	origin, _ := json.Marshal(map[string]any{"kind": "private_playtest_content", "grantId": metadata.GrantID, "issuedGrantRevision": 1, "version": playtestVersion(metadata.Version)})
	proof.binding = world.EntryBinding{Kind: "private_playtest", ContentVersion: metadata.Version.ContentVersion, IngressSourceID: "de_source_00000000000000000000000001", IngressContentHash: gold.ExpectedProjectionHash, OriginJSON: origin}
	ref := memory.SourceRef{SourceID: proof.binding.IngressSourceID, SourceRevision: 1, ContentHash: gold.ExpectedProjectionHash}
	cast := []string{body.Characters[0].CharacterID, body.Characters[1].CharacterID}
	ingress := memory.PlaytestIngress{Source: ref, OriginJSON: origin, ProjectionJSON: projection, SceneID: body.Scene.SceneID, CharacterIDs: cast}
	manifest := memory.SourceManifest{ManifestHash: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Sources: []memory.SourceRef{ref}}
	state := world.WorldState{Revision: 7, SceneID: body.Scene.SceneID, PresentCharacterIDs: append([]string(nil), cast...)}
	template := body.Scene.AuthoredChoices[0]
	point := world.DecisionPoint{ID: template.DecisionPointID}
	for n := len(template.Options) - 1; n >= 0; n-- {
		point.Options = append(point.Options, world.ChoiceOption{ID: template.Options[n].OptionID, Available: true})
	}
	state.Decisions = []world.DecisionPoint{point}
	bindings := []world.PrivatePlaytestChoiceBinding{{DecisionPointID: point.ID, SceneID: state.SceneID}}
	return scope, EntryAdmission{proof}, ingress, state, bindings, manifest
}

func TestAuthoredChoiceAdmissionBindsSavedSourceAndPreservesAuthorOptionOrder(t *testing.T) {
	scope, entry, ingress, state, bindings, manifest := choiceAdmissionFixture(t)
	got, err := validateApprovedPrivateChoices(scope, entry, ingress, state, bindings, &manifest)
	if err != nil || len(got) != 1 {
		t.Fatal("valid governed template rejected", err)
	}
	var body struct {
		Scene struct {
			AuthoredChoices []content.AuthoredChoiceTemplate
		}
	}
	if json.Unmarshal(ingress.ProjectionJSON, &body) != nil {
		t.Fatal("invalid fixture")
	}
	template := body.Scene.AuthoredChoices[0]
	if got[0].DecisionPointID != template.DecisionPointID || got[0].SceneID != state.SceneID || got[0].Source != ingress.Source || !got[0].ValidUntil.Equal(entry.proof.grant.Metadata.ExpiresAt) {
		t.Fatal("actual entry/grant/source identity lost")
	}
	for n, o := range got[0].Options {
		if o.OptionID != template.Options[n].OptionID || o.Label != template.Options[n].Label {
			t.Fatal("source array order/label changed")
		}
	}
	state.PresentCharacterIDs = []string{state.PresentCharacterIDs[1], state.PresentCharacterIDs[0]}
	state.Decisions[0].Resolved = true
	closed, err := validateApprovedPrivateChoices(scope, entry, ingress, state, bindings, &manifest)
	if err != nil || !reflect.DeepEqual(closed, got) {
		t.Fatal("resolved choice lost policy template or roster was treated as ordered", err)
	}
	got[0].Options[0].Label = "caller mutation"
	if string(ingress.ProjectionJSON) == "caller mutation" || closed[0].Options[0].Label == "caller mutation" {
		t.Fatal("returned options share mutable authority")
	}
}

func TestAuthoredChoiceAdmissionRejectsSourceSceneRosterAndRuntimeSetMismatch(t *testing.T) {
	for name, mutate := range map[string]func(*Scope, *EntryAdmission, *memory.PlaytestIngress, *world.WorldState, *[]world.PrivatePlaytestChoiceBinding){
		"foreign_scope": func(s *Scope, _ *EntryAdmission, _ *memory.PlaytestIngress, _ *world.WorldState, _ *[]world.PrivatePlaytestChoiceBinding) {
			s.PrincipalID = "de_principal_00000000000000000000000009"
		},
		"missing_proof": func(_ *Scope, a *EntryAdmission, _ *memory.PlaytestIngress, _ *world.WorldState, _ *[]world.PrivatePlaytestChoiceBinding) {
			a.proof = nil
		},
		"wrong_source": func(_ *Scope, _ *EntryAdmission, i *memory.PlaytestIngress, _ *world.WorldState, _ *[]world.PrivatePlaytestChoiceBinding) {
			i.Source.SourceID = "de_source_00000000000000000000000009"
		},
		"wrong_revision": func(_ *Scope, _ *EntryAdmission, i *memory.PlaytestIngress, _ *world.WorldState, _ *[]world.PrivatePlaytestChoiceBinding) {
			i.Source.SourceRevision = 2
		},
		"wrong_hash": func(_ *Scope, _ *EntryAdmission, i *memory.PlaytestIngress, _ *world.WorldState, _ *[]world.PrivatePlaytestChoiceBinding) {
			i.Source.ContentHash = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		},
		"projection_mutation": func(_ *Scope, _ *EntryAdmission, i *memory.PlaytestIngress, _ *world.WorldState, _ *[]world.PrivatePlaytestChoiceBinding) {
			i.ProjectionJSON = append(i.ProjectionJSON, ' ')
		},
		"wrong_origin": func(_ *Scope, _ *EntryAdmission, i *memory.PlaytestIngress, _ *world.WorldState, _ *[]world.PrivatePlaytestChoiceBinding) {
			i.OriginJSON = []byte(`{}`)
		},
		"wrong_scene": func(_ *Scope, _ *EntryAdmission, _ *memory.PlaytestIngress, w *world.WorldState, _ *[]world.PrivatePlaytestChoiceBinding) {
			w.SceneID = "de_scene_00000000000000000000000009"
		},
		"foreign_actor": func(_ *Scope, _ *EntryAdmission, _ *memory.PlaytestIngress, w *world.WorldState, _ *[]world.PrivatePlaytestChoiceBinding) {
			w.PresentCharacterIDs[1] = "de_character_00000000000000000000000009"
		},
		"duplicate_actor": func(_ *Scope, _ *EntryAdmission, _ *memory.PlaytestIngress, w *world.WorldState, _ *[]world.PrivatePlaytestChoiceBinding) {
			w.PresentCharacterIDs[1] = w.PresentCharacterIDs[0]
		},
		"missing_binding": func(_ *Scope, _ *EntryAdmission, _ *memory.PlaytestIngress, _ *world.WorldState, b *[]world.PrivatePlaytestChoiceBinding) {
			*b = nil
		},
		"foreign_binding_scene": func(_ *Scope, _ *EntryAdmission, _ *memory.PlaytestIngress, _ *world.WorldState, b *[]world.PrivatePlaytestChoiceBinding) {
			(*b)[0].SceneID = "de_scene_00000000000000000000000009"
		},
		"foreign_decision": func(_ *Scope, _ *EntryAdmission, _ *memory.PlaytestIngress, w *world.WorldState, _ *[]world.PrivatePlaytestChoiceBinding) {
			w.Decisions[0].ID = "de_decisionpoint_00000000000000000000000009"
		},
		"missing_option": func(_ *Scope, _ *EntryAdmission, _ *memory.PlaytestIngress, w *world.WorldState, _ *[]world.PrivatePlaytestChoiceBinding) {
			w.Decisions[0].Options = w.Decisions[0].Options[:1]
		},
		"extra_option": func(_ *Scope, _ *EntryAdmission, _ *memory.PlaytestIngress, w *world.WorldState, _ *[]world.PrivatePlaytestChoiceBinding) {
			w.Decisions[0].Options = append(w.Decisions[0].Options, world.ChoiceOption{ID: "de_option_00000000000000000000000009", Available: true})
		},
		"duplicate_option": func(_ *Scope, _ *EntryAdmission, _ *memory.PlaytestIngress, w *world.WorldState, _ *[]world.PrivatePlaytestChoiceBinding) {
			w.Decisions[0].Options[1].ID = w.Decisions[0].Options[0].ID
		},
		"conditional_option": func(_ *Scope, _ *EntryAdmission, _ *memory.PlaytestIngress, w *world.WorldState, _ *[]world.PrivatePlaytestChoiceBinding) {
			w.Decisions[0].Options[0].RequiredItemID = "de_item_00000000000000000000000009"
		},
		"unavailable_option": func(_ *Scope, _ *EntryAdmission, _ *memory.PlaytestIngress, w *world.WorldState, _ *[]world.PrivatePlaytestChoiceBinding) {
			w.Decisions[0].Options[0].Available = false
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, a, i, w, b, m := choiceAdmissionFixture(t)
			mutate(&s, &a, &i, &w, &b)
			got, err := validateApprovedPrivateChoices(s, a, i, w, b, &m)
			if err == nil || len(got) != 0 {
				t.Fatal("mismatch returned public template", err)
			}
		})
	}
}

func TestAuthoredChoiceAdmissionRequiresSealedManifestMembershipWithoutAppending(t *testing.T) {
	s, a, i, w, b, m := choiceAdmissionFixture(t)
	if got, err := validateApprovedPrivateChoices(s, a, i, w, b, nil); err != nil || len(got) != 1 {
		t.Fatal("quote/accept pre-context rejected", err)
	}
	for _, kind := range []string{"missing", "revision", "hash", "duplicate"} {
		t.Run(kind, func(t *testing.T) {
			changed := m
			changed.Sources = append([]memory.SourceRef(nil), m.Sources...)
			switch kind {
			case "missing":
				changed.Sources = nil
			case "revision":
				changed.Sources[0].SourceRevision++
			case "hash":
				changed.Sources[0].ContentHash = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
			case "duplicate":
				changed.Sources = append(changed.Sources, changed.Sources[0])
			}
			before := jsonHash(changed)
			got, err := validateApprovedPrivateChoices(s, a, i, w, b, &changed)
			if err == nil || len(got) != 0 || jsonHash(changed) != before {
				t.Fatal("missing source patched or accepted", err)
			}
		})
	}
}

func TestAuthoredChoicePresentationUsesCapturedEntryProofBeforeLaterBarriers(t *testing.T) {
	s, a, i, w, b, m := choiceAdmissionFixture(t)
	service := New(Config{EntryGate: a.proof.gate})
	command := PresentationCommand{ApprovedWorld: w, Manifest: m}
	// No World/Content/Identity service exists to acquire a second grant barrier.
	// V1 binding only uses the captured entry; V2 still needs actual body reads.
	a.proof.grant.Metadata.Version.CompilerPolicy = content.PlaytestProjectionPolicy
	if err := service.bindPresentationEntry(nil, s, a, &command); err != nil || command.ContentVersion != a.proof.binding.ContentVersion || command.EntryKind != "private_playtest" {
		t.Fatal("captured V1 binding reacquired grant or lost identity", err)
	}
	_ = i
	_ = b
	foreign := a
	copyProof := *a.proof
	foreign.proof = &copyProof
	foreign.proof.gate = &PrivatePlaytestGate{}
	if err := service.bindPresentationEntry(nil, s, foreign, &command); err == nil {
		t.Fatal("foreign gate proof accepted")
	}
}

type choiceAdmissionUOW struct{ calls int }

func (u *choiceAdmissionUOW) Within(ctx context.Context, _ Scope, fn func(context.Context) error) (Knowledge, error) {
	u.calls++
	err := fn(ctx)
	if err != nil {
		return KnownNotCommitted, err
	}
	return Committed, nil
}

type choiceAdmissionStore struct {
	ports.Store
	authority domain.Authority
}

func (s *choiceAdmissionStore) Authority(context.Context, Scope, bool) (domain.Authority, error) {
	return s.authority, nil
}

type choiceAdmissionMemory struct {
	memoryports.Repository
	locks int
}

func (r *choiceAdmissionMemory) LockGovernance(context.Context, memorydomain.Scope) (memorydomain.Governance, error) {
	r.locks++
	return memorydomain.Governance{}, nil
}
func (r *choiceAdmissionMemory) LockGovernanceMetadata(ctx context.Context, s memorydomain.Scope) (memorydomain.Governance, error) {
	return r.LockGovernance(ctx, s)
}

type choiceAdmissionWorld struct {
	worldports.Repository
	worldports.PlaytestRepository
	worldports.DiscoveryRepository
	scope Scope
	reads int
	state worlddomain.WorldState
}

func (r *choiceAdmissionWorld) ReadEntryBinding(context.Context, worldports.Scope) (worlddomain.EntryBinding, error) {
	return worlddomain.EntryBinding{Kind: "development_fixture", ContentVersion: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}, nil
}
func (r *choiceAdmissionWorld) LockBranch(context.Context, worldports.Scope) (worldports.BranchSnapshot, error) {
	return worldports.BranchSnapshot{Revision: 7}, nil
}
func (r *choiceAdmissionWorld) LocateBranch(context.Context, worldports.OwnerScope, string) (worldports.Scope, error) {
	return worldports.Scope(r.scope), nil
}
func (r *choiceAdmissionWorld) Read(context.Context, worldports.Scope) (worlddomain.WorldState, []worlddomain.RelationshipRule, error) {
	r.reads++
	return r.state, nil, nil
}

type choiceAdmissionOriginals struct {
	interactionports.Repository
	calls, after int
	original     interactionports.Accepted
}

func (r *choiceAdmissionOriginals) FindOriginal(context.Context, interactionports.Scope, string, string) (*interactionports.Accepted, error) {
	r.calls++
	if r.after > 0 && r.calls >= r.after {
		return &r.original, nil
	}
	return nil, nil
}

type choiceAdmissionPrice struct{ calls int }

func (p *choiceAdmissionPrice) Price(context.Context, Scope, world.Intent, []byte) (ServerPrice, error) {
	p.calls++
	return ServerPrice{}, ErrPricePolicy
}

func controlledChoiceCoordinator() (*Service, Scope, *choiceAdmissionPrice, *choiceAdmissionWorld, *choiceAdmissionOriginals) {
	scope, _, authority := playtestIdentityFixture()
	scope.InstanceID = "de_instance_00000000000000000000000001"
	scope.BranchID = "de_branch_00000000000000000000000001"
	w := &choiceAdmissionWorld{scope: scope}
	ws := world.NewService(w)
	gate := NewDisabledPrivatePlaytestGate(ws)
	price := &choiceAdmissionPrice{}
	originals := &choiceAdmissionOriginals{}
	s := New(Config{UnitOfWork: &choiceAdmissionUOW{}, Store: &choiceAdmissionStore{authority: authority}, Authority: &playtestIdentityVerifier{}, World: ws, Memory: memory.NewService(&choiceAdmissionMemory{}), Interaction: interaction.NewService(originals), Commerce: &commerce.Service{}, EntryGate: gate, PricePolicy: price, Now: func() time.Time { return authority.ProofExpiresAt.Add(-time.Minute) }})
	return s, scope, price, w, originals
}

func TestAuthoredChoiceFreshAcceptRejectsPolicyBeforePriceAndRetainsOriginalFirst(t *testing.T) {
	for _, peer := range []bool{false, true} {
		t.Run(map[bool]string{false: "fresh", true: "post_lock_peer_original"}[peer], func(t *testing.T) {
			s, scope, price, w, originals := controlledChoiceCoordinator()
			c := authoredChoiceRequestCommand(t, content.PlaytestProjectionPolicyV2, true)
			c.Identity = Identity{TurnID: "de_turn_00000000000000000000000001", RunID: "de_run_00000000000000000000000001", CommitKey: "de_commit_00000000000000000000000001"}
			c.IdempotencyKey = "reviewed-command"
			c.JobID = "job"
			c.AcceptedEventID = "event"
			c.Fence = 1
			var err error
			c.Identity.InputFingerprint, err = RequestFingerprint(scope, c)
			if err != nil {
				t.Fatal(err)
			}
			if peer {
				originals.after = 2
				originals.original = interactionports.Accepted{Identity: interactionports.Identity(c.Identity), OperationID: "original-peer"}
			}
			got, err := s.Accept(context.Background(), scope, c)
			if peer {
				if err != nil || got.Knowledge != Committed || got.Accepted.OperationID != "original-peer" {
					t.Fatal("fresh policy gate hid original", err)
				}
			} else {
				var problem DetailedPublicFailure
				if !errors.As(err, &problem) || problem.Status != 422 || got.Knowledge != KnownNotCommitted {
					t.Fatal("fresh V2 claim on legacy path not rejected", err)
				}
			}
			if price.calls != 0 || w.reads != 0 {
				t.Fatal("policy denial/original reached price or new legacy World validation")
			}
		})
	}
}

func TestAuthoredChoiceV1AcceptRetainsLegacyWorldAdmissionBehavior(t *testing.T) {
	s, scope, price, w, _ := controlledChoiceCoordinator()
	c := authoredChoiceRequestCommand(t, nil, false)
	c.Identity = Identity{TurnID: "de_turn_00000000000000000000000001", RunID: "de_run_00000000000000000000000001", CommitKey: "de_commit_00000000000000000000000001"}
	c.IdempotencyKey = "legacy-command"
	c.JobID = "job"
	c.AcceptedEventID = "event"
	c.Fence = 1
	c.Identity.InputFingerprint, _ = RequestFingerprint(scope, c)
	_, err := s.Accept(context.Background(), scope, c)
	if !errors.Is(err, ErrPricePolicy) || price.calls != 1 || w.reads != 0 {
		t.Fatal("V1 gained new World preflight or lost price behavior", err)
	}
}

type choiceAdmissionQuotes struct {
	calls, after, issued int
	body                 []byte
}

func (q *choiceAdmissionQuotes) InspectQuote(context.Context, Scope, string, []byte) ([]byte, error) {
	q.calls++
	if q.after > 0 && q.calls >= q.after {
		return q.body, nil
	}
	return nil, commerce.ErrNotFound
}
func (q *choiceAdmissionQuotes) IssueQuote(context.Context, Scope, string, []byte) ([]byte, error) {
	q.issued++
	return nil, ErrPricePolicy
}

func TestAuthoredChoiceQuoteRechecksPeerOriginalBeforeFreshPolicyAndPricing(t *testing.T) {
	for _, peer := range []bool{false, true} {
		t.Run(map[bool]string{false: "fresh_policy_denied", true: "post_lock_original"}[peer], func(t *testing.T) {
			s, scope, _, _, _ := controlledChoiceCoordinator()
			rawSchema, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/json-schema/dreamecho.schema.json"))
			if err != nil {
				t.Fatal(err)
			}
			validator, err := wire.NewValidator(rawSchema)
			if err != nil {
				t.Fatal(err)
			}
			quotes := &choiceAdmissionQuotes{body: []byte(`{"knownOriginal":true}`)}
			if peer {
				quotes.after = 3
			}
			p := NewPublicCore(PublicCoreConfig{Coordinator: s, World: s.config.World, Memory: s.config.Memory, UnitOfWork: s.config.UnitOfWork, Quotes: quotes, Validator: validator})
			body, _ := json.Marshal(map[string]any{"action": map[string]any{"branchId": scope.BranchID, "expectedWorldRevision": 7, "intent": map[string]any{"type": "say", "text": "Hello"}, "privatePlaytestCompilerPolicy": content.PlaytestProjectionPolicyV2}})
			r := PublicRequest{Body: body, IdempotencyKey: "quote-reviewed"}
			r.Subject.TenantID = scope.TenantID
			r.Subject.PrincipalID = scope.PrincipalID
			r.Subject.Region = scope.Region
			got, err := p.quote(context.Background(), r)
			if peer {
				if err != nil || got.Status != 201 || string(got.Body) != string(quotes.body) {
					t.Fatal("post-lock exact original lost", err)
				}
			} else {
				var problem DetailedPublicFailure
				if !errors.As(err, &problem) || problem.Status != 422 {
					t.Fatal("fresh quote policy did not deny", err)
				}
			}
			if quotes.issued != 0 {
				t.Fatal("quote issued before policy/current-source admission")
			}
		})
	}
}

func TestAuthoredChoiceFreshResolvedIntentIsConflictBeforeAnySourceOrPrice(t *testing.T) {
	s, scope, price, w, _ := controlledChoiceCoordinator()
	_, entry, _, state, _, _ := choiceAdmissionFixture(t)
	entry.proof.gate = s.config.EntryGate
	entry.proof.scope = scope
	state.Decisions[0].Resolved = true
	raw, _ := json.Marshal(state)
	if json.Unmarshal(raw, &w.state) != nil {
		t.Fatal("invalid World fixture")
	}
	intent := world.Intent{Kind: "choose", DecisionPointID: state.Decisions[0].ID, OptionID: state.Decisions[0].Options[0].ID}
	err := s.preflightPrivateChoice(context.Background(), scope, entry, content.PlaytestProjectionPolicyV2, intent)
	if !errors.Is(err, ErrConflict) || w.reads != 1 || price.calls != 0 {
		t.Fatal("known unavailable choice not classified as pre-price conflict", err)
	}
}
