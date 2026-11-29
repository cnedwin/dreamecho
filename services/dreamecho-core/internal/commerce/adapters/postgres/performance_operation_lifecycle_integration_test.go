//go:build integration

package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/commerce/domain"
	definition "dreamecho.local/core/internal/content/adapters/definition"
	contentpg "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

// This is an explicitly registered in-process fixture assignment. It does not
// call or represent an external provider. Its actual IDs/login are persisted.
type operationFixture struct {
	f          *performanceAccountFixture
	actor      domain.PerformanceOperationActor
	quoteActor domain.PerformanceChargeActor
	service    *facade.PerformanceOperationService
	content    *content.GenerationSourceService
	character  content.CharacterWrite
	command    domain.CreateAuthoringPerformanceCommand
	approved   domain.ApprovedPerformanceAdmission
	admission  domain.PerformanceAdmissionWrite
	input      content.GenerationSourceWrite
}

func operationActualFixture(t *testing.T, base domain.CreditUnits, rules []domain.PerformanceQuotaSnapshot) *operationFixture {
	return operationActualFixtureWithAllowance(t, base, rules, false)
}
func operationActualFixtureWithAllowance(t *testing.T, base domain.CreditUnits, rules []domain.PerformanceQuotaSnapshot, exhaustedAllowance bool) *operationFixture {
	t.Helper()
	if rules == nil {
		rules = []domain.PerformanceQuotaSnapshot{}
	}
	f, a := quoteAuthorFixture(t)
	a.Intent, a.PurposeKind = "quote_create", "account_generation"
	x := &operationFixture{f: f, quoteActor: a}
	x.actor = domain.PerformanceOperationActor{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region, RequiredRole: "AUTHOR", SessionEpoch: 1, AuthorizationVersion: 1, SubjectExpiresAt: time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano), Intent: "operation_create"}
	x.service = facade.NewPerformanceOperationService(NewPerformanceOperationStore(), f.validator, facade.PerformanceOperationOptions{})
	x.content = content.NewGenerationSourceService(contentpg.NewGenerationStore(), f.validator)
	characters := content.NewCharacterService(contentpg.NewStore(), definition.NewDecoder(f.validator), nil)
	charID := performanceTestID(t, "characterasset")
	quoteCommit(t, f, a, func(ctx context.Context) error {
		var e error
		x.character, e = characters.Create(ctx, content.Scope{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region}, content.CharacterCreateCommand{OperationID: performanceTestID(t, "operation"), CharacterAssetID: charID, IdempotencyKey: "actual_storage_character_" + f.nonce, SessionEpoch: 1, AuthorizationVersion: 1, RequestJSON: []byte(`{"definition":{"displayName":"Storage source fixture","publicDescription":"Explicit synthetic storage evidence","tags":[],"extensions":[]}}`)})
		return e
	})
	p := quoteSeedPolicyWithQuota(t, f, base, rules)
	if exhaustedAllowance {
		if len(rules) == 0 {
			t.Fatal("exhausted allowance fixture requires explicit rule")
		}
		quoteSeedUsedAllowance(t, f, a, rules[0].Key)
	}
	quotes := facade.NewPerformanceQuoteService(NewPerformanceQuoteStore(), f.validator, facade.PerformanceQuoteOptions{})
	body := performanceTestCanonical(t, domain.PerformanceAuthorInstructionInput{Kind: "author_instruction", Instruction: "Fixture instruction, never profile intake", ReferenceSources: []domain.PerformanceGenerationSourceReference{}})
	var quote domain.PerformanceQuoteWrite
	var source domain.ApprovedPerformanceQuote
	quoteCommit(t, f, a, func(ctx context.Context) error {
		c, ap := quoteIssueInputs(t, f, a, p, quotes, ctx, "actual_storage_quote_"+f.nonce)
		c.Request.Task.InputHash, c.Request.Task.InputCanonicalBytes = performanceRawHash(body), uint64(len(body))
		c.Request.Task.Purpose = performanceTestCanonical(t, map[string]any{"kind": "account_generation", "editor": map[string]any{"kind": "character_asset", "characterAssetId": charID, "revision": 1, "contentHash": x.character.Receipt.Metadata.ContentHash, "editorDraftKey": "actual_storage_editor_01", "editGeneration": 0}, "locale": "en"})
		var e error
		c, e = quotes.DecodeCreate(performanceTestCanonical(t, c.Request), c.IdempotencyKey, "authoring_performance_quote.create")
		if e != nil {
			return e
		}
		quote, e = quotes.IssueQuote(ctx, a, c, ap)
		source = ap
		return e
	})
	task := performanceTestCanonical(t, quote.Quote.Terms.Task)
	req := domain.CreateAuthoringPerformanceRequest{OwnerScopeHash: source.OwnerScopeHash, Acceptance: domain.PerformanceQuoteAcceptance{Kind: "performance_quote", QuoteID: quote.Quote.Metadata.QuoteID, QuoteTag: quote.Quote.Metadata.ETag, PriceVersion: quote.Quote.Terms.Price.PriceVersion, TaskHash: performanceRawHash(task)}, Input: domain.PerformanceAuthorInstructionInput{Kind: "author_instruction", Instruction: "Fixture instruction, never profile intake", ReferenceSources: []domain.PerformanceGenerationSourceReference{}}}
	var e error
	x.command, e = x.service.DecodeAccept(performanceTestCanonical(t, req), "actual_storage_accept_"+f.nonce)
	if e != nil {
		t.Fatal(e)
	}
	opID := performanceTestID(t, "perfop")
	until := time.Now().UTC().Add(time.Minute).Format(time.RFC3339Nano)
	x.approved = domain.ApprovedPerformanceAdmission{OperationID: opID, ReservationID: performanceTestID(t, "reservation"), Source: source, AdmissionValidUntil: until, Readiness: domain.PerformanceExecutionReadinessWitness{OwnerScopeHash: source.OwnerScopeHash, Capability: "ugc_text", OfferKey: "quote_ugc", ExecutionKind: "synthetic_fixture", ConfigurationHash: "sha256:" + strings.Repeat("c", 64), EvidenceHash: "sha256:" + strings.Repeat("d", 64), ValidUntil: until}, Control: domain.PerformanceControlWitness{OperationID: opID, Status: "accepted", ControlVersion: 1, Fence: 1, AuthorityGeneration: 1, WorkerID: performanceTestID(t, "worker"), AssignmentID: performanceTestID(t, "assignment"), WriterID: performanceTestID(t, "writer"), AssignedServiceLogin: f.core.Config().ConnConfig.User, WriterEvidenceHash: "sha256:" + strings.Repeat("a", 64), CommitKey: performanceTestID(t, "commit"), ExecutionDeadlineAt: time.Now().UTC().Add(5 * time.Minute).Format(time.RFC3339Nano)}}
	quoteCommit(t, f, a, func(ctx context.Context) error {
		q, e := NewPerformanceOperationStore().ReadPerformanceQuoteForAcceptance(ctx, x.actor, req.Acceptance.QuoteID)
		x.approved.QuotePrivateHash = q.PrivateHash
		return e
	})
	x.input, e = x.content.PrepareSource(generationInputActor(x), performanceTestID(t, "gensource"), opID, "INPUT", body, []content.GenerationDependencyReference{{Kind: "character_revision", CharacterAssetID: charID, Revision: 1, ContentHash: x.character.Receipt.Metadata.ContentHash}}, 0)
	if e != nil {
		t.Fatal(e)
	}
	return x
}
func generationInputActor(x *operationFixture) content.GenerationSourceActor {
	a := generationAuthor(x.actor.TenantID, x.actor.PrincipalID, x.actor.Region)
	a.Purpose = "input_intake"
	a.SubjectExpiresAt = x.actor.SubjectExpiresAt
	return a
}
func operationAdmit(t *testing.T, x *operationFixture) {
	t.Helper()
	quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error { return operationAdmitInside(t, x, ctx) })
}
func operationAdmitInside(t *testing.T, x *operationFixture, ctx context.Context) error {
	t.Helper()
	row, e := x.content.Write(ctx, generationInputActor(x), x.input)
	if e != nil {
		return e
	}
	m := row.Metadata
	ref := domain.PerformanceGenerationSourceReference{OwnerScopeHash: m.Reference.OwnerScopeHash, SourceID: m.Reference.SourceID, SourceRevision: m.Reference.SourceRevision, ContentHash: m.Reference.ContentHash}
	x.approved.Input = domain.PerformanceContentWitness{Source: ref, Kind: "INPUT", OperationID: m.OperationID, CanonicalBytes: m.CanonicalBytes, SourceEpoch: m.SourceEpoch, OwnerFence: row.CurrentGovernanceEpoch, DAGHash: row.DAGHash, DependencyManifestHash: m.DependencyManifestHash, CertificateHash: row.CertificateHash}
	x.admission, e = x.service.Accept(ctx, x.actor, x.command, x.approved)
	var pe *pgconn.PgError
	if errors.As(e, &pe) {
		return fmt.Errorf("admission %w; SQL context %s", e, pe.Where)
	}
	return e
}

