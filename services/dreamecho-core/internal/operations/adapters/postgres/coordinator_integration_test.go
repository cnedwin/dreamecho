//go:build integration

package postgres_test

import (
	"context"
	"crypto/sha256"
	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	interactionDB "dreamecho.local/core/internal/interaction/adapters/postgres"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	memoryDB "dreamecho.local/core/internal/memory/adapters/postgres"
	memory "dreamecho.local/core/internal/memory/application/facade"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	worldDB "dreamecho.local/core/internal/world/adapters/postgres"
	worldPublicationHash "dreamecho.local/core/internal/world/adapters/publicationhash"
	world "dreamecho.local/core/internal/world/application/facade"
	worldDomain "dreamecho.local/core/internal/world/domain"
	worldPorts "dreamecho.local/core/internal/world/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func typed(kind, key string) string {
	h := sha256.Sum256([]byte(key))
	return "de_" + kind + "_" + hex.EncodeToString(h[:])[:26]
}
func digest(body string) string {
	h := sha256.Sum256([]byte(body))
	return "sha256:" + hex.EncodeToString(h[:])
}

type pricePolicy struct{ price core.ServerPrice }

func (p pricePolicy) Price(context.Context, core.Scope, world.Intent, []byte) (core.ServerPrice, error) {
	return p.price, nil
}

type candidateDecoder struct{}

// Component isolation uses a real contract-valid plan while the coordinator
// tests inject world proposal decoding. Native aggregate admission is verified
// independently; this fixture is not evidence of end-to-end model behavior.
type componentCompiler struct {
	validator *wire.Validator
	plan      []byte
}

func (c componentCompiler) ValidatePresentation(raw []byte) error {
	return c.validator.Validate("#/$defs/PresentationPlan", raw)
}
func (c componentCompiler) CompilePresentation(cmd core.PresentationCommand) (core.PresentationArtifact, error) {
	var plan map[string]any
	json.Unmarshal(c.plan, &plan)
	plan["runId"] = cmd.Identity.RunID
	plan["turnId"] = cmd.Identity.TurnID
	plan["locale"] = cmd.Locale
	plan["worldRevision"] = cmd.ApprovedWorld.Revision
	plan["sourceManifest"] = cmd.Manifest
	plan["governanceRevision"] = cmd.Manifest.GovernanceRevision
	plan["planId"] = strings.Replace(cmd.ReceiptID, "de_receipt_", "de_plan_", 1)
	plan["audience"] = map[string]any{"kind": "public_scene", "scope": map[string]any{"tenantId": cmd.Scope.TenantID, "instanceId": cmd.Scope.InstanceID, "branchId": cmd.Scope.BranchID}, "sceneId": cmd.ApprovedWorld.SceneID, "participantCharacterIds": cmd.ApprovedWorld.PresentCharacterIDs, "audienceRevision": 0}
	raw, _ := json.Marshal(plan)
	return core.PresentationArtifact{SourceID: strings.Replace(cmd.ReceiptID, "de_receipt_", "de_source_", 1), BodyHash: digest(string(raw)), JSON: raw}, nil
}

func (candidateDecoder) DecodeCandidate(b []byte, binding core.CandidateBinding) (world.Proposal, error) {
	if binding.Identity.TurnID == "" || binding.Identity.RunID == "" || binding.Identity.CommitKey == "" || binding.Identity.InputFingerprint == "" || binding.CandidateID == "" || binding.CommitAttemptID == "" || binding.ContextReceiptID == "" || binding.ContextHash == "" || binding.SourceManifestHash == "" || binding.Fence == 0 || binding.AuthorityGeneration == 0 || binding.PlanRevision != 1 {
		return world.Proposal{}, core.ErrInvalid
	}
	var p world.Proposal
	e := json.Unmarshal(b, &p)
	return p, e
}

