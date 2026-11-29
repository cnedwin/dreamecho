package facade

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
)

type GenerationAdoptionTarget = domain.GenerationAdoptionTarget
type GenerationAdoptionSourceQuery = domain.GenerationAdoptionSourceQuery
type GenerationAdoptionRequest = domain.GenerationAdoptionRequest
type GenerationAdoptionOriginalQuery = domain.GenerationAdoptionOriginalQuery
type GenerationAdoptionReceipt = domain.GenerationAdoptionReceipt
type GenerationAdoptionCommand = domain.GenerationAdoptionCommand
type StoredGenerationAdoption = domain.StoredGenerationAdoption

// This service cannot generate, charge, settle, or publish. Operations verifies
// the genuine terminal and the retained Content prefix before calling Adopt.
// SQL independently binds the actual terminal, source, target and new revision.
type GenerationAdoptionService struct {
	store      ports.GenerationAdoptionStore
	validator  ports.GenerationSourceValidator
	sources    *GenerationSourceService
	characters *CharacterService
	drafts     *Service
}

func NewGenerationAdoptionService(st ports.GenerationAdoptionStore, v ports.GenerationSourceValidator, sources *GenerationSourceService, characters *CharacterService, drafts *Service) *GenerationAdoptionService {
	return &GenerationAdoptionService{st, v, sources, characters, drafts}
}
func (s *GenerationAdoptionService) Decode(raw []byte) (GenerationAdoptionRequest, string, error) {
	var r GenerationAdoptionRequest
	if s == nil || s.validator == nil || len(raw) < 2 || len(raw) > domain.MaxGenerationAdoptionRequestBytes {
		return r, "", ErrInvalid
	}
	snapshot := bytes.Clone(raw)
	if s.validator.Validate("#/$defs/GenerationAdoptionRequestV1", snapshot) != nil {
		return r, "", ErrInvalid
	}
	canonical, e := generationCanonical(snapshot)
	if e != nil || s.validator.Validate("#/$defs/GenerationAdoptionRequestV1", canonical) != nil || json.Unmarshal(canonical, &r) != nil || r.Validate() != nil {
		return r, "", ErrInvalid
	}
	r.Definition, e = generationCanonical(r.Definition)
	if e != nil {
		return r, "", ErrInvalid
	}
	fingerprint, e := generationCanonicalValue(map[string]any{"kind": "dreamecho.content_generation.adopt.v1", "ownerScopeHash": r.OwnerScopeHash, "source": r.Source, "target": r.Target, "field": r.Field, "definitionHash": generationHash(r.Definition)})
	if e != nil {
		return r, "", ErrInvalid
	}
	return r, generationHash(fingerprint), nil
}
func (s *GenerationAdoptionService) Inspect(ctx context.Context, scope Scope, q GenerationAdoptionOriginalQuery) (StoredGenerationAdoption, error) {
	if s == nil || s.store == nil || s.validator == nil {
		return StoredGenerationAdoption{}, ErrGenerationSourceUnavailable
	}
	owner, e := GenerationSourceScopeHash(scope)
	if e != nil || q.OwnerScopeHash != owner || !domain.ValidKey(q.IdempotencyKey) || !domain.ValidHash(q.RequestFingerprint) {
		return StoredGenerationAdoption{}, ErrInvalid
	}
	out, e := s.store.InspectGenerationAdoption(ctx, scope, q)
	if e != nil {
		return out, e
	}
	raw, e := generationCanonical(out.CanonicalReceiptJSON)
	if e != nil || !bytes.Equal(raw, out.CanonicalReceiptJSON) || len(raw) > 16384 || s.validator.Validate("#/$defs/GenerationAdoptionReceiptV1", raw) != nil {
		return StoredGenerationAdoption{}, ErrGenerationSourceUnavailable
	}
	var receipt GenerationAdoptionReceipt
	if json.Unmarshal(raw, &receipt) != nil || receipt.OwnerScopeHash != owner || receipt.RequestFingerprint != q.RequestFingerprint || receipt.IdempotencyKey != q.IdempotencyKey {
		return StoredGenerationAdoption{}, ErrConflict
	}
	fingerprint, e := generationCanonicalValue(map[string]any{"kind": "dreamecho.content_generation.adopt.v1", "ownerScopeHash": receipt.OwnerScopeHash, "source": receipt.Source, "target": receipt.Previous, "field": receipt.Field, "definitionHash": receipt.DefinitionHash})
	if e != nil || generationHash(fingerprint) != q.RequestFingerprint {
		return StoredGenerationAdoption{}, ErrConflict
	}
	out.Receipt = receipt
	out.CanonicalReceiptJSON = bytes.Clone(raw)
	return out, nil
}
func (s *GenerationAdoptionService) LockCommand(ctx context.Context, scope Scope, key string) error {
	if s == nil || s.store == nil {
		return ErrGenerationSourceUnavailable
	}
	if scope.Validate() != nil || !domain.ValidKey(key) {
		return ErrInvalid
	}
	return s.store.LockGenerationAdoptionKey(ctx, scope, key)
}