func TestPerformanceOperationStorageActualZeroAdmissionOwnsRealSourcesAndNoWallet(t *testing.T) {
	x := operationActualFixture(t, 0, []domain.PerformanceQuotaSnapshot{quoteQuotaRule()})
	operationAdmit(t, x)
	quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
		state, e := NewPerformanceOperationStore().ReadPerformanceOperationState(ctx, x.actor, x.approved.OperationID)
		if e != nil {
			return e
		}
		if state.State.Body.Status != "accepted" || state.Funding.Phase != "OPEN" || state.State.Body.Funding.Money.ReservedUnits != 0 {
			t.Fatal("not actual open zero operation")
		}
		return nil
	})
	var admissions, anchors, money, alloc, holds, ledger, accounts, clock, profiles int
	e := x.f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*)FROM dreamecho_commerce.performance_admissions WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.reservation_anchors WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND account_id IS NULL),(SELECT count(*)FROM dreamecho_commerce.performance_quota_allocations WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.account_holds WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.ledger_transactions WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.accounts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.wallet_clocks WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_memory.account_sources WHERE tenant_id=$1)`, x.actor.TenantID).Scan(&admissions, &anchors, &money, &alloc, &holds, &ledger, &accounts, &clock, &profiles)
	if e != nil || admissions != 1 || anchors != 1 || money != 1 || alloc != 2 || holds+ledger+accounts+clock+profiles != 0 {
		t.Fatalf("actual operation closure %d/%d/%d/%d no-wallet %d/%d/%d/%d/profile%d: %v", admissions, anchors, money, alloc, holds, ledger, accounts, clock, profiles, e)
	}
}

func TestPerformanceOperationStorageRawCoreAndSuperuserSetRoleCannotMutateQuota(t *testing.T) {
	f, a := quoteAuthorFixture(t)
	k, e := quoteWithin(f, a, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_quota_buckets(tenant_id,principal_id,region,logical_quota_key,calendar_kind,window_start,window_end)VALUES($1,$2,$3,'raw_bypass','day',current_date,current_date+1)`, a.TenantID, a.PrincipalID, a.Region)
		return e
	})
	var pe *pgconn.PgError
	if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "23514" {
		t.Fatalf("actual Core raw writer bypassed guard: %s %v", k, e)
	}
	tx, e := f.admin.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	if _, e = tx.Exec(context.Background(), `SET LOCAL ROLE dreamecho_core`); e != nil {
		t.Fatal(e)
	}
	_, e = tx.Exec(context.Background(), `INSERT INTO dreamecho_commerce.performance_quota_buckets(tenant_id,principal_id,region,logical_quota_key,calendar_kind,window_start,window_end)VALUES($1,$2,$3,'admin_role_bypass','day',current_date,current_date+1)`, a.TenantID, a.PrincipalID, a.Region)
	if !errors.As(e, &pe) || pe.Code != "23514" {
		t.Fatalf("superuser session SET ROLE Core bypassed guard: %v", e)
	}
}