type fixture struct {
	t                 *testing.T
	pool              *pgxpool.Pool
	manager           *platform.Manager
	scope             core.Scope
	config            core.Config
	service           *core.Service
	price             core.ServerPrice
	permits           map[string]*core.CommitPermit
	lineageReceiptIDs map[string]string
	namespace         string
}

func (f *fixture) id(kind, label string) string { return typed(kind, f.t.Name()+f.namespace+label) }
func (f *fixture) tx(fn func(context.Context) error) {
	f.t.Helper()
	k, e := f.config.UnitOfWork.Within(context.Background(), f.scope, fn)
	if e != nil || k != domain.Committed {
		f.t.Fatalf("fixture transaction %s: %v", k, e)
	}
}
func newFixture(t *testing.T, paid bool, additionalCharacters ...string) *fixture {
	return newScopedFixture(t, paid, "", additionalCharacters...)
}
func newScopedFixture(t *testing.T, paid bool, namespace string, additionalCharacters ...string) *fixture {
	t.Helper()
	dsn := os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("real disposable PostgreSQL required")
	}
	pool, e := pgxpool.New(context.Background(), dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(pool.Close)
	manager, e := platform.NewManager(pool, platform.Options{LockTimeout: 2 * time.Second, StatementTimeout: 4 * time.Second, TransactionTimeout: 5 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	f := &fixture{t: t, pool: pool, manager: manager, permits: map[string]*core.CommitPermit{}, lineageReceiptIDs: map[string]string{}, namespace: namespace}
	f.scope = core.Scope{TenantID: f.id("tenant", ""), PrincipalID: f.id("principal", ""), Region: "coordinator-integration", InstanceID: f.id("instance", ""), BranchID: f.id("branch", "")}
	f.price = core.ServerPrice{Free: !paid, Binding: commerce.ActionBinding{ActionType: "SAY", TargetID: f.scope.BranchID, ActionFingerprint: digest("action")}, Currency: "CREDIT", Version: digest("price-v1")}
	if paid {
		f.price.Units = 25
	}
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	validator, e := wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	plan, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "PresentationPlan.json"))
	if e != nil {
		t.Fatal(e)
	}
	f.config = core.Config{UnitOfWork: adapter.NewUnitOfWork(manager), Store: adapter.NewStore(), PricePolicy: pricePolicy{f.price}, CandidateDecoder: candidateDecoder{}, PresentationCompiler: componentCompiler{validator, plan}, World: world.NewServiceWithPublicationHasher(worldDB.NewRepository(), worldPublicationHash.Hasher{}), Commerce: commerce.New(commerceDB.New()), Interaction: interaction.NewService(interactionDB.NewRepository()), Memory: memory.NewService(memoryDB.NewRepository(validator))}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, "INSERT INTO dreamecho_identity.principals VALUES($1,$2,$3)", f.scope.TenantID, f.scope.PrincipalID, f.scope.Region); e != nil {
			return e
		}
		present := []string{f.id("character", "a"), f.id("character", "b")}
		for _, name := range additionalCharacters {
			present = append(present, f.id("character", name))
		}
		if len(additionalCharacters) == 0 {
			if e := f.config.World.CreateInstance(ctx, world.Scope(f.scope), world.SetupCommand{DevelopmentFixture: true, State: world.WorldState{SceneID: f.id("scene", ""), PresentCharacterIDs: present}}); e != nil {
				return e
			}
		} else {
			// Seed the engine cast through World storage before any protected snapshot is captured.
			state := worldDomain.WorldState{SceneID: f.id("scene", ""), PresentCharacterIDs: present}
			if _, e := worldDomain.Evaluate(state, worldDomain.SayIntent{Text: "Validate the initial cast"}, worldDomain.Proposal{}, nil); e != nil {
				return e
			}
			if e := worldDB.NewRepository().CreateInstance(ctx, worldPorts.Scope(f.scope), "", state, nil); e != nil {
				return e
			}
		}
		if e := f.config.Memory.InitializeGovernance(ctx, memory.Scope(f.scope)); e != nil {
			return e
		}
		a, e := adapter.PrimaryAttachment(ctx)
		if e != nil {
			return e
		}
		w, e := adapter.NewAttachedPrimaryWitness(a, 1, true)
		if e != nil {
			return e
		}
		f.config.Authority = w
		if e = w.InitializeDevelopmentAuthority(ctx, f.scope, time.Now().Add(time.Hour)); e != nil {
			return e
		}
		if paid {
			_, e = f.config.Commerce.SeedDevelopmentCredits(ctx, commerce.Scope(f.scope), "CREDIT", "fixture-credit", 100)
			return e
		}
		return nil
	})
	f.service = core.New(f.config)
	return f
}
func (f *fixture) command(label string) core.AcceptCommand {
	c := core.AcceptCommand{Identity: core.Identity{TurnID: f.id("turn", label), RunID: f.id("run", label), CommitKey: f.id("commit", label)}, OperationID: f.id("operation", label), ClientMessageID: f.id("clientmsg", label), IdempotencyKey: "key-" + label, InputSourceID: f.id("source", "input"+label), Locale: "en", JobID: f.id("job", label), AcceptedEventID: f.id("event", "accepted"+label), Fence: 1, IntentJSON: []byte(`{"type":"say","text":"hello"}`)}
	if !f.price.Free {
		f.tx(func(ctx context.Context) error {
			q, e := f.config.Commerce.QuoteAction(ctx, commerce.Scope(f.scope), f.price.Binding, commerce.PinnedPrice{Currency: f.price.Currency, Version: f.price.Version, Units: f.price.Units, ExpiresAt: time.Now().Add(time.Hour)}, time.Now())
			c.QuoteID = q.ID
			return e
		})
	}
	f.bind(&c)
	return c
}
func (f *fixture) bind(c *core.AcceptCommand) {
	p := map[string]string{"kind": "server_free_rule", "ruleVersion": f.price.Version}
	if c.QuoteID != "" {
		p = map[string]string{"kind": "quote", "acceptedQuoteId": c.QuoteID}
	}
	c.RequestJSON, _ = json.Marshal(map[string]any{"clientMessageId": c.ClientMessageID, "locale": c.Locale, "expectedWorldRevision": c.ExpectedRevision, "priceAcceptance": p, "intent": json.RawMessage(c.IntentJSON)})
	c.Identity.InputFingerprint, _ = core.RequestFingerprint(f.scope, *c)
}
func (f *fixture) accept(c core.AcceptCommand) core.AcceptResult {
	f.t.Helper()
	r, e := f.service.Accept(context.Background(), f.scope, c)
	if e != nil || r.Knowledge != core.Committed {
		f.t.Fatalf("accept %s: %v", r.Knowledge, e)
	}
	return r
}
func (f *fixture) prepare(c core.AcceptCommand) core.PrepareCommand {
	f.t.Helper()
	p := core.PrepareCommand{Identity: c.Identity, CommitAttemptID: f.id("commitattempt", c.Identity.TurnID), CandidateID: f.id("candidate", c.Identity.TurnID), CandidateSourceID: f.id("source", "candidate"+c.Identity.TurnID), CandidateContentHash: digest(`{}`), ProposalDigest: digest(`{}`), ManifestID: f.id("manifest", c.Identity.TurnID), ContextReceiptID: f.id("context", c.Identity.TurnID), ContextHash: digest("context"), ExpectedRevision: c.ExpectedRevision, Fence: 1, AuthorityGeneration: 1}
	f.tx(func(ctx context.Context) error {
		lineage, err := f.config.Memory.InspectLineage(ctx, memory.Scope(f.scope), memory.LineagePlanIdentity{TurnID: c.Identity.TurnID, RunID: c.Identity.RunID, CommitKey: c.Identity.CommitKey, Fence: 1, AuthorityGeneration: 1, PlanRevision: 1})
		if err != nil && !errors.Is(err, memory.ErrNotFound) {
			return err
		}
		// These tests inject proposal decoding to isolate the control barrier.
		// Even that component writer must honor an already frozen native plan.
		if err == nil {
			p.CandidateSourceID = lineage.CandidateSourceID
			p.ContextHash = lineage.ContextBindingHash
			p.Sources = lineage.Sources
			f.lineageReceiptIDs[p.CommitAttemptID] = strings.Replace(lineage.DeliverySourceID, "de_source_", "de_receipt_", 1)
		}
		if _, e := f.config.Memory.LockGovernance(ctx, memory.Scope(f.scope)); e != nil {
			return e
		}
		if _, e := f.config.Memory.CreateInputSource(ctx, memory.Scope(f.scope), memory.InputSource{SourceID: p.CandidateSourceID, Kind: "context", BodyHash: p.CandidateContentHash, Text: `{}`}); e != nil {
			return e
		}
		if p.Sources == nil {
			ref, e := f.config.Memory.ReadSource(ctx, memory.Scope(f.scope), c.InputSourceID)
			p.Sources = []memory.SourceRef{ref}
			return e
		}
		for _, parent := range p.Sources {
			if err := f.config.Memory.AddDependency(ctx, memory.Scope(f.scope), parent.SourceID, p.CandidateSourceID); err != nil {
				return err
			}
		}
		return nil
	})
	r, e := f.service.Prepare(context.Background(), f.scope, p)
	if e != nil || r.Knowledge != core.Committed {
		f.t.Fatalf("prepare %s: %v", r.Knowledge, e)
	}
	f.permits[p.CommitAttemptID] = r.Permit
	return p
}
func (f *fixture) commitCommand(c core.AcceptCommand, p core.PrepareCommand) core.CommitCommand {
	command := core.CommitCommand{Identity: c.Identity, CommitAttemptID: p.CommitAttemptID, ReceiptID: f.id("receipt", c.Identity.TurnID), WorldEventID: f.id("event", "world"+c.Identity.TurnID), OutboxEventID: f.id("event", "committed"+c.Identity.TurnID), Permit: f.permits[p.CommitAttemptID]}
	if receipt := f.lineageReceiptIDs[p.CommitAttemptID]; receipt != "" {
		command.ReceiptID = receipt
	}
	return command
}
func (f *fixture) abortCommand(c core.AcceptCommand) core.AbortCommand {
	return core.AbortCommand{Identity: c.Identity, DecisionID: f.id("decision", c.Identity.TurnID), AbortDecisionID: f.id("abortdecision", c.Identity.TurnID), OutboxEventID: f.id("event", "aborted"+c.Identity.TurnID), Reason: "CANCELED"}
}

