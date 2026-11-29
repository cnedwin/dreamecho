package facade

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
)

func generationResultFixture(t *testing.T) (*PublicCore, commerce.PerformanceOperationState, content.GenerationSourceRecord, authorGenerationResultQuery) {
	t.Helper()
	service, _, _ := policyUnitFixture(t)
	p := NewPublicCore(PublicCoreConfig{Validator: service.validator})
	root := filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted")
	load := func(name string, value any) {
		t.Helper()
		raw, e := os.ReadFile(filepath.Join(root, name+".json"))
		if e != nil || json.Unmarshal(raw, value) != nil {
			t.Fatal("synthetic contract fixture", name, e)
		}
	}
	var admission commerce.PerformanceAdmission
	load("PerformanceAdmissionV1", &admission)
	var terminal commerce.PerformanceTerminal
	load("PerformanceTerminalV1", &terminal)
	var result struct {
		Payload json.RawMessage `json:"payload"`
	}
	load("PerformanceAuthorResultBodyV1", &result)
	var positive commerce.PerformanceCommittedTerminalBody
	if json.Unmarshal(terminal.Body, &positive) != nil {
		t.Fatal("positive")
	}
	body, e := canonical(result.Payload)
	if e != nil {
		t.Fatal(e)
	}
	state := commerce.PerformanceOperationState{Body: commerce.PerformanceOperationStateBody{Admission: admission, Status: "committed", Terminal: &terminal}}
	ref := positive.Result.Source
	source := content.GenerationSourceRecord{Metadata: content.GenerationSourceMetadata{Reference: content.GenerationSourceReference{OwnerScopeHash: ref.OwnerScopeHash, SourceID: ref.SourceID, SourceRevision: ref.SourceRevision, ContentHash: ref.ContentHash}, OperationID: positive.OperationID, Kind: content.GenerationResult, CanonicalBytes: uint64(len(body)), BodyState: content.GenerationAvailable}, CanonicalBody: body, ResolvedState: content.GenerationAvailable}
	query := authorGenerationResultQuery{OwnerScopeHash: admission.Body.OwnerScopeHash, OperationID: admission.Body.OperationID, AdmissionContentHash: admission.Metadata.ContentHash, TerminalContentHash: terminal.Metadata.ContentHash, ResultID: positive.Result.ResultID, ResultContentHash: positive.Result.ContentHash}
	return p, state, source, query
}
func TestAuthorGenerationResultRequiresPositiveReceiptAndExactGovernedBody(t *testing.T) {
	p, state, source, query := generationResultFixture(t)
	response, e := p.authorGenerationResultResponse(state, source, query)
	if e != nil || response.Status != 200 {
		t.Fatal("valid synthetic bound result", e)
	}
	source.CanonicalBody = append(source.CanonicalBody, ' ')
	if _, e = p.authorGenerationResultResponse(state, source, query); !errors.Is(e, content.ErrGenerationSourceUnavailable) {
		t.Fatal("modified actual body accepted", e)
	}
	p, state, source, query = generationResultFixture(t)
	state.Body.Status = "prepared"
	if response, e = p.authorGenerationResultResponse(state, source, query); e == nil || len(response.Body) > 0 {
		t.Fatal("prepared unpaid candidate escaped", e)
	}
}
func TestAuthorGenerationErasedResultCannotResurrectFromFinancialOriginal(t *testing.T) {
	p, state, source, query := generationResultFixture(t)
	source.CanonicalBody = nil
	source.ResolvedState = content.GenerationErased
	if response, e := p.authorGenerationResultResponse(state, source, query); !errors.Is(e, content.ErrGenerationSourceErased) || len(response.Body) > 0 {
		t.Fatal("erased positive body resurrected or exposed", e)
	}
	query.TerminalContentHash = query.AdmissionContentHash
	if _, e := p.authorGenerationResultResponse(state, source, query); !errors.Is(e, commerce.ErrPerformanceOperationStateConflict) {
		t.Fatal("wrong receipt became body-erasure oracle", e)
	}
}

func TestAuthorGenerationResultRejectsCoherentPayloadBeyondReviewedMaxTags(t *testing.T) {
	p, state, source, _ := generationResultFixture(t)
	var v struct {
		Admission commerce.PerformanceAdmission
		Terminal  commerce.PerformanceTerminal
		Result    struct{ Payload json.RawMessage }
	}
	raw, e := os.ReadFile(filepath.Join("testdata", "author-generation-tags-reviewed-overflow.json"))
	if e != nil || json.Unmarshal(raw, &v) != nil {
		t.Fatal(e)
	}
	if e = p.config.Validator.Validate("#/$defs/PerformanceAdmissionV1", mustPolicyJSON(v.Admission)); e != nil {
		t.Fatal("coherent admission shape", e)
	}
	var positive commerce.PerformanceCommittedTerminalBody
	if json.Unmarshal(v.Terminal.Body, &positive) != nil {
		t.Fatal("terminal")
	}
	body, e := canonical(v.Result.Payload)
	if e != nil {
		t.Fatal(e)
	}
	state.Body.Admission = v.Admission
	state.Body.Terminal = &v.Terminal
	ref := positive.Result.Source
	source.Metadata.Reference = content.GenerationSourceReference{OwnerScopeHash: ref.OwnerScopeHash, SourceID: ref.SourceID, SourceRevision: ref.SourceRevision, ContentHash: ref.ContentHash}
	source.Metadata.OperationID = positive.OperationID
	source.Metadata.CanonicalBytes = uint64(len(body))
	source.CanonicalBody = body
	query := authorGenerationResultQuery{OwnerScopeHash: v.Admission.Body.OwnerScopeHash, OperationID: v.Admission.Body.OperationID, AdmissionContentHash: v.Admission.Metadata.ContentHash, TerminalContentHash: v.Terminal.Metadata.ContentHash, ResultID: positive.Result.ResultID, ResultContentHash: positive.Result.ContentHash}
	response, e := p.authorGenerationResultResponse(state, source, query)
	if e == nil {
		t.Fatalf("reviewed maxTags1 returned six-tag body status%d: %s", response.Status, response.Body)
	}
}