func operationWorker(x *operationFixture) domain.PerformanceTerminalActor {
	c := x.approved.Control
	return domain.PerformanceTerminalActor{TenantID: x.actor.TenantID, PrincipalID: x.actor.PrincipalID, Region: x.actor.Region, OperationID: c.OperationID, WorkerID: c.WorkerID, AssignmentID: c.AssignmentID, AssignedServiceLogin: c.AssignedServiceLogin, WriterID: c.WriterID, ControlVersion: c.ControlVersion, Fence: c.Fence, AuthorityGeneration: c.AuthorityGeneration, WriterEvidenceHash: c.WriterEvidenceHash}
}
func operationResultSource(t *testing.T, x *operationFixture, ctx context.Context) (domain.PerformanceGeneratedResultReference, content.GenerationSourceRecord, string, error) {
	t.Helper()
	a := operationWorker(x)
	actor := content.GenerationSourceActor{Scope: content.Scope{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region}, Purpose: "result_prepare", Worker: &content.GenerationWorkerWitness{OperationID: a.OperationID, ServiceLogin: a.AssignedServiceLogin, WorkerID: a.WorkerID, AssignmentID: a.AssignmentID, WriterID: a.WriterID, Fence: a.Fence, ControlVersion: a.ControlVersion, AuthorityGeneration: a.AuthorityGeneration, AuthorityEvidenceHash: a.WriterEvidenceHash}}
	g, e := x.content.LockGovernance(ctx, actor, content.GenerationWriteLock)
	if e != nil {
		return domain.PerformanceGeneratedResultReference{}, content.GenerationSourceRecord{}, "", e
	}
	in := x.input
	owner := x.admission.Admission.Body.OwnerScopeHash
	ref := content.GenerationSourceReference{OwnerScopeHash: owner, SourceID: in.SourceID, SourceRevision: 1, ContentHash: in.ContentHash}
	w, e := x.content.PrepareSource(actor, performanceTestID(t, "gensource"), a.OperationID, "RESULT", []byte(`{"kind":"text","text":"Explicit synthetic candidate, no external provider"}`), []content.GenerationDependencyReference{{Kind: "generation_source", Source: &ref}}, g.Revision)
	if e != nil {
		return domain.PerformanceGeneratedResultReference{}, content.GenerationSourceRecord{}, "", e
	}
	row, e := x.content.Write(ctx, actor, w)
	if e != nil {
		return domain.PerformanceGeneratedResultReference{}, row, "", e
	}
	result := domain.PerformanceGeneratedResultReference{ResultID: performanceTestID(t, "perfresult"), Kind: "text", Source: domain.PerformanceGenerationSourceReference{OwnerScopeHash: owner, SourceID: w.SourceID, SourceRevision: 1, ContentHash: w.ContentHash}, ContentHash: w.ContentHash, CanonicalBytes: w.CanonicalBytes}
	manifest, e := facade.PerformanceGenerationManifestHash(a.OperationID, x.admission.Admission.Body.InputSource, result, row.Metadata.DependencyManifestHash)
	return result, row, manifest, e
}
func TestPerformanceOperationStoragePreparationRejectsInventedManifest(t *testing.T) {
	x := operationActualFixture(t, 0, nil)
	operationAdmit(t, x)
	k, e := quoteWithin(x.f, x.quoteActor, func(ctx context.Context) error {
		r, _, _, e := operationResultSource(t, x, ctx)
		if e != nil {
			return e
		}
		_, e = NewPerformanceOperationStore().PreparePerformanceOperationResult(ctx, operationWorker(x), r, "sha256:"+strings.Repeat("f", 64))
		return e
	})
	if k != platform.KnownNotCommitted || e == nil {
		t.Fatalf("invented manifest committed or appeared successful: %s %v", k, e)
	}
}

func TestPerformanceOperationStorageActualPreparationSurvivesUserRevocationAndRecoversExactMetadata(t *testing.T) {
	x := operationActualFixture(t, 0, nil)
	operationAdmit(t, x)
	originalActor := operationWorker(x)
	if _, e := x.f.admin.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET active=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, x.actor.TenantID, x.actor.PrincipalID, x.actor.Region); e != nil {
		t.Fatal(e)
	}
	var result domain.PerformanceGeneratedResultReference
	var manifest string
	var prepared domain.PerformanceControlWitness
	quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
		r, _, h, e := operationResultSource(t, x, ctx)
		if e != nil {
			return e
		}
		result, manifest = r, h
		prepared, e = x.service.PrepareResult(ctx, originalActor, r, h)
		return e
	})
	if prepared.Status != "prepared" || prepared.ControlVersion != 2 || prepared.Fence != 1 || prepared.PreparedResult == nil || *prepared.PreparedResult != result || prepared.PreparedManifestHash == nil || *prepared.PreparedManifestHash != manifest {
		t.Fatal("actual durable preparation missing")
	}
	quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
		again, e := x.service.PrepareResult(ctx, originalActor, result, manifest)
		if e != nil {
			return e
		}
		if again.ControlVersion != 2 {
			t.Fatal("exact prepare replay advanced control")
		}
		current, e := x.service.ReadWorkerCurrent(ctx, originalActor, originalActor.OperationID)
		if e != nil {
			return e
		}
		if current.Control.ControlVersion != 2 {
			t.Fatal("stale worker metadata read fabricated current")
		}
		return nil
	})
	k, e := quoteWithin(x.f, x.quoteActor, func(ctx context.Context) error {
		_, e := NewPerformanceOperationStore().ReadPerformanceOperationState(ctx, x.actor, originalActor.OperationID)
		return e
	})
	var pe *pgconn.PgError
	if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "42501" {
		t.Fatalf("revoked public actor recovered state: %s %v", k, e)
	}
}