func TestTwentyConcurrentSameKeyUsesOneRealTransactionIdentity(t *testing.T) {
	f := newFixture(t, false)
	c := f.command("original")
	results := make(chan core.AcceptResult, 20)
	errs := make(chan error, 20)
	var wg sync.WaitGroup
	for n := 0; n < 20; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			attempt := c
			attempt.OperationID = f.id("operation", fmt.Sprint(n))
			r, e := f.service.Accept(context.Background(), f.scope, attempt)
			results <- r
			errs <- e
		}(n)
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var op string
	for r := range results {
		if r.Knowledge != core.Committed || r.Accepted.Identity != c.Identity {
			t.Fatalf("replayed identity changed: %+v", r)
		}
		if op == "" {
			op = r.Accepted.OperationID
		}
		if r.Accepted.OperationID != op {
			t.Fatal("operation identity changed")
		}
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		for _, table := range []string{"dreamecho_interaction.turns", "dreamecho_operations.jobs", "dreamecho_operations.outbox"} {
			var count int
			if e := tx.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE tenant_id=$1 AND principal_id=$2 AND region=$3", f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&count); e != nil {
				return e
			}
			if count != 1 {
				t.Fatalf("%s has %d originals", table, count)
			}
		}
		return nil
	})
	c.Locale = "fr"
	f.bind(&c)
	r, e := f.service.Accept(context.Background(), f.scope, c)
	if !errors.Is(e, interaction.ErrOriginConflict) || r.Knowledge != core.KnownNotCommitted {
		t.Fatalf("changed body did not conflict: %s %v", r.Knowledge, e)
	}
}
func TestTwoDevicesBranchCASAdmitsOnlyOneOriginal(t *testing.T) {
	f := newFixture(t, false)
	a, b := f.command("a"), f.command("b")
	var wg sync.WaitGroup
	var count int
	var mu sync.Mutex
	errs := make(chan error, 2)
	for _, c := range []core.AcceptCommand{a, b} {
		wg.Add(1)
		go func(c core.AcceptCommand) {
			defer wg.Done()
			r, e := f.service.Accept(context.Background(), f.scope, c)
			if e == nil && r.Knowledge == core.Committed {
				mu.Lock()
				count++
				mu.Unlock()
			} else if !errors.Is(e, core.ErrConflict) {
				errs <- e
			}
		}(c)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}
	if count != 1 {
		t.Fatalf("accepted %d devices", count)
	}
}
func TestPaidCommitIsAtomicAndOriginalReceiptWinsAfterRetry(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("paid")
	f.accept(c)
	p := f.prepare(c)
	cmd := f.commitCommand(c, p)
	r, e := f.service.Commit(context.Background(), f.scope, cmd)
	if e != nil || r.Knowledge != core.Committed || r.Snapshot.BusinessOutcome != "COMMITTED" || r.Snapshot.Receipt == nil {
		t.Fatalf("commit %+v %v", r, e)
	}
	// A later request occupies the branch; original receipt must still win.
	next := f.command("next")
	next.ExpectedRevision = 1
	f.bind(&next)
	f.accept(next)
	original, e := f.service.Accept(context.Background(), f.scope, c)
	if e != nil || original.Accepted.Identity != c.Identity {
		t.Fatalf("original acceptance failed after branch moved: %v", e)
	}
	cmd.CommitAttemptID = f.id("commitattempt", "stale")
	replay, e := f.service.Commit(context.Background(), f.scope, cmd)
	if e != nil || replay.Snapshot.Receipt == nil || *replay.Snapshot.Receipt != *r.Snapshot.Receipt {
		t.Fatalf("original terminal receipt not returned: %v", e)
	}
	f.tx(func(ctx context.Context) error {
		w, e := f.config.Commerce.Wallet(ctx, commerce.Scope(f.scope), "CREDIT")
		if e != nil {
			return e
		}
		if w.Balance != 75 || w.Held != 25 {
			t.Fatalf("wallet duplicated capture %+v", w)
		}
		worldState, e := f.config.World.Read(ctx, world.Scope(f.scope))
		if e == nil && worldState.Revision != 1 {
			t.Fatal("world duplicated")
		}
		return e
	})
	subject := f.scope
	subject.InstanceID = ""
	subject.BranchID = ""
	location, e := f.service.Locate(context.Background(), subject, c.Identity.RunID)
	if e != nil || location.Identity != domain.Identity(c.Identity) || location.Scope != f.scope {
		t.Fatalf("owner discovery %+v %v", location, e)
	}
	subject.PrincipalID = f.id("principal", "other")
	if _, e = f.service.Locate(context.Background(), subject, c.Identity.RunID); !errors.Is(e, core.ErrNotFound) {
		t.Fatalf("other owner discovered locator: %v", e)
	}
}
func TestCancelCommitRaceHasOneAtomicTerminalOutcome(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("race")
	f.accept(c)
	p := f.prepare(c)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, e := f.service.Commit(context.Background(), f.scope, f.commitCommand(c, p))
		errs <- e
	}()
	go func() {
		defer wg.Done()
		_, e := f.service.Abort(context.Background(), f.scope, f.abortCommand(c))
		errs <- e
	}()
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	r, e := f.service.InspectOriginalCommit(context.Background(), f.scope, c.Identity)
	if e != nil || r.Knowledge != core.Committed {
		t.Fatalf("inspect %v %v", r, e)
	}
	f.tx(func(ctx context.Context) error {
		w, e := f.config.Commerce.Wallet(ctx, commerce.Scope(f.scope), "CREDIT")
		if e != nil {
			return e
		}
		if w.Held != 0 {
			t.Fatal("terminal turn retained hold")
		}
		if r.Snapshot.BusinessOutcome == "COMMITTED" {
			if w.Balance != 75 || r.Snapshot.AbortReceipt != nil {
				t.Fatal("commit had abort effects")
			}
		} else if r.Snapshot.BusinessOutcome == "ABORTED" {
			if w.Balance != 100 || r.Snapshot.Receipt != nil {
				t.Fatal("abort had committed effects")
			}
		} else {
			t.Fatalf("nonterminal %+v", r)
		}
		return nil
	})
}

