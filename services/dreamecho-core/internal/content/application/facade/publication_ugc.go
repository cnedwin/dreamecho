package facade

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
)

type PublicationUGCTarget = domain.PublicationUGCTarget
type PublicationUGCBinding = domain.PublicationUGCBinding
type PublicationUGCValidation = domain.PublicationUGCValidation
type PublicationUGCActor = domain.PublicationUGCActor
type PublicationUGCCommand = domain.PublicationUGCCommand
type PublicationUGCOriginalQuery = domain.PublicationUGCOriginalQuery
type PreparedPublicationUGC = domain.PreparedPublicationUGC
type SubmitPublicationUGCReviewRequest = domain.SubmitPublicationUGCReviewRequest
type ReviewPublicationUGCRequest = domain.ReviewPublicationUGCRequest
type PublishPublicationUGCRequest = domain.PublishPublicationUGCRequest
type WithdrawPublicationUGCRequest = domain.WithdrawPublicationUGCRequest

var ErrPublicationUGCBlocked = domain.ErrPublicationUGCBlocked
var ErrPublicationUGCConsentRequired = domain.ErrPublicationUGCConsentRequired
var ErrPublicationUGCForbidden = domain.ErrPublicationUGCForbidden
var ErrPublicationUGCUnavailable = domain.ErrPublicationUGCUnavailable
var DecodePublicationUGC = domain.DecodePublicationUGC

func (s *PublicationUGCService) Fingerprint(kind, target string, raw []byte) (string, error) {
	if s == nil || s.hasher == nil {
		return "", ErrPublicationUGCUnavailable
	}
	return domain.PublicationUGCFingerprint(kind, target, raw, s.hasher)
}

type PublicationUGCService struct {
	store      ports.PublicationUGCStore
	drafts     *Service
	characters *CharacterService
	compiler   ports.PlaytestProjectionCompiler
	hasher     ports.PublicationUGCHasher
}

func NewPublicationUGCService(st ports.PublicationUGCStore, drafts *Service, characters *CharacterService, compiler ports.PlaytestProjectionCompiler, hasher ports.PublicationUGCHasher) *PublicationUGCService {
	return &PublicationUGCService{st, drafts, characters, compiler, hasher}
}