func operationNextWithReference(t *testing.T, prior *operationFixture, ref domain.PerformanceGenerationSourceReference) *operationFixture {
	return operationNextWithReferenceDeadline(t, prior, ref, nil)
}
func operationNextWithReferenceDeadline(t *testing.T, prior *operationFixture, ref domain.PerformanceGenerationSourceReference, deadline *time.Time) *operationFixture {
	t.Helper()
	v := *prior
	x := &v
	x.admission = domain.PerformanceAdmissionWrite{}
	x.command.Request.Input.ReferenceSources = []domain.PerformanceGenerationSourceReference{ref}
	body := performanceTestCanonical(t, x.command.Request.Input)
	quotes := facade.NewPerformanceQuoteService(NewPerformanceQuoteStore(), x.f.validator, facade.PerformanceQuoteOptions{})
	task := prior.admission.Admission.Body.Binding.Task
	task.InputHash, task.InputCanonicalBytes = performanceRawHash(body), uint64(len(body))
	source := prior.approved.Source
	if deadline != nil {
		source.AdmissionValidUntil = deadline
	}
	x.approved.Source = source
	req := domain.PerformanceQuoteRequest{OwnerScopeHash: source.OwnerScopeHash, CatalogTag: source.CatalogTag, PreferenceTag: source.PreferenceTag, EntitlementRevision: source.EntitlementRevision, Task: task}
	key := "next_quote_" + performanceTestID(t, "operation")
	var q domain.PerformanceQuoteWrite
	quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
		c, e := quotes.DecodeCreate(performanceTestCanonical(t, req), key, "authoring_performance_quote.create")
		if e != nil {
			return e
		}
		q, e = quotes.IssueQuote(ctx, x.quoteActor, c, source)
		return e
	})
	x.command.Request.Acceptance = domain.PerformanceQuoteAcceptance{Kind: "performance_quote", QuoteID: q.Quote.Metadata.QuoteID, QuoteTag: q.Quote.Metadata.ETag, PriceVersion: q.Quote.Terms.Price.PriceVersion, TaskHash: performanceRawHash(performanceTestCanonical(t, q.Quote.Terms.Task))}
	var e error
	x.command, e = x.service.DecodeAccept(performanceTestCanonical(t, x.command.Request), "next_accept_"+performanceTestID(t, "operation"))
	if e != nil {
		t.Fatal(e)
	}
	x.approved.OperationID = performanceTestID(t, "perfop")
	x.approved.ReservationID = performanceTestID(t, "reservation")
	c := x.approved.Control
	c.OperationID = x.approved.OperationID
	c.WorkerID = performanceTestID(t, "worker")
	c.AssignmentID = performanceTestID(t, "assignment")
	c.WriterID = performanceTestID(t, "writer")
	c.CommitKey = performanceTestID(t, "commit")
	x.approved.Control = c
	quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
		record, e := NewPerformanceOperationStore().ReadPerformanceQuoteForAcceptance(ctx, x.actor, q.Quote.Metadata.QuoteID)
		if e != nil {
			return e
		}
		x.approved.QuotePrivateHash = record.PrivateHash
		g, e := x.content.LockGovernance(ctx, generationInputActor(x), content.GenerationWriteLock)
		if e != nil {
			return e
		}
		source := content.GenerationSourceReference{OwnerScopeHash: ref.OwnerScopeHash, SourceID: ref.SourceID, SourceRevision: ref.SourceRevision, ContentHash: ref.ContentHash}
		x.input, e = x.content.PrepareSource(generationInputActor(x), performanceTestID(t, "gensource"), x.approved.OperationID, "INPUT", body, []content.GenerationDependencyReference{{Kind: "generation_source", Source: &source}, {Kind: "character_revision", CharacterAssetID: x.character.Snapshot.Metadata.CharacterAssetID, Revision: 1, ContentHash: x.character.Receipt.Metadata.ContentHash}}, g.Revision)
		return e
	})
	return x
}
func TestPerformanceOperationStorageDeletionAncestryNeverGrantsWorkerBodyRead(t *testing.T) {
	a := operationActualFixture(t, 0, nil)
	operationAdmit(t, a)
	b := operationNextWithReference(t, a, a.admission.Admission.Body.InputSource)
	operationAdmit(t, b)
	c := operationNextWithReference(t, b, b.admission.Admission.Body.InputSource)
	operationAdmit(t, c)
	w := operationWorker(c)
	actor := content.GenerationSourceActor{Scope: content.Scope{TenantID: w.TenantID, PrincipalID: w.PrincipalID, Region: w.Region}, Purpose: "worker_input", Worker: &content.GenerationWorkerWitness{OperationID: w.OperationID, ServiceLogin: w.AssignedServiceLogin, WorkerID: w.WorkerID, AssignmentID: w.AssignmentID, WriterID: w.WriterID, Fence: w.Fence, ControlVersion: w.ControlVersion, AuthorityGeneration: w.AuthorityGeneration, AuthorityEvidenceHash: w.WriterEvidenceHash}}
	store := contentpg.NewGenerationStore()
	convert := func(r domain.PerformanceGenerationSourceReference) content.GenerationSourceReference {
		return content.GenerationSourceReference{OwnerScopeHash: r.OwnerScopeHash, SourceID: r.SourceID, SourceRevision: r.SourceRevision, ContentHash: r.ContentHash}
	}
	for _, purpose := range []string{"worker_input", "worker_reference"} {
		t.Run(purpose+"-ancestor-denied", func(t *testing.T) {
			actor.Purpose = purpose
			k, e := quoteWithin(c.f, c.quoteActor, func(ctx context.Context) error {
				_, e := store.ReadGenerationSource(ctx, actor, convert(a.admission.Admission.Body.InputSource))
				return e
			})
			var pe *pgconn.PgError
			if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "42501" {
				t.Fatalf("transitive deletion ancestor became body authority: %s %v", k, e)
			}
		})
	}
	actor.Purpose = "worker_input"
	quoteCommit(t, c.f, c.quoteActor, func(ctx context.Context) error {
		_, e := store.ReadGenerationSource(ctx, actor, convert(c.admission.Admission.Body.InputSource))
		return e
	})
	actor.Purpose = "worker_reference"
	quoteCommit(t, c.f, c.quoteActor, func(ctx context.Context) error {
		_, e := store.ReadGenerationSource(ctx, actor, convert(b.admission.Admission.Body.InputSource))
		return e
	})
}