type responseUnknown struct {
	real    ports.UnitOfWork
	enabled *bool
}

func (u responseUnknown) Within(ctx context.Context, s domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	k, e := u.real.Within(ctx, s, fn)
	if e == nil && k == domain.Committed && *u.enabled {
		return domain.Reconciling, errors.New("injected lost acknowledgement after actual PostgreSQL commit")
	}
	return k, e
}
func TestUnknownResponseOnlyInspectsOriginalAndDoesNotRelease(t *testing.T) {
	f := newFixture(t, true)
	enabled := false
	unknownConfig := f.config
	unknownConfig.UnitOfWork = responseUnknown{f.config.UnitOfWork, &enabled}
	f.service = core.New(unknownConfig)
	c := f.command("unknown")
	f.accept(c)
	p := f.prepare(c)
	enabled = true
	r, e := f.service.Commit(context.Background(), f.scope, f.commitCommand(c, p))
	if e == nil || r.Knowledge != core.Reconciling {
		t.Fatalf("unknown classification %+v %v", r, e)
	}
	f.service = core.New(f.config)
	inspection, e := f.service.InspectOriginalCommit(context.Background(), f.scope, c.Identity)
	if e != nil || inspection.Knowledge != core.Committed || inspection.Snapshot.Receipt == nil {
		t.Fatalf("original receipt %+v %v", inspection, e)
	}
	// The ordinary inspect path has no release/fence/job/outbox side effects.
	before := inspection.Snapshot
	for n := 0; n < 3; n++ {
		again, e := f.service.InspectOriginalCommit(context.Background(), f.scope, c.Identity)
		if e != nil || again.Snapshot.Fence != before.Fence || again.Snapshot.ControlVersion != before.ControlVersion {
			t.Fatalf("read inspection mutated control: %v", e)
		}
	}
	resolved, e := f.service.ResolveCommitOutcome(context.Background(), f.scope, f.abortCommand(c))
	if e != nil || resolved.Snapshot.BusinessOutcome != "COMMITTED" || resolved.Snapshot.AbortReceipt != nil {
		t.Fatalf("unknown became abort: %v", e)
	}
}
func TestReceiptAbsenceIsNotNegativeProofAndDefaultAuthorityDenies(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("open")
	f.accept(c)
	inspection, e := f.service.InspectOriginalCommit(context.Background(), f.scope, c.Identity)
	if e != nil || inspection.Knowledge != core.Reconciling || inspection.Snapshot.BusinessOutcome != "OPEN" {
		t.Fatalf("empty receipt became negative proof: %+v %v", inspection, e)
	}
	noProof := f.config
	noProof.Authority = nil
	denied := core.New(noProof)
	if _, e = denied.Abort(context.Background(), f.scope, f.abortCommand(c)); !errors.Is(e, core.ErrAuthority) {
		t.Fatalf("ready row replaced independent authority: %v", e)
	}
	f.tx(func(ctx context.Context) error {
		res, e := f.config.Commerce.InspectReservation(ctx, commerce.Scope(f.scope), c.Identity.TurnID, c.Identity.RunID)
		if e == nil && (res.Held != 25 || res.Captured != 0 || res.Released != 0) {
			t.Fatal("readonly inspect released")
		}
		return e
	})
	r, e := f.service.ResolveCommitOutcome(context.Background(), f.scope, f.abortCommand(c))
	if e != nil || r.Snapshot.BusinessOutcome != "ABORTED" || r.Snapshot.Fence != 2 {
		t.Fatalf("locked barrier failed %+v %v", r, e)
	}
}