func (s *PublicationUGCService) Prepare(ctx context.Context, scope Scope, target PublicationUGCTarget) (PreparedPublicationUGC, error) {
	if s == nil || s.store == nil || s.drafts == nil || s.characters == nil || s.compiler == nil || s.hasher == nil || scope.Validate() != nil || target.Validate() != nil {
		return PreparedPublicationUGC{}, ErrInvalid
	}
	var raw, preview []byte
	loc := "und"
	if target.Kind == "world" {
		head, e := s.drafts.GetHead(ctx, scope, target.TargetID)
		if e != nil {
			return PreparedPublicationUGC{}, e
		}
		m := head.Metadata
		if m.Revision != target.Revision || m.ContentHash != target.ContentHash || m.ETag != target.ETag {
			return PreparedPublicationUGC{}, ErrETagConflict
		}
		if head.Snapshot.Availability != "available" {
			return PreparedPublicationUGC{}, ErrSuppressed
		}
		raw = head.Snapshot.DefinitionJSON
		loc = m.Locale
		p, e := s.compiler.CompilePrivatePlaytest(raw)
		if e != nil {
			return PreparedPublicationUGC{}, e
		}
		preview, e = json.Marshal(map[string]any{"kind": "world", "projection": json.RawMessage(p.JSON)})
		if e != nil {
			return PreparedPublicationUGC{}, e
		}
	} else {
		head, e := s.characters.GetHead(ctx, scope, target.TargetID)
		if e != nil {
			return PreparedPublicationUGC{}, e
		}
		m := head.Metadata
		if m.Revision != target.Revision || m.ContentHash != target.ContentHash || m.ETag != target.ETag {
			return PreparedPublicationUGC{}, ErrETagConflict
		}
		if m.Status != "active" || head.Snapshot.Availability != "available" {
			return PreparedPublicationUGC{}, ErrSuppressed
		}
		raw = head.Snapshot.DefinitionJSON
		var v struct {
			DisplayName       string   `json:"displayName"`
			PublicDescription string   `json:"publicDescription"`
			Tags              []string `json:"tags"`
		}
		if json.Unmarshal(raw, &v) != nil || v.DisplayName == "" || v.PublicDescription == "" {
			return PreparedPublicationUGC{}, ErrInvalid
		}
		if v.Tags == nil {
			v.Tags = []string{}
		}
		preview, e = json.Marshal(map[string]any{"kind": "character", "displayName": v.DisplayName, "publicDescription": v.PublicDescription, "tags": v.Tags})
		if e != nil {
			return PreparedPublicationUGC{}, e
		}
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return PreparedPublicationUGC{}, ErrInvalid
	}
	source := fields["sourceManifest"]
	if len(source) == 0 {
		source = []byte(`{"sources":[]}`)
	}
	assets := fields["assetManifest"]
	if len(assets) == 0 {
		assets = []byte(`{"assets":[]}`)
	}
	sh, e := s.hasher.CanonicalHash(source)
	if e != nil {
		return PreparedPublicationUGC{}, e
	}
	ah, e := s.hasher.CanonicalHash(assets)
	if e != nil {
		return PreparedPublicationUGC{}, e
	}
	ph, e := s.hasher.CanonicalHash(preview)
	if e != nil {
		return PreparedPublicationUGC{}, e
	}
	dep, e := s.store.PublicationUGCDependencyHash(ctx, scope, target)
	if e != nil {
		return PreparedPublicationUGC{}, e
	}
	policy, e := s.store.ReadPublicationUGCPolicy(ctx, scope)
	if e != nil {
		return PreparedPublicationUGC{}, e
	}
	b := domain.PublicationUGCBinding{Target: target, Locale: loc, SourceManifestHash: sh, AssetManifestHash: ah, DependencyHash: dep, ProjectionHash: ph, ReaderVersion: domain.PublicationUGCReaderVersion, ReaderHash: domain.PublicationUGCInstalledReaderHash(s.hasher), RouteHash: domain.PublicationUGCInstalledRouteHash(s.hasher), PolicyHash: policy.PolicyHash}
	b.BindingHash, e = b.Hash(s.hasher)
	if e != nil || b.Validate(s.hasher) != nil {
		return PreparedPublicationUGC{}, ErrInvalid
	}
	return PreparedPublicationUGC{Binding: b, DefinitionJSON: append([]byte(nil), raw...), PreviewJSON: preview, Policy: policy}, nil
}
func (s *PublicationUGCService) Readiness(ctx context.Context, scope Scope, target PublicationUGCTarget) (map[string]any, error) {
	p, e := s.Prepare(ctx, scope, target)
	if e != nil {
		return nil, e
	}
	v, e := s.store.ReadPublicationUGCValidation(ctx, scope, p.Binding)
	if e != nil {
		return nil, e
	}
	blockers := []string{}
	configured := p.Policy.Enabled && p.Policy.ValidUntil.After(time.Now()) && p.Policy.ReaderHash == p.Binding.ReaderHash && p.Policy.RouteHash == p.Binding.RouteHash
	if !configured {
		blockers = append(blockers, "policy_not_configured")
	}
	switch v.Status {
	case "NOT_RUN":
		blockers = append(blockers, "validation_not_run")
	case "FAIL":
		blockers = append(blockers, "validation_failed")
	case "EXPIRED":
		blockers = append(blockers, "validation_expired")
	}
	return map[string]any{"schemaVersion": "1", "binding": p.Binding, "validation": v, "canSubmit": configured, "blockers": blockers, "publicationUse": "catalog_preview_only", "grantsWorldEntry": false}, nil
}
func (s *PublicationUGCService) Write(ctx context.Context, scope Scope, c PublicationUGCCommand) (json.RawMessage, error) {
	if s == nil || s.store == nil || scope.Validate() != nil || !domain.TypedID(c.OperationID, "operation") || !domain.ValidKey(c.IdempotencyKey) || !domain.ValidHash(c.RequestFingerprint) {
		return nil, ErrInvalid
	}
	q := domain.PublicationUGCOriginalQuery{OperationType: c.OperationType, TargetID: c.TargetID, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint}
	if q.Validate() != nil {
		return nil, ErrInvalid
	}
	// Bodyless original lookup precedes every fresh-target/source/policy check.
	original, e := s.store.ReadPublicationUGCOriginal(ctx, scope, q)
	if e == nil {
		return original, nil
	}
	if !errors.Is(e, ErrNotFound) {
		return nil, e
	}
	var prepared *domain.PreparedPublicationUGC
	if c.OperationType == "publication_ugc.submit" {
		var request domain.SubmitPublicationUGCReviewRequest
		if domain.DecodePublicationUGC(c.RequestJSON, &request) != nil {
			return nil, ErrInvalid
		}
		p, e := s.Prepare(ctx, scope, request.Target)
		if e != nil {
			return nil, e
		}
		if p.Binding.BindingHash != request.ExpectedBindingHash {
			return nil, ErrETagConflict
		}
		if !p.Policy.Enabled || !p.Policy.ValidUntil.After(time.Now()) {
			return nil, ErrPublicationUGCUnavailable
		}
		prepared = &p
	}
	return s.store.WritePublicationUGC(ctx, scope, c, prepared)
}
func (s *PublicationUGCService) Original(ctx context.Context, scope Scope, q PublicationUGCOriginalQuery) (json.RawMessage, error) {
	if s == nil || s.store == nil || q.Validate() != nil {
		return nil, ErrInvalid
	}
	return s.store.ReadPublicationUGCOriginal(ctx, scope, q)
}
func (s *PublicationUGCService) Submission(ctx context.Context, scope Scope, actor PublicationUGCActor, author, id string) (json.RawMessage, error) {
	if s == nil || s.store == nil || !domain.TypedID(author, "principal") || !domain.TypedID(id, "submission") {
		return nil, ErrInvalid
	}
	return s.store.ReadPublicationUGCSubmission(ctx, scope, actor, author, id)
}
func (s *PublicationUGCService) Read(ctx context.Context, scope Scope, actor PublicationUGCActor, author, id, h string) (json.RawMessage, error) {
	if s == nil || s.store == nil || !domain.TypedID(author, "principal") || !domain.TypedID(id, "publication") || !domain.ValidHash(h) {
		return nil, ErrInvalid
	}
	return s.store.ReadPublicationUGC(ctx, scope, actor, author, id, h)
}