func sourceCommerceWitness(row content.GenerationSourceRecord) domain.PerformanceContentWitness {
	m := row.Metadata
	return domain.PerformanceContentWitness{Source: domain.PerformanceGenerationSourceReference{OwnerScopeHash: m.Reference.OwnerScopeHash, SourceID: m.Reference.SourceID, SourceRevision: m.Reference.SourceRevision, ContentHash: m.Reference.ContentHash}, Kind: m.Kind, OperationID: m.OperationID, CanonicalBytes: m.CanonicalBytes, SourceEpoch: m.SourceEpoch, OwnerFence: row.CurrentGovernanceEpoch, DAGHash: row.DAGHash, DependencyManifestHash: m.DependencyManifestHash, CertificateHash: row.CertificateHash}
}
func sourceWorkerActor(a domain.PerformanceTerminalActor, purpose string) content.GenerationSourceActor {
	return content.GenerationSourceActor{Scope: content.Scope{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region}, Purpose: purpose, Worker: &content.GenerationWorkerWitness{OperationID: a.OperationID, ServiceLogin: a.AssignedServiceLogin, WorkerID: a.WorkerID, AssignmentID: a.AssignmentID, WriterID: a.WriterID, Fence: a.Fence, ControlVersion: a.ControlVersion, AuthorityGeneration: a.AuthorityGeneration, AuthorityEvidenceHash: a.WriterEvidenceHash}}
}
func seedOperationWallet(t *testing.T, x *operationFixture) {
	t.Helper()
	quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
		_, e := New().SeedDevelopmentCredits(ctx, operationScope(x.actor), "CREDIT", "explicit-d1-storage-fixture", 100)
		return e
	})
}
func operationHardRule() domain.PerformanceQuotaSnapshot {
	r := quoteQuotaRule()
	r.DailyFreeLimit, r.MonthlyFreeLimit = nil, nil
	return r
}
func operationCount(t *testing.T, x *operationFixture, query string) int {
	t.Helper()
	var n int
	if e := x.f.admin.QueryRow(context.Background(), query, x.actor.TenantID).Scan(&n); e != nil {
		t.Fatal(e)
	}
	return n
}

func TestPerformanceOperationStorageActualPaidNegativeReleaseIgnoresExpiredUser(t *testing.T) {
	x := operationActualFixture(t, 7, []domain.PerformanceQuotaSnapshot{operationHardRule()})
	seedOperationWallet(t, x)
	operationAdmit(t, x)
	worker := operationWorker(x)
	if _, e := x.f.admin.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET active=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, x.actor.TenantID, x.actor.PrincipalID, x.actor.Region); e != nil {
		t.Fatal(e)
	}
	var terminal domain.PerformanceTerminal
	quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
		current, e := x.service.ReadWorkerCurrent(ctx, worker, worker.OperationID)
		if e != nil {
			return e
		}
		negative := domain.PerformanceNegativeEvidence{PerformanceFundingEvidence: domain.PerformanceFundingEvidence{OperationID: worker.OperationID, AdmissionHash: current.Admission.AdmissionHash, ControlVersion: worker.ControlVersion + 1, Fence: worker.Fence, AuthorityGeneration: worker.AuthorityGeneration}, ClosedFence: worker.Fence, NextFence: worker.Fence + 1, Reason: "failed_before_dispatch", ExclusionHash: performanceRawHash([]byte("explicit fixture assignment closed before dispatch"))}
		terminal, e = x.service.AbortKnown(ctx, worker, domain.ApprovedPerformanceTerminal{Kind: "aborted", Admission: current.Admission, Negative: &negative})
		var pe *pgconn.PgError
		if errors.As(e, &pe) {
			return fmt.Errorf("negative %w; SQLcontext %s", e, pe.Where)
		}
		return e
	})
	if terminal.Metadata.ContentHash == "" {
		t.Fatal("negative receipt missing")
	}
	quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
		current, e := x.service.ReadWorkerCurrent(ctx, worker, worker.OperationID)
		if e != nil {
			return e
		}
		if current.Funding.Phase != "ABORTED" || current.Funding.Money.HeldUnits != 0 || current.Funding.Money.ReleasedUnits != 7 || current.Control.Fence != 2 {
			t.Fatal("negative release not atomic")
		}
		return nil
	})
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.ledger_transactions WHERE tenant_id=$1`); n != 1 {
		t.Fatalf("release credited wallet again: ledger transactions%d", n)
	}
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1 AND(hard_reserved<>0 OR hard_used<>0 OR free_used<>0 OR free_reserved<>0)`); n != 0 {
		t.Fatal("known release left quota holds/use")
	}
}