type failedOutbox struct{ ports.Store }

func (f failedOutbox) AppendEvent(context.Context, domain.Scope, domain.Identity, domain.Event) error {
	return errors.New("injected outbox persistence failure")
}
func TestLateOutboxFailureRollsBackWorldWalletAndInteraction(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("atomic-failure")
	f.accept(c)
	broken := f.config
	broken.Store = failedOutbox{f.config.Store}
	f.service = core.New(broken)
	p := f.prepare(c)
	r, e := f.service.Commit(context.Background(), f.scope, f.commitCommand(c, p))
	if e == nil || r.Knowledge != core.KnownNotCommitted {
		t.Fatalf("late failure did not rollback %s %v", r.Knowledge, e)
	}
	f.service = core.New(f.config)
	inspection, e := f.service.InspectOriginalCommit(context.Background(), f.scope, c.Identity)
	if e != nil || inspection.Snapshot.BusinessOutcome != "OPEN" || inspection.Snapshot.Receipt != nil {
		t.Fatalf("partial interaction commit: %v", e)
	}
	f.tx(func(ctx context.Context) error {
		w, e := f.config.World.Read(ctx, world.Scope(f.scope))
		if e != nil {
			return e
		}
		wallet, e := f.config.Commerce.Wallet(ctx, commerce.Scope(f.scope), "CREDIT")
		if e != nil {
			return e
		}
		if w.Revision != 0 || wallet.Balance != 100 || wallet.Held != 25 {
			t.Fatalf("partial cross-module effects: world=%d wallet=%+v", w.Revision, wallet)
		}
		return nil
	})
}
func TestRecoveryCannotReleaseWhileOriginalWriterHoldsControl(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("locked-writer")
	f.accept(c)
	f.prepare(c)
	held := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, e := f.config.UnitOfWork.Within(context.Background(), f.scope, func(ctx context.Context) error {
			if _, e := f.config.Memory.LockGovernanceMetadata(ctx, memory.Scope(f.scope)); e != nil {
				return e
			}
			if _, e := f.config.World.LockBranch(ctx, world.Scope(f.scope)); e != nil {
				return e
			}
			if _, e := f.config.Interaction.LockTurn(ctx, interaction.Scope(f.scope), c.Identity); e != nil {
				return e
			}
			close(held)
			<-release
			return errors.New("original writer rolled back")
		})
		done <- e
	}()
	select {
	case <-held:
	case <-time.After(3 * time.Second):
		t.Fatal("original writer did not acquire control")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	r, e := f.service.ResolveCommitOutcome(ctx, f.scope, f.abortCommand(c))
	if e == nil || r.Snapshot.BusinessOutcome == "ABORTED" {
		t.Fatalf("active writer became negative proof: %+v %v", r, e)
	}
	close(release)
	<-done
	f.tx(func(ctx context.Context) error {
		res, e := f.config.Commerce.InspectReservation(ctx, commerce.Scope(f.scope), c.Identity.TurnID, c.Identity.RunID)
		if e == nil && (res.Held != 25 || res.Released != 0) {
			t.Fatal("lock timeout released reservation")
		}
		return e
	})
	r, e = f.service.ResolveCommitOutcome(context.Background(), f.scope, f.abortCommand(c))
	if e != nil || r.Snapshot.BusinessOutcome != "ABORTED" {
		t.Fatalf("excluded writer barrier failed %+v %v", r, e)
	}
}
func TestReceiptDoesNotBypassCurrentSourceErasure(t *testing.T) {
	f := newFixture(t, false)
	c := f.command("privacy")
	f.accept(c)
	p := f.prepare(c)
	committed, e := f.service.Commit(context.Background(), f.scope, f.commitCommand(c, p))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.service.ReadResult(context.Background(), f.scope, c.Identity); e != nil {
		t.Fatal(e)
	}
	metadata, e := f.service.TerminalMetadata(context.Background(), f.scope, c.Identity)
	if e != nil || metadata.Kind != "COMMITTED" || metadata.ResultSourceID == p.CandidateSourceID || metadata.OccurredAt.IsZero() {
		t.Fatalf("missing or unsafe public metadata %+v %v", metadata, e)
	}
	f.tx(func(ctx context.Context) error {
		return f.config.Memory.EraseSource(ctx, memory.Scope(f.scope), p.CandidateSourceID)
	})
	inspection, e := f.service.InspectOriginalCommit(context.Background(), f.scope, c.Identity)
	if e != nil || inspection.Snapshot.Receipt == nil || *inspection.Snapshot.Receipt != *committed.Snapshot.Receipt {
		t.Fatalf("privacy erased business receipt: %v", e)
	}
	if _, e = f.service.ReadResult(context.Background(), f.scope, c.Identity); e == nil {
		t.Fatal("receipt bypassed erased result source")
	}
	after, e := f.service.TerminalMetadata(context.Background(), f.scope, c.Identity)
	if e != nil || after != metadata {
		t.Fatal("erasure changed immutable public receipt metadata", e)
	}
}