// LockSourceOperation pins the fresh adoption prefix before a caller reads
// mutable Commerce control. Exact originals must be inspected first. The store
// retains actual Content governance -> source operation advisory; this is only
// lock ordering, never proof of a terminal, source body, target or permission.
func (s *GenerationAdoptionService) LockSourceOperation(ctx context.Context, actor GenerationSourceActor, source GenerationAdoptionSourceQuery) error {
	if s == nil || s.store == nil {
		return ErrGenerationSourceUnavailable
	}
	owner, e := GenerationSourceScopeHash(actor.Scope)
	if e != nil || actor.Validate() != nil || actor.Purpose != "author_result_read" || source.Validate() != nil || source.OwnerScopeHash != owner {
		return ErrInvalid
	}
	return s.store.LockGenerationAdoptionSource(ctx, actor, source)
}

func (s *GenerationAdoptionService) Adopt(ctx context.Context, c GenerationAdoptionCommand) (StoredGenerationAdoption, error) {
	var out StoredGenerationAdoption
	if s == nil || s.store == nil || s.validator == nil {
		return out, ErrGenerationSourceUnavailable
	}
	owner, e := GenerationSourceScopeHash(c.Actor.Scope)
	if e != nil || c.Actor.Validate() != nil || c.Actor.Purpose != "author_result_read" || c.Request.Validate() != nil || c.Request.OwnerScopeHash != owner || !domain.TypedID(c.OperationID, "operation") || !domain.ValidKey(c.IdempotencyKey) || !domain.ValidHash(c.RequestFingerprint) {
		return out, ErrInvalid
	}
	requestJSON, e := generationCanonicalValue(c.Request)
	if e != nil {
		return out, ErrInvalid
	}
	request, fp, e := s.Decode(requestJSON)
	if e != nil || fp != c.RequestFingerprint {
		return out, ErrInvalid
	}
	c.Request = request
	q := GenerationAdoptionOriginalQuery{OwnerScopeHash: owner, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint}
	if out, e = s.Inspect(ctx, c.Actor.Scope, q); e == nil {
		return out, nil
	} else if !errors.Is(e, ErrNotFound) {
		return out, e
	}
	if e = s.LockCommand(ctx, c.Actor.Scope, c.IdempotencyKey); e != nil {
		return out, e
	}
	if out, e = s.Inspect(ctx, c.Actor.Scope, q); e == nil {
		return out, nil
	} else if !errors.Is(e, ErrNotFound) {
		return out, e
	}
	if s.sources == nil || s.characters == nil || s.drafts == nil {
		return out, ErrGenerationSourceUnavailable
	}
	// Retain the exclusive owner/governance barrier through source read, target
	// CAS, lineage insertion and the receipt. The same caller transaction owns it.
	if e = s.LockSourceOperation(ctx, c.Actor, c.Request.Source); e != nil {
		return out, e
	}
	if c.ResultSource.Validate() != nil || c.ResultSource.OwnerScopeHash != owner || c.ResultSource.ContentHash != c.Request.Source.ResultContentHash {
		return out, ErrInvalid
	}
	source, e := s.sources.Read(ctx, c.Actor, c.ResultSource)
	if e != nil {
		return out, e
	}
	if source.ResolvedState == GenerationErased {
		return out, ErrGenerationSourceErased
	}
	if source.Metadata.Kind != GenerationResult || source.Metadata.OperationID != c.Request.Source.OperationID || source.ResolvedState != GenerationAvailable {
		return out, ErrGenerationSourceUnavailable
	}
	next, e := ApplyGenerationAdoptionField(c.Request.Field, c.Request.Definition, source.CanonicalBody)
	if e != nil {
		return out, e
	}
	expected := c.Request.Target
	// Use the ordinary decoder and save API: unsupported/free fields are never
	// removed to make a generated candidate fit the target definition.
	raw, e := generationCanonicalValue(map[string]any{"definition": json.RawMessage(next)})
	if e != nil {
		return out, ErrInvalid
	}
	childKey := "generation_adopt_" + c.OperationID[len("de_operation_"):]
	receipt := GenerationAdoptionReceipt{OperationID: c.OperationID, OwnerScopeHash: owner, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, Source: c.Request.Source, ResultSource: c.ResultSource, Field: c.Request.Field, Previous: expected, DefinitionHash: generationHash(c.Request.Definition)}
	if expected.Kind == "character_asset" {
		head, err := s.characters.GetHead(ctx, c.Actor.Scope, expected.CharacterAssetID)
		if err != nil {
			return out, err
		}
		m := head.Metadata
		if m.Revision != expected.Revision || m.ContentHash != expected.ContentHash || m.ETag != expected.ETag {
			return out, ErrETagConflict
		}
		if head.Snapshot.Availability != domain.Available {
			return out, ErrSuppressed
		}
		if _, err = s.characters.DecodeUpdate(expected.CharacterAssetID, expected.ETag, raw); err != nil {
			return out, err
		}
		if err = s.store.PrepareGenerationAdoption(ctx, domain.PreparedGenerationAdoption{Command: c, CanonicalDefinitionJSON: bytes.Clone(c.Request.Definition), DefinitionHash: receipt.DefinitionHash}); err != nil {
			return out, err
		}
		saved, err := s.characters.Update(ctx, c.Actor.Scope, CharacterUpdateCommand{OperationID: c.OperationID, CharacterAssetID: expected.CharacterAssetID, IdempotencyKey: childKey, IfMatch: expected.ETag, RequestJSON: raw, SessionEpoch: c.Actor.SessionEpoch, AuthorizationVersion: c.Actor.AuthorizationVersion})
		if err != nil {
			return out, err
		}
		receipt.Metadata = GenerationAdoptionTarget{Kind: expected.Kind, CharacterAssetID: m.CharacterAssetID, Revision: saved.Receipt.Metadata.Revision, ContentHash: saved.Receipt.Metadata.ContentHash, ETag: saved.Receipt.Metadata.ETag}
	} else {
		head, err := s.drafts.GetHead(ctx, c.Actor.Scope, expected.PackageID)
		if err != nil {
			return out, err
		}
		m := head.Metadata
		if m.PackageID != expected.PackageID || m.DraftID != expected.DraftID || m.Revision != expected.Revision || m.ContentHash != expected.ContentHash || m.ETag != expected.ETag || m.Locale != expected.Locale {
			return out, ErrETagConflict
		}
		if head.Snapshot.Availability != domain.Available {
			return out, ErrSuppressed
		}
		raw, e = generationCanonicalValue(map[string]any{"definition": json.RawMessage(next), "locale": expected.Locale})
		if e != nil {
			return out, e
		}
		if _, err = s.drafts.DecodeUpdate(expected.PackageID, expected.ETag, raw); err != nil {
			return out, err
		}
		if err = s.store.PrepareGenerationAdoption(ctx, domain.PreparedGenerationAdoption{Command: c, CanonicalDefinitionJSON: bytes.Clone(c.Request.Definition), DefinitionHash: receipt.DefinitionHash}); err != nil {
			return out, err
		}
		saved, err := s.drafts.Update(ctx, c.Actor.Scope, UpdateCommand{OperationID: c.OperationID, PackageID: expected.PackageID, IdempotencyKey: childKey, IfMatch: expected.ETag, RequestJSON: raw, SessionEpoch: c.Actor.SessionEpoch, AuthorizationVersion: c.Actor.AuthorizationVersion})
		if err != nil {
			return out, err
		}
		receipt.Metadata = GenerationAdoptionTarget{Kind: expected.Kind, PackageID: m.PackageID, DraftID: m.DraftID, Revision: saved.Receipt.Metadata.Revision, ContentHash: saved.Receipt.Metadata.ContentHash, ETag: saved.Receipt.Metadata.ETag, Locale: saved.Receipt.Metadata.Locale}
	}
	return s.store.AppendGenerationAdoption(ctx, c.Actor.Scope, receipt)
}