func TestPerformanceOperationStorageActualPaidFreeZeroPositiveCommitExactlyOnce(t *testing.T) {
	for _, kind := range []string{"diamonds", "free_allowance", "retail_zero"} {
		t.Run(kind, func(t *testing.T) {
			base := domain.CreditUnits(7)
			rule := operationHardRule()
			if kind == "free_allowance" {
				rule = quoteQuotaRule()
			}
			if kind == "retail_zero" {
				base = 0
			}
			x := operationActualFixture(t, base, []domain.PerformanceQuotaSnapshot{rule})
			seedOperationWallet(t, x)
			var before domain.PerformanceWalletSnapshot
			quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
				var e error
				before, e = NewPerformanceOperationStore().ReadPerformanceOperationWallet(ctx, x.actor)
				return e
			})
			operationAdmit(t, x)
			worker := operationWorker(x)
			var result domain.PerformanceGeneratedResultReference
			var manifest string
			quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
				r, _, h, e := operationResultSource(t, x, ctx)
				if e != nil {
					return e
				}
				result, manifest = r, h
				c, e := x.service.PrepareResult(ctx, worker, r, h)
				if e == nil {
					worker.ControlVersion = c.ControlVersion
				}
				return e
			})
			var terminal domain.PerformanceTerminal
			quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
				inputRef := x.admission.Admission.Body.InputSource
				input, e := x.content.Read(ctx, sourceWorkerActor(worker, "worker_input"), content.GenerationSourceReference{OwnerScopeHash: inputRef.OwnerScopeHash, SourceID: inputRef.SourceID, SourceRevision: inputRef.SourceRevision, ContentHash: inputRef.ContentHash})
				if e != nil {
					return e
				}
				r := result.Source
				output, e := x.content.Read(ctx, sourceWorkerActor(worker, "worker_result"), content.GenerationSourceReference{OwnerScopeHash: r.OwnerScopeHash, SourceID: r.SourceID, SourceRevision: r.SourceRevision, ContentHash: r.ContentHash})
				if e != nil {
					return e
				}
				iw, rw := sourceCommerceWitness(input), sourceCommerceWitness(output)
				terminal, e = x.service.ApplyTerminal(ctx, worker, domain.ApprovedPerformanceTerminal{Kind: "committed", Input: iw, Result: &result, ResultWitness: &rw, GenerationManifestHash: manifest, CanonicalResultJSON: output.CanonicalBody})
				var pe *pgconn.PgError
				if errors.As(e, &pe) {
					return fmt.Errorf("positive %w; SQLcontext %s", e, pe.Where)
				}
				return e
			})
			quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
				current, e := x.service.ReadWorkerCurrent(ctx, worker, worker.OperationID)
				if e != nil {
					return e
				}
				if current.Funding.Phase != "COMMITTED" || current.Funding.Money.HeldUnits != 0 || current.Control.ControlVersion != 3 || current.Control.Fence != 1 {
					t.Fatal("positive closure missing")
				}
				original, e := x.service.InspectWorkerTerminal(ctx, worker, domain.PerformanceTerminalOriginalQuery{OwnerScopeHash: x.admission.Receipt.OwnerScopeHash, OperationID: worker.OperationID, AdmissionContentHash: x.admission.Receipt.AdmissionContentHash, AdmissionRequestFingerprint: x.admission.Receipt.RequestFingerprint})
				if e != nil {
					return e
				}
				if !original.Located || original.Record.Terminal.Metadata.ContentHash != terminal.Metadata.ContentHash {
					t.Fatal("terminal original lost")
				}
				after, e := NewPerformanceOperationStore().ReadPerformanceOperationWallet(ctx, x.actor)
				if e != nil {
					return e
				}
				if kind == "diamonds" {
					if after.Balance != 93 || after.Held != 0 {
						t.Fatal("not same fixed7 wallet capture")
					}
				} else if after != before {
					t.Fatalf("zero charged work changed existing wallet/clock: %+v ->%+v", before, after)
				}
				return nil
			})
			if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1 AND hard_used=1 AND hard_reserved=0`); n != 2 {
				t.Fatal("both original UTC hard windows not used exactly once")
			}
			free := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1 AND free_used=1 AND free_reserved=0`)
			if kind == "free_allowance" && free != 2 || kind != "free_allowance" && free != 0 {
				t.Fatal("free counters ignored null-window history or charged paid/zero")
			}
		})
	}
}

func TestPerformanceOperationStoragePreparedErasedSourceRequiresProofThenReleasesOriginalHolds(t *testing.T) {
	x := operationActualFixture(t, 7, []domain.PerformanceQuotaSnapshot{operationHardRule()})
	seedOperationWallet(t, x)
	operationAdmit(t, x)
	worker := operationWorker(x)
	var result domain.PerformanceGeneratedResultReference
	var manifest string
	quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
		r, _, h, e := operationResultSource(t, x, ctx)
		if e != nil {
			return e
		}
		result, manifest = r, h
		c, e := x.service.PrepareResult(ctx, worker, r, h)
		if e == nil {
			worker.ControlVersion = c.ControlVersion
		}
		return e
	})
	ref := x.admission.Admission.Body.InputSource
	eraseActor := generationAuthor(x.actor.TenantID, x.actor.PrincipalID, x.actor.Region)
	eraseActor.Purpose = "erase"
	quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
		g, e := x.content.LockGovernance(ctx, eraseActor, content.GenerationWriteLock)
		if e != nil {
			return e
		}
		_, e = x.content.Erase(ctx, eraseActor, content.GenerationSourceErase{Reference: content.GenerationSourceReference{OwnerScopeHash: ref.OwnerScopeHash, SourceID: ref.SourceID, SourceRevision: ref.SourceRevision, ContentHash: ref.ContentHash}, ErasureID: performanceTestID(t, "erasure"), ExpectedGovernanceEpoch: g.Revision})
		return e
	})
	k, e := quoteWithin(x.f, x.quoteActor, func(ctx context.Context) error {
		r := result.Source
		row, e := x.content.Read(ctx, sourceWorkerActor(worker, "worker_result"), content.GenerationSourceReference{OwnerScopeHash: r.OwnerScopeHash, SourceID: r.SourceID, SourceRevision: r.SourceRevision, ContentHash: r.ContentHash})
		if e != nil {
			return e
		}
		if row.ResolvedState != "ERASED" || len(row.CanonicalBody) != 0 {
			t.Fatal("erased ancestor revived result")
		}
		w := sourceCommerceWitness(row)
		_, e = x.service.ApplyTerminal(ctx, worker, domain.ApprovedPerformanceTerminal{Kind: "committed", Input: x.approved.Input, Result: &result, ResultWitness: &w, GenerationManifestHash: manifest, CanonicalResultJSON: row.CanonicalBody})
		return e
	})
	if k != platform.KnownNotCommitted || e == nil {
		t.Fatalf("positive erased output committed: %s %v", k, e)
	}
	if _, e = x.f.admin.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET active=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, worker.TenantID, worker.PrincipalID, worker.Region); e != nil {
		t.Fatal(e)
	}
	quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
		current, e := x.service.ReadWorkerCurrent(ctx, worker, worker.OperationID)
		if e != nil {
			return e
		}
		if current.Funding.Phase != "OPEN" || current.Funding.Money.HeldUnits != 7 || current.Control.Status != "prepared" {
			t.Fatal("erasure/failed positive released funds without proof")
		}
		n := domain.PerformanceNegativeEvidence{PerformanceFundingEvidence: domain.PerformanceFundingEvidence{OperationID: worker.OperationID, AdmissionHash: current.Admission.AdmissionHash, ControlVersion: worker.ControlVersion + 1, Fence: worker.Fence, AuthorityGeneration: worker.AuthorityGeneration}, ClosedFence: worker.Fence, NextFence: worker.Fence + 1, Reason: "source_unavailable", ExclusionHash: performanceRawHash([]byte("actual fixture writer excluded prepared commit under original op control"))}
		_, e = x.service.AbortKnown(ctx, worker, domain.ApprovedPerformanceTerminal{Kind: "aborted", Admission: current.Admission, Negative: &n})
		var pe *pgconn.PgError
		if errors.As(e, &pe) {
			return fmt.Errorf("prepared known-negative %w; SQLcontext%s", e, pe.Where)
		}
		return e
	})
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.account_holds WHERE tenant_id=$1 AND held_units<>0`); n != 0 {
		t.Fatal("proved negative retained paid hold")
	}
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1 AND(hard_reserved<>0 OR hard_used<>0 OR free_reserved<>0 OR free_used<>0)`); n != 0 {
		t.Fatal("proved negative retained original quota")
	}
}

