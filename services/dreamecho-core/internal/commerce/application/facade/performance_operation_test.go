package facade

import (
	"bytes"
	"context"
	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func operationFixture(t *testing.T, name string) []byte {
	t.Helper()
	v, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", name+".json"))
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func operationCodec(t *testing.T) *PerformanceOperationService {
	t.Helper()
	v, _, _ := accountUnit(t)
	return NewPerformanceOperationService(nil, v.validator, PerformanceOperationOptions{})
}
func TestPerformanceOperationCodecHashesTypedInputBeforeOriginal(t *testing.T) {
	s := operationCodec(t)
	raw := operationFixture(t, "CreateAuthoringPerformanceOperationRequestV1")
	c, e := s.DecodeAccept(raw, "operation_accept_key_01")
	if e != nil {
		t.Fatal(e)
	}
	exact, e := accountCanonical(c.Request.Input)
	if e != nil || !bytes.Equal(exact, c.CanonicalInputJSON) || c.InputHash != accountHashBytes(exact) || c.InputCanonicalBytes != uint64(len(exact)) {
		t.Fatal("typed exact input not pinned", e)
	}
	var copy map[string]any
	if json.Unmarshal(raw, &copy) != nil {
		t.Fatal("fixture")
	}
	copy["input"].(map[string]any)["instruction"] = "É é 🧭\n literal\\u2028"
	changed, e := s.DecodeAccept(accountJSON(copy), "operation_accept_key_01")
	if e != nil || changed.InputHash == c.InputHash {
		t.Fatal("changed real input not distinguished", e)
	}
	for _, bad := range [][]byte{[]byte(`{"ownerScopeHash":"x","ownerScopeHash":"y"}`), []byte(`{"input":{"kind":"author_instruction","instruction":"\ud800","referenceSources":[]}}`), append([]byte{0xef, 0xbb, 0xbf}, raw...)} {
		if _, e := s.DecodeAccept(bad, "operation_accept_key_01"); e == nil {
			t.Fatal("lossy/duplicate/BOM raw input accepted")
		}
	}
}

// In-memory port evidence exercises application decisions only. It is neither
// a database transaction mock acceptance claim nor provider execution proof.
type operationMemory struct {
	quote          PerformanceQuoteRecord
	original       StoredPerformanceAdmissionOriginal
	now            time.Time
	calls          []string
	currentIntents []string
	lockedHook     func(*LockedPerformanceAdmissionFunding)
	state          StoredPerformanceOperationState
	terminal       StoredPerformanceTerminalOriginal
	cancellation   StoredPerformanceCancellationOriginal
	wallet         ports.PerformanceWalletRead
	tamper         bool
}

func (m *operationMemory) FindPerformanceAdmissionByKey(_ context.Context, _ PerformanceOperationActor, key string) (StoredPerformanceAdmissionOriginal, error) {
	m.calls = append(m.calls, "find")
	if m.original.Located && m.original.Record.Write.Receipt.IdempotencyKey != key {
		return StoredPerformanceAdmissionOriginal{}, nil
	}
	return m.original, nil
}
func (m *operationMemory) InspectPerformanceAdmission(_ context.Context, _ PerformanceOperationActor, _ PerformanceAdmissionOriginalQuery) (StoredPerformanceAdmissionOriginal, error) {
	m.calls = append(m.calls, "original")
	return m.original, nil
}
func (m *operationMemory) ReadPerformanceQuoteForAcceptance(context.Context, PerformanceOperationActor, string) (PerformanceQuoteRecord, error) {
	m.calls = append(m.calls, "quote")
	return m.quote, nil
}
func (m *operationMemory) ReadPerformanceOperationClock(context.Context) (time.Time, error) {
	return m.now, nil
}
func (m *operationMemory) LockPerformanceAdmissionFunding(_ context.Context, _ PerformanceOperationActor, r PerformanceAdmissionFundingRequest) (LockedPerformanceAdmissionFunding, error) {
	m.calls = append(m.calls, "lock")
	usage := []domain.PerformanceQuotaCounterSnapshot{}
	for _, w := range r.Quote.Plan.Windows {
		usage = append(usage, domain.PerformanceQuotaCounterSnapshot{Usage: PerformanceQuotaUsage{Window: w}})
	}
	v := LockedPerformanceAdmissionFunding{Now: m.now, Quote: m.quote, Control: r.Approved.Control, Usage: usage, Wallet: m.wallet}
	if m.lockedHook != nil {
		m.lockedHook(&v)
	}
	return v, nil
}
func (m *operationMemory) AppendPerformanceAdmission(_ context.Context, _ PerformanceOperationActor, p PersistPerformanceAdmission) (StoredPerformanceAdmissionOriginal, error) {
	m.calls = append(m.calls, "append")
	raw := accountJSON(p)
	if bytes.Contains(raw, []byte("保留")) {
		return StoredPerformanceAdmissionOriginal{}, errors.New("raw input reached financial port")
	}
	r := p.Record
	m.original = StoredPerformanceAdmissionOriginal{Located: true, Record: &r}
	if m.tamper {
		m.original.Record.Write.Receipt.RequestFingerprint = "sha256:" + strings.Repeat("0", 64)
	}
	return m.original, nil
}
func (m *operationMemory) ReadPerformanceOperationState(_ context.Context, a PerformanceOperationActor, _ string) (StoredPerformanceOperationState, error) {
	m.calls = append(m.calls, "current")
	m.currentIntents = append(m.currentIntents, a.Intent)
	return m.state, nil
}
func (m *operationMemory) ReadPerformanceWorkerOperationState(context.Context, PerformanceTerminalActor, string) (StoredPerformanceOperationState, error) {
	return m.state, nil
}
func (m *operationMemory) PreparePerformanceOperationResult(_ context.Context, a PerformanceTerminalActor, result PerformanceGeneratedResultReference, manifest string) (PerformanceControlWitness, error) {
	c := m.state.Control
	if c.Status == "prepared" {
		if c.PreparedResult != nil && operationSame(*c.PreparedResult, result) && c.PreparedManifestHash != nil && *c.PreparedManifestHash == manifest {
			return c, nil
		}
		return c, ErrPerformanceOperationStateConflict
	}
	c.Status = "prepared"
	c.ControlVersion++
	c.PreparedResult = &result
	c.PreparedManifestHash = &manifest
	at := m.now.Format(time.RFC3339Nano)
	c.PreparedAt = &at
	m.state.Control = c
	m.state.State.Body.Status = "prepared"
	m.state.State.Body.ControlVersion = c.ControlVersion
	h, tag, raw, e := operationTag("perfstate", m.state.State.Body)
	m.state.State.Metadata = PerformanceOperationStateMetadata{ContentHash: h, Tag: tag}
	m.state.CanonicalStateJSON = raw
	return c, e
}
func (m *operationMemory) InspectPerformanceTerminal(context.Context, PerformanceOperationActor, PerformanceTerminalOriginalQuery) (StoredPerformanceTerminalOriginal, error) {
	return m.terminal, nil
}
func (m *operationMemory) InspectPerformanceWorkerTerminal(context.Context, PerformanceTerminalActor, PerformanceTerminalOriginalQuery) (StoredPerformanceTerminalOriginal, error) {
	return m.terminal, nil
}
func (m *operationMemory) ApplyPerformanceTerminal(_ context.Context, _ PerformanceTerminalActor, p PersistPerformanceTerminal) (StoredPerformanceTerminalOriginal, error) {
	m.calls = append(m.calls, "terminal")
	r := p.Record
	m.terminal = StoredPerformanceTerminalOriginal{Located: true, Record: &r}
	return m.terminal, nil
}
func (m *operationMemory) InspectPerformanceCancellation(context.Context, PerformanceOperationActor, PerformanceCancellationOriginalQuery) (StoredPerformanceCancellationOriginal, error) {
	return m.cancellation, nil
}
func (m *operationMemory) AppendPerformanceCancellation(_ context.Context, _ PerformanceOperationActor, p PersistPerformanceCancellation) (StoredPerformanceCancellationOriginal, error) {
	m.calls = append(m.calls, "cancel")
	v := p.Write
	m.cancellation = StoredPerformanceCancellationOriginal{Located: true, Terminal: p.Terminal, Write: &v, CanonicalDecisionJSON: p.CanonicalDecisionJSON, CanonicalResponseJSON: p.CanonicalResponseJSON, DecisionHash: p.DecisionHash, ResponseHash: p.ResponseHash}
	return m.cancellation, nil
}
func (m *operationMemory) ReadPerformanceOperationWallet(context.Context, PerformanceOperationActor) (ports.PerformanceWalletRead, error) {
	return m.wallet, nil
}
func operationUnit(t *testing.T, paid bool) (*PerformanceOperationService, *operationMemory, PerformanceOperationActor, CreateAuthoringPerformanceCommand, ApprovedPerformanceAdmission) {
	return operationUnitWithPurpose(t, paid, false)
}
func operationUnitWithPurpose(t *testing.T, paid, scratch bool) (*PerformanceOperationService, *operationMemory, PerformanceOperationActor, CreateAuthoringPerformanceCommand, ApprovedPerformanceAdmission) {
	return operationUnitCapability(t, paid, scratch, "ugc_text", 16)
}
func operationUnitCapability(t *testing.T, paid, scratch bool, capability string, maxTags uint64) (*PerformanceOperationService, *operationMemory, PerformanceOperationActor, CreateAuthoringPerformanceCommand, ApprovedPerformanceAdmission) {
	t.Helper()
	qs, qm, qa, qc, source := quoteUnit(t)
	if capability == "ugc_tags" {
		var cat map[string]any
		if json.Unmarshal(source.CanonicalCatalogJSON, &cat) != nil {
			t.Fatal("catalog")
		}
		found := false
		for _, v := range cat["offers"].([]any) {
			offer := v.(map[string]any)
			if offer["capability"] == capability {
				qc.Request.Task.Selection.Capability = capability
				qc.Request.Task.Selection.OfferKey = offer["key"].(string)
				qc.Request.Task.Selection.ModeKey = nil
				source.Selection = qc.Request.Task.Selection
				found = true
				break
			}
		}
		if !found {
			t.Fatal("tag offer")
		}
		var err error
		qc.Request.Task.Parameters, err = accountCanonical(map[string]any{"kind": "tags", "maxTags": maxTags, "maxTagCharacters": 40, "maxOutputTokens": 128})
		if err != nil {
			t.Fatal(err)
		}
	}
	req := CreateAuthoringPerformanceRequest{}
	if json.Unmarshal(operationFixture(t, "CreateAuthoringPerformanceOperationRequestV1"), &req) != nil {
		t.Fatal("inputfixture")
	}
	req.OwnerScopeHash = source.OwnerScopeHash
	input, e := accountCanonical(req.Input)
	if e != nil {
		t.Fatal(e)
	}
	qc.Request.Task.InputHash = accountHashBytes(input)
	qc.Request.Task.InputCanonicalBytes = uint64(len(input))
	if !scratch {
		var purpose map[string]any
		if json.Unmarshal(qc.Request.Task.Purpose, &purpose) != nil {
			t.Fatal("purpose")
		}
		old := purpose["editor"].(map[string]any)
		purpose["editor"] = map[string]any{"kind": "character_asset", "characterAssetId": "de_characterasset_77777777777777777777777777", "revision": 1, "contentHash": old["contentHash"], "editorDraftKey": old["editorDraftKey"], "editGeneration": old["editGeneration"]}
		qc.Request.Task.Purpose, e = accountCanonical(purpose)
		if e != nil {
			t.Fatal(e)
		}
	}
	qc, e = qs.DecodeCreate(accountJSON(qc.Request), "d1_quote_key_123456", "authoring_performance_quote.create")
	if e != nil {
		t.Fatal(e)
	}
	if paid {
		source.RetailBaseUnits = 17
	}
	// Build a coherent unrestricted public catalog for this explicit unit offer.
	// Pricing/source admission, not a fabricated real provider, is under test.
	var catalog map[string]any
	if json.Unmarshal(source.CanonicalCatalogJSON, &catalog) != nil {
		t.Fatal("catalog")
	}
	found := false
	for _, v := range catalog["offers"].([]any) {
		offer := v.(map[string]any)
		if offer["key"] == qc.Request.Task.Selection.OfferKey {
			offer["fixedDiamondUnits"] = source.RetailBaseUnits.String()
			offer["requiredModeKeys"] = []any{}
			found = true
		}
	}
	if !found {
		t.Fatal("unit offer missing")
	}
	source.CanonicalCatalogJSON, e = accountCanonical(catalog)
	if e != nil {
		t.Fatal(e)
	}
	source.CatalogTag = `"dreamecho-capability-catalog-` + accountHashBytes(source.CanonicalCatalogJSON)[7:] + `"`
	qc.Request.CatalogTag = source.CatalogTag
	qc, e = qs.DecodeCreate(accountJSON(qc.Request), "d1_quote_key_123456", "authoring_performance_quote.create")
	if e != nil {
		t.Fatal(e)
	}
	out, e := qs.IssueQuote(context.Background(), qa, qc, source)
	if e != nil {
		t.Fatal(e)
	}
	task, _ := accountCanonical(out.Quote.Terms.Task)
	req.Acceptance = PerformanceQuoteAcceptance{Kind: "performance_quote", QuoteID: out.Quote.Metadata.QuoteID, QuoteTag: out.Quote.Metadata.ETag, PriceVersion: out.Quote.Terms.Price.PriceVersion, TaskHash: accountHashBytes(task)}
	m := &operationMemory{quote: qm.original.Record, now: qm.now, wallet: domain.PerformanceWalletSnapshot{Currency: "CREDIT"}}
	s := NewPerformanceOperationService(m, qs.validator, PerformanceOperationOptions{NewID: func(kind string) string { return "de_" + kind + "_55555555555555555555555555" }})
	a := PerformanceOperationActor{TenantID: qa.TenantID, PrincipalID: qa.PrincipalID, Region: qa.Region, RequiredRole: "AUTHOR", AuthorizationVersion: 1, SubjectExpiresAt: qm.now.Add(time.Hour).Format(time.RFC3339Nano), Intent: "operation_create"}
	c, e := s.DecodeAccept(accountJSON(req), "d1_accept_key_123456")
	if e != nil {
		t.Fatal(e)
	}
	op := "de_perfop_44444444444444444444444444"
	hash := "sha256:" + strings.Repeat("d", 64)
	p := ApprovedPerformanceAdmission{OperationID: op, ReservationID: "de_reservation_44444444444444444444444444", QuotePrivateHash: m.quote.PrivateHash, Source: source, Input: PerformanceContentWitness{Source: PerformanceGenerationSourceReference{OwnerScopeHash: req.OwnerScopeHash, SourceID: "de_gensource_44444444444444444444444444", SourceRevision: 1, ContentHash: c.InputHash}, Kind: "INPUT", OperationID: op, CanonicalBytes: c.InputCanonicalBytes, SourceEpoch: 1, OwnerFence: 1, DAGHash: hash, CertificateHash: hash}, Readiness: PerformanceExecutionReadinessWitness{OwnerScopeHash: req.OwnerScopeHash, Capability: qc.Request.Task.Selection.Capability, OfferKey: qc.Request.Task.Selection.OfferKey, ExecutionKind: "synthetic_fixture", ConfigurationHash: hash, EvidenceHash: hash, ValidUntil: out.Quote.Metadata.ExpiresAt}, Control: PerformanceControlWitness{OperationID: op, Status: "accepted", ControlVersion: 1, Fence: 1, AuthorityGeneration: 1, WriterID: "de_writer_44444444444444444444444444", WorkerID: "de_worker_44444444444444444444444444", AssignmentID: "de_assignment_44444444444444444444444444", AssignedServiceLogin: "dreamecho_core", WriterEvidenceHash: hash}, AdmissionValidUntil: out.Quote.Metadata.ExpiresAt}
	p.Control.CommitKey = "de_commit_44444444444444444444444444"
	p.Control.ExecutionDeadlineAt = m.now.Add(90 * time.Second).Format(time.RFC3339Nano)
	p.Input.DependencyManifestHash = hash
	return s, m, a, c, p
}
func TestPerformanceOperationScratchRequiresUnavailableSourceBeforeFunding(t *testing.T) {
	s, m, a, c, p := operationUnitWithPurpose(t, false, true)
	if _, e := s.Accept(context.Background(), a, c, p); !errors.Is(e, ErrPerformanceOperationUnavailable) {
		t.Fatal("scratch accepted without savedbaseline", e)
	}
	if strings.Contains(strings.Join(m.calls, ","), "lock") || strings.Contains(strings.Join(m.calls, ","), "append") {
		t.Fatal("scratch reached financial locks/effects")
	}
}
func TestPerformanceOperationAcceptanceOriginalWinsBeforeFreshFunding(t *testing.T) {
	s, m, a, c, p := operationUnit(t, false)
	write, e := s.Accept(context.Background(), a, c, p)
	if e != nil {
		t.Fatal(e)
	}
	if write.Admission.Body.Funding.Phase != "OPEN" || write.Admission.Body.Funding.Money.HeldUnits != 0 {
		t.Fatal("not real zerocharge admission")
	}
	m.calls = nil
	old, e := s.Accept(context.Background(), a, c, ApprovedPerformanceAdmission{})
	if e != nil || !operationSame(old, write) || strings.Join(m.calls, ",") != "find" {
		t.Fatalf("original depended on fresh funding %v %v", m.calls, e)
	}
	c.Request.Input.Instruction = "different"
	m.calls = nil
	if _, e := s.Accept(context.Background(), a, c, p); e == nil || len(m.calls) != 0 {
		t.Fatal("changed input reached original lookup", m.calls, e)
	}
}
func TestPerformanceOperationPaidAbsentAndPostLockExpiryAreKnownRejections(t *testing.T) {
	s, m, a, c, p := operationUnit(t, true)
	if _, e := s.Accept(context.Background(), a, c, p); !errors.Is(e, domain.ErrInsufficientCredits) {
		t.Fatal("paid absent wallet", e)
	}
	if strings.Contains(strings.Join(m.calls, ","), "append") {
		t.Fatal("insufficient acceptance persisted")
	}
	s, m, a, c, p = operationUnit(t, false)
	m.lockedHook = func(v *LockedPerformanceAdmissionFunding) { v.Now = v.Now.Add(121 * time.Second) }
	if _, e := s.Accept(context.Background(), a, c, p); !errors.Is(e, ErrPerformanceQuoteExpired) {
		t.Fatal("post lock quote expiry", e)
	}
}
func TestPerformanceOperationCanonicalEqualityPreservesNullZeroAndFalse(t *testing.T) {
	if !operationSame(nil, nil) || operationSame(nil, "null") || operationSame(0, false) || operationSame("0", 0) {
		t.Fatal("canonical scalar/null comparison collapsed or rejected values")
	}
}
func TestPerformanceOperationCurrentAndWalletSeparateImmutableAndMutableProof(t *testing.T) {
	s, m, a, c, p := operationUnit(t, false)
	write, e := s.Accept(context.Background(), a, c, p)
	if e != nil {
		t.Fatal(e)
	}
	body := PerformanceOperationStateBody{Admission: write.Admission, ControlVersion: p.Control.ControlVersion, Fence: p.Control.Fence, AuthorityGeneration: p.Control.AuthorityGeneration, Status: "accepted", Funding: write.Admission.Body.Funding, Terminal: nil}
	hash, tag, raw, e := operationTag("perfstate", body)
	if e != nil {
		t.Fatal(e)
	}
	m.state = StoredPerformanceOperationState{State: PerformanceOperationState{Body: body, Metadata: PerformanceOperationStateMetadata{ContentHash: hash, Tag: tag}}, Admission: *m.original.Record, Funding: m.original.Record.Funding, Control: p.Control, CanonicalStateJSON: raw}
	current, e := s.ReadCurrent(context.Background(), a, p.OperationID)
	if e != nil || current.Body.Status != "accepted" {
		t.Fatal(e)
	}
	m.state.State.Body.ControlVersion++
	if _, e := s.ReadCurrent(context.Background(), a, p.OperationID); e == nil {
		t.Fatal("typed current diverged from canonical proof")
	}
	wallet, e := s.ReadWallet(context.Background(), a)
	if e != nil || wallet.Kind != "absent" || wallet.Wallet != nil || wallet.PostedBalance == nil || *wallet.PostedBalance != 0 {
		t.Fatal("absent wallet got invented identity", e)
	}
	m.wallet.Exists = true
	m.wallet.AccountID = "de_wallet_88888888888888888888888888"
	m.wallet.Balance = 19
	m.wallet.Held = 2
	m.wallet.Available = 17
	m.wallet.Revision = 3
	wallet, e = s.ReadWallet(context.Background(), a)
	if e != nil || wallet.Kind != "existing" || len(wallet.Wallet) == 0 {
		t.Fatal(e)
	}
	m.wallet.Available = 18
	if _, e := s.ReadWallet(context.Background(), a); e == nil {
		t.Fatal("incoherent wallet accepted")
	}
}
func TestPerformanceOperationCodecClosedOriginalAndCancellation(t *testing.T) {
	s := operationCodec(t)
	q, e := s.DecodeAdmissionOriginal(operationFixture(t, "PerformanceAdmissionOriginalReadQueryV1"))
	if e != nil {
		t.Fatal(e)
	}
	if q.OperationType != "authoring_performance_operation.create" || q.TargetID != "authoring-performance-operations" {
		t.Fatal("wrong closed family")
	}
	raw := operationFixture(t, "RequestAuthoringPerformanceCancellationV1")
	c, e := s.DecodeCancellation(raw, "de_perfop_00000000000000000000000000", "operation_cancel_key_01")
	if e != nil {
		t.Fatal(e)
	}
	h, e := accountCanonical(map[string]any{"kind": "dreamecho.authoring_performance_operation.cancel.v1", "operationId": c.OperationID, "request": c.Request})
	if e != nil || c.RequestFingerprint != accountHashBytes(h) {
		t.Fatal("cancel FP mismatch")
	}
}