type boundCandidateDecoder struct {
	original core.Identity
	seen     []core.CandidateBinding
	deny     bool
}

func (d *boundCandidateDecoder) DecodeCandidate(raw []byte, b core.CandidateBinding) (world.Proposal, error) {
	d.seen = append(d.seen, b)
	if d.deny || b.Identity != d.original || b.CandidateID == "" || b.CommitAttemptID == "" || b.ContextReceiptID == "" || b.ContextHash == "" || b.SourceManifestHash == "" || b.ExpectedRevision != 0 || b.Fence != 1 || b.AuthorityGeneration != 1 || b.PlanRevision != 1 {
		return world.Proposal{}, core.ErrConflict
	}
	return candidateDecoder{}.DecodeCandidate(raw, b)
}
func TestCandidateValidationReceivesOriginalCoreBindingInBothPhases(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("binding")
	f.accept(c)
	decoder := &boundCandidateDecoder{original: c.Identity}
	f.config.CandidateDecoder = decoder
	f.service = core.New(f.config)
	p := f.prepare(c)
	if len(decoder.seen) != 1 {
		t.Fatal("TxP skipped original candidate binding")
	}
	first := decoder.seen[0]
	if first.CandidateID != p.CandidateID || first.CommitAttemptID != p.CommitAttemptID || first.ContextReceiptID != p.ContextReceiptID || first.ContextHash != p.ContextHash {
		t.Fatalf("TxP candidate rebound: %+v", first)
	}
	// The independent candidate validator refuses one invalid actor/context.
	// The coordinator must repeat that validation under TxB, with the same binding.
	decoder.deny = true
	r, e := f.service.Commit(context.Background(), f.scope, f.commitCommand(c, p))
	if !errors.Is(e, core.ErrConflict) || r.Knowledge != core.KnownNotCommitted {
		t.Fatalf("TxB skipped candidate revalidation: %s %v", r.Knowledge, e)
	}
	if len(decoder.seen) != 2 || decoder.seen[1] != first {
		t.Fatalf("TxB changed original Core binding: %+v", decoder.seen)
	}
	f.tx(func(ctx context.Context) error {
		w, e := f.config.World.Read(ctx, world.Scope(f.scope))
		if e != nil {
			return e
		}
		wallet, e := f.config.Commerce.Wallet(ctx, commerce.Scope(f.scope), "CREDIT")
		if e == nil && (w.Revision != 0 || wallet.Balance != 100 || wallet.Held != 25) {
			t.Fatal("invalid actor partially committed")
		}
		return e
	})
}