func TestPerformanceOperationStorageAdmissionTailActorAndWriterRejectWhole(t *testing.T) {
	for _, kind := range []string{"authorization", "inactive", "epoch", "writer", "writer-generation", "membership-expiry", "writer-expiry", "subject-expiry"} {
		t.Run(kind, func(t *testing.T) {
			x := operationActualFixture(t, 0, []domain.PerformanceQuotaSnapshot{operationHardRule()})
			if kind == "subject-expiry" {
				x.actor.SubjectExpiresAt = time.Now().UTC().Add(500 * time.Millisecond).Format(time.RFC3339Nano)
			}
			if kind == "membership-expiry" || kind == "writer-expiry" {
				query := `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()+interval '0.5 seconds'WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`
				if kind == "writer-expiry" {
					query = `UPDATE dreamecho_operations.authority_continuity SET proof_expires_at=clock_timestamp()+interval '0.5 seconds'WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`
				}
				if _, e := x.f.admin.Exec(context.Background(), query, x.actor.TenantID, x.actor.PrincipalID, x.actor.Region); e != nil {
					t.Fatal(e)
				}
			}
			accepted := false
			k, e := quoteWithin(x.f, x.quoteActor, func(ctx context.Context) error {
				if e := operationAdmitInside(t, x, ctx); e != nil {
					return e
				}
				accepted = true
				tx, _ := platform.Session(ctx)
				q := `UPDATE dreamecho_identity.session_controls SET authorization_version=authorization_version+1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`
				switch kind {
				case "inactive":
					q = `UPDATE dreamecho_identity.session_controls SET active=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`
				case "epoch":
					q = `UPDATE dreamecho_identity.session_controls SET session_epoch=session_epoch+1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`
				case "writer":
					q = `UPDATE dreamecho_operations.authority_continuity SET ready=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`
				case "writer-generation":
					q = `INSERT INTO dreamecho_operations.authority_continuity(tenant_id,principal_id,region,generation,cluster_identity,database_identity,writer_identity,continuity_class,old_writer_fenced,ready)SELECT tenant_id,principal_id,region,generation+1,cluster_identity,database_identity,writer_identity,'RECOVERED_HISTORY_UNPROVEN',false,false FROM dreamecho_operations.authority_continuity WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 ORDER BY generation DESC LIMIT 1`
				case "membership-expiry", "writer-expiry", "subject-expiry":
					_, e := tx.Exec(ctx, `SELECT pg_sleep(0.55)`)
					return e
				}
				_, e := tx.Exec(ctx, q, x.actor.TenantID, x.actor.PrincipalID, x.actor.Region)
				return e
			})
			var pe *pgconn.PgError
			if !accepted || k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "42501" && pe.Code != "23514" {
				t.Fatalf("tail %s accepted%v %s %v", kind, accepted, k, e)
			}
			if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.performance_admissions WHERE tenant_id=$1`); n != 0 {
				t.Fatal("tail failure left admission")
			}
			if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_content.generation_sources WHERE tenant_id=$1`); n != 0 {
				t.Fatal("tail failure left instruction/body")
			}
			if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1`); n != 0 {
				t.Fatal("tail failure seeded quota")
			}
		})
	}
}

func TestPerformanceOperationStorageActualCancellationAndOriginalRemainExact(t *testing.T) {
	x := operationActualFixture(t, 7, []domain.PerformanceQuotaSnapshot{operationHardRule()})
	seedOperationWallet(t, x)
	operationAdmit(t, x)
	worker := operationWorker(x)
	request := domain.PerformanceCancellationRequest{OwnerScopeHash: x.admission.Receipt.OwnerScopeHash, AdmissionContentHash: x.admission.Receipt.AdmissionContentHash, ExpectedControlVersion: 1, Reason: "user_requested"}
	command, e := x.service.DecodeCancellation(performanceTestCanonical(t, request), worker.OperationID, "actual_cancel_"+x.f.nonce)
	if e != nil {
		t.Fatal(e)
	}
	negative := domain.PerformanceNegativeEvidence{PerformanceFundingEvidence: domain.PerformanceFundingEvidence{OperationID: worker.OperationID, AdmissionHash: x.admission.Receipt.AdmissionContentHash, ControlVersion: 2, Fence: 1, AuthorityGeneration: 1}, ClosedFence: 1, NextFence: 2, Reason: "user_cancelled", ExclusionHash: performanceRawHash([]byte("actual fixture writer closed before cancellation acknowledgement"))}
	approved := domain.ApprovedPerformanceTerminal{Actor: worker, Kind: "aborted", Negative: &negative}
	var write domain.PerformanceCancellationWrite
	quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
		var e error
		write, e = x.service.Cancel(ctx, x.actor, command, domain.ApprovedPerformanceCancellation{Negative: &approved})
		var pe *pgconn.PgError
		if errors.As(e, &pe) {
			return fmt.Errorf("cancellation %w; SQLcontext %s", e, pe.Where)
		}
		return e
	})
	if write.Decision.Body.Disposition != "aborted" {
		t.Fatal("actual known negative cancellation missing")
	}
	quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
		again, e := x.service.Cancel(ctx, x.actor, command, domain.ApprovedPerformanceCancellation{})
		if e != nil {
			return e
		}
		if string(performanceTestCanonical(t, again)) != string(performanceTestCanonical(t, write)) {
			t.Fatal("cancel exact replay changed")
		}
		request.ExpectedControlVersion = 1
		late, e := x.service.DecodeCancellation(performanceTestCanonical(t, request), worker.OperationID, "actual_cancel_late_"+x.f.nonce)
		if e != nil {
			return e
		}
		already, e := x.service.Cancel(ctx, x.actor, late, domain.ApprovedPerformanceCancellation{})
		if e != nil {
			return e
		}
		if already.Decision.Body.Disposition != "already_terminal" {
			t.Fatal("stale CAS rejected existing terminal receipt")
		}
		return nil
	})
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1`); n != 1 {
		t.Fatal("cancellation repeated terminal closure")
	}
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.ledger_transactions WHERE tenant_id=$1`); n != 1 {
		t.Fatal("cancellation double-credited wallet")
	}
}

func TestPerformanceOperationStorageTwoKeysCannotProcureSameQuoteTwice(t *testing.T) {
	x := operationActualFixture(t, 7, []domain.PerformanceQuotaSnapshot{operationHardRule()})
	seedOperationWallet(t, x)
	operationAdmit(t, x)
	copy := *x
	y := &copy
	var e error
	y.command, e = y.service.DecodeAccept(performanceTestCanonical(t, y.command.Request), "second_accept_"+x.f.nonce)
	if e != nil {
		t.Fatal(e)
	}
	y.approved.OperationID = performanceTestID(t, "perfop")
	y.approved.ReservationID = performanceTestID(t, "reservation")
	y.approved.Control.OperationID = y.approved.OperationID
	y.approved.Control.WorkerID = performanceTestID(t, "worker")
	y.approved.Control.AssignmentID = performanceTestID(t, "assignment")
	y.approved.Control.WriterID = performanceTestID(t, "writer")
	y.approved.Control.CommitKey = performanceTestID(t, "commit")
	y.input.SourceID = performanceTestID(t, "gensource")
	y.input.OperationID = y.approved.OperationID
	k, e := quoteWithin(y.f, y.quoteActor, func(ctx context.Context) error {
		g, e := y.content.LockGovernance(ctx, generationInputActor(y), content.GenerationWriteLock)
		if e != nil {
			return e
		}
		y.input.ExpectedGovernanceEpoch = g.Revision
		return operationAdmitInside(t, y, ctx)
	})
	if k != platform.KnownNotCommitted || !errors.Is(e, domain.ErrPerformanceOperationStateConflict) {
		t.Fatalf("second key procured acceptedquote: %s %v", k, e)
	}
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.performance_admissions WHERE tenant_id=$1`); n != 1 {
		t.Fatal("double admission")
	}
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_content.generation_sources WHERE tenant_id=$1`); n != 1 {
		t.Fatal("failed secondkey retained instruction")
	}
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.account_holds WHERE tenant_id=$1 AND held_units=7`); n != 1 {
		t.Fatal("double hold")
	}
}

