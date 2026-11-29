package facade

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/platform/wire"
)

func adoptionFixture(t *testing.T) (*GenerationAdoptionService, map[string]json.RawMessage, GenerationAdoptionReceipt) {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..", "..", "..", "contracts")
	schema, e := os.ReadFile(filepath.Join(root, "json-schema", "dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(schema)
	if e != nil {
		t.Fatal(e)
	}
	corpus, e := os.ReadFile(filepath.Join(root, "examples", "policies", "GenerationAdoptionGoldenCorpus.json"))
	if e != nil {
		t.Fatal(e)
	}
	var c struct {
		Requests map[string]json.RawMessage
		Receipt  GenerationAdoptionReceipt
	}
	if e = json.Unmarshal(corpus, &c); e != nil {
		t.Fatal(e)
	}
	return NewGenerationAdoptionService(nil, v, nil, nil, nil), c.Requests, c.Receipt
}
func TestGenerationAdoptionDecoderBindsExactEditorWithoutChangingInput(t *testing.T) {
	s, requests, _ := adoptionFixture(t)
	for name, raw := range requests {
		t.Run(name, func(t *testing.T) {
			before := string(raw)
			r, fp, e := s.Decode(raw)
			if e != nil {
				t.Fatal(e)
			}
			if string(raw) != before || !domain.ValidHash(fp) {
				t.Fatal("decoder changed caller or omitted fingerprint")
			}
			r.Definition[0] = '!'
			if string(raw) != before {
				t.Fatal("definition aliases request")
			}
		})
	}
	r, fp, e := s.Decode(requests["characterText"])
	if e != nil {
		t.Fatal(e)
	}
	var body map[string]any
	if e = json.Unmarshal(r.Definition, &body); e != nil {
		t.Fatal(e)
	}
	body["displayName"] = "Another reviewed name"
	r.Definition, _ = json.Marshal(body)
	changed, _ := json.Marshal(r)
	_, next, e := s.Decode(changed)
	if e != nil || fp == next {
		t.Fatal("other unsaved field not bound", e)
	}
}
func TestGenerationAdoptionRawNumberCannotRoundIntoValidTargetRevision(t *testing.T) {
	s, requests, _ := adoptionFixture(t)
	r, _, e := s.Decode(requests["characterText"])
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := generationCanonicalValue(r)
	raw = bytes.Replace(raw, []byte(`"revision":1`), []byte(`"revision":1.00000000000000001`), 1)
	if s.validator.Validate("#/$defs/GenerationAdoptionRequestV1", raw) == nil {
		t.Fatal("fixture must fail actual raw schema")
	}
	if _, _, e = s.Decode(raw); e == nil {
		t.Fatal("raw fractional revision rounded into an integer before validation")
	}
}

type adoptionOriginalStore struct {
	record domain.StoredGenerationAdoption
	fresh  int
}

func (s *adoptionOriginalStore) LockGenerationAdoptionKey(context.Context, domain.Scope, string) error {
	s.fresh++
	return ErrInvalid
}
func (s *adoptionOriginalStore) LockGenerationAdoptionSource(context.Context, domain.GenerationSourceActor, domain.GenerationAdoptionSourceQuery) error {
	s.fresh++
	return ErrInvalid
}
func (s *adoptionOriginalStore) InspectGenerationAdoption(context.Context, domain.Scope, domain.GenerationAdoptionOriginalQuery) (domain.StoredGenerationAdoption, error) {
	return s.record, nil
}
func (s *adoptionOriginalStore) PrepareGenerationAdoption(context.Context, domain.PreparedGenerationAdoption) error {
	s.fresh++
	return ErrInvalid
}
func (s *adoptionOriginalStore) AppendGenerationAdoption(context.Context, domain.Scope, domain.GenerationAdoptionReceipt) (domain.StoredGenerationAdoption, error) {
	s.fresh++
	return domain.StoredGenerationAdoption{}, ErrInvalid
}
func TestGenerationAdoptionOriginalNeedsNoFreshSourceTargetOrExecution(t *testing.T) {
	s, requests, receipt := adoptionFixture(t)
	a := generationSourceAuthor()
	a.Purpose = "author_result_read"
	owner, _ := GenerationSourceScopeHash(a.Scope)
	receipt.OwnerScopeHash = owner
	receipt.Source.OwnerScopeHash = owner
	receipt.ResultSource.OwnerScopeHash = owner
	request, _, e := s.Decode(requests["characterText"])
	if e != nil {
		t.Fatal(e)
	}
	request.OwnerScopeHash = owner
	request.Source.OwnerScopeHash = owner
	requestJSON, _ := json.Marshal(request)
	_, fp, e := s.Decode(requestJSON)
	if e != nil {
		t.Fatal(e)
	}
	receipt.RequestFingerprint = fp
	raw, _ := generationCanonicalValue(receipt)
	store := &adoptionOriginalStore{record: domain.StoredGenerationAdoption{Receipt: receipt, CanonicalReceiptJSON: raw, Replayed: true}}
	s.store = store
	// The immutable request is structurally validated; fresh source validation is
	// forbidden on a located original, even when every fresh subsystem is absent.
	got, e := s.Adopt(context.Background(), GenerationAdoptionCommand{Actor: a, OperationID: "de_operation_" + strings.Repeat("1", 26), IdempotencyKey: receipt.IdempotencyKey, RequestFingerprint: receipt.RequestFingerprint, Request: request})
	if e != nil || got.Receipt.OperationID != receipt.OperationID || store.fresh != 0 {
		t.Fatal("original depended on fresh service", e, store.fresh)
	}
}
func TestGenerationAdoptionOriginalRecomputesMetadataFingerprint(t *testing.T) {
	s, _, receipt := adoptionFixture(t)
	scope := generationSourceAuthor().Scope
	owner, _ := GenerationSourceScopeHash(scope)
	receipt.OwnerScopeHash = owner
	receipt.Source.OwnerScopeHash = owner
	receipt.ResultSource.OwnerScopeHash = owner
	fpJSON, _ := generationCanonicalValue(map[string]any{"kind": "dreamecho.content_generation.adopt.v1", "ownerScopeHash": owner, "source": receipt.Source, "target": receipt.Previous, "field": receipt.Field, "definitionHash": receipt.DefinitionHash})
	receipt.RequestFingerprint = generationHash(fpJSON)
	for _, name := range []string{"definition_hash", "field", "source_result"} {
		t.Run(name, func(t *testing.T) {
			r := receipt
			switch name {
			case "definition_hash":
				r.DefinitionHash = "sha256:" + strings.Repeat("f", 64)
			case "field":
				r.Field = "tags"
			case "source_result":
				r.Source.ResultID = "de_perfresult_" + strings.Repeat("2", 26)
			}
			raw, _ := generationCanonicalValue(r)
			s.store = &adoptionOriginalStore{record: domain.StoredGenerationAdoption{Receipt: r, CanonicalReceiptJSON: raw}}
			if _, e := s.Inspect(context.Background(), scope, GenerationAdoptionOriginalQuery{OwnerScopeHash: owner, IdempotencyKey: receipt.IdempotencyKey, RequestFingerprint: receipt.RequestFingerprint}); e == nil {
				t.Fatal("metadata tampering accepted under old fingerprint")
			}
		})
	}
}