func TestPerformanceOperationStorageOpenCapacity64KeepsExpiredAndOriginalProofs(t *testing.T) {
	first := operationActualFixture(t, 0, nil)
	operationAdmit(t, first)
	for i := 1; i < 64; i++ {
		until := time.Now().UTC().Add(750 * time.Millisecond)
		next := operationNextWithReferenceDeadline(t, first, first.admission.Admission.Body.InputSource, &until)
		operationAdmit(t, next)
	}
	if n := operationCount(t, first, `SELECT count(*)FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=$1 AND business_outcome='OPEN'`); n != 64 {
		t.Fatalf("inclusive64 boundary rejected: %d", n)
	}
	if n := operationCount(t, first, `SELECT count(*)FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=$1 AND expires_at_ns<=extract(epoch FROM clock_timestamp())*1000000000`); n < 1 {
		t.Fatal("fixture did not cover expired quotes retaining OPEN operations")
	}
	quoteCommit(t, first.f, first.quoteActor, func(ctx context.Context) error {
		old, e := first.service.Accept(ctx, first.actor, first.command, domain.ApprovedPerformanceAdmission{})
		if e != nil {
			return e
		}
		if old.Receipt != first.admission.Receipt {
			t.Fatal("capacity masked exact original")
		}
		return nil
	})
	until := time.Now().UTC().Add(5 * time.Second)
	extra := operationNextWithReferenceDeadline(t, first, first.admission.Admission.Body.InputSource, &until)
	k, e := quoteWithin(extra.f, extra.quoteActor, func(ctx context.Context) error { return operationAdmitInside(t, extra, ctx) })
	if k != platform.KnownNotCommitted || !errors.Is(e, domain.ErrPerformanceOperationCapacity) {
		t.Fatalf("65th open operation did not fail finite wholecapacity: %s %v", k, e)
	}
	if n := operationCount(t, first, `SELECT count(*)FROM dreamecho_content.generation_sources WHERE tenant_id=$1`); n != 64 {
		t.Fatalf("capacity failure retained newinput: %d", n)
	}
}
