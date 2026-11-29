package facade

import (
	"context"
	"crypto/rand"
	"dreamecho.local/core/internal/asset/application/codec"
	"encoding/base32"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
	identity "dreamecho.local/core/internal/identity/application/facade"
)

type ProviderBuiltinVoiceSubmission = domain.ProviderBuiltinVoiceSubmission
type ProviderBuiltinVoiceReview = domain.ProviderBuiltinVoiceReview
type ProviderBuiltinVoiceLifecycle = domain.ProviderBuiltinVoiceLifecycle
type ProviderBuiltinVoiceCommand = domain.ProviderBuiltinVoiceCommand
type ProviderBuiltinVoiceCommandQuery = domain.ProviderBuiltinVoiceCommandQuery
type ProviderBuiltinVoiceOrigin = domain.ProviderBuiltinVoiceOrigin
type ProviderBuiltinVoiceSubmissionSummary = domain.ProviderBuiltinVoiceSubmissionSummary
type ProviderBuiltinVoiceReviewRecord = domain.ProviderBuiltinVoiceReviewRecord
type ProviderBuiltinVoiceReviewBackend = domain.ProviderBuiltinVoiceReviewBackend
type ProviderBuiltinVoiceReviewer = domain.ProviderBuiltinVoiceReviewer
type ProviderBuiltinVoiceReviewerRegistration = domain.ProviderBuiltinVoiceReviewerRegistration
type ProviderBuiltinVoiceReviewerReceipt = domain.ProviderBuiltinVoiceReviewerReceipt
type ProviderBuiltinVoiceCue = domain.ProviderBuiltinVoiceCue
type ProviderBuiltinVoiceCueWitness = domain.ProviderBuiltinVoiceCueWitness
type ProviderBuiltinVoiceCatalogOption = domain.ProviderBuiltinVoiceCatalogOption
type ProviderBuiltinVoiceSelection = domain.ProviderBuiltinVoiceSelection
type ProviderBuiltinVoiceBinding = domain.ProviderBuiltinVoiceBinding
type ProviderBuiltinVoicePhysicalStatus = domain.ProviderBuiltinVoicePhysicalStatus

func (s *ProviderBuiltinVoiceService) PhysicalStatus(ctx context.Context, sub identity.Subject, role, owner, id string) (ProviderBuiltinVoicePhysicalStatus, error) {
	var out ProviderBuiltinVoicePhysicalStatus
	if (role != "AUTHOR" && role != "OPERATOR") || !domain.BuiltinVoiceID(owner, "principal") || !domain.BuiltinVoiceID(id, "voicesubmission") {
		return out, ErrInvalid
	}
	e := s.transaction(ctx, sub, role, scope(sub), func(tx context.Context, a domain.ProviderBuiltinVoiceActor) error {
		var e error
		out, e = s.config.Repository.BuiltinVoicePhysicalStatus(tx, a, owner, id)
		return e
	})
	return out, e
}

// Committed dialogue and current World permissions come from Core's existing
// source authority. The caller cannot supply its own witness/manifest/owner.
type ProviderBuiltinVoiceCueAuthority interface {
	LocateBuiltinVoiceCue(context.Context, identity.Subject, ProviderBuiltinVoiceCue) (Scope, error)
	CurrentBuiltinVoiceCue(context.Context, Scope, ProviderBuiltinVoiceCue) (ProviderBuiltinVoiceCueWitness, error)
}
type ProviderBuiltinVoiceConfig struct {
	Enabled    bool
	UnitOfWork ports.UnitOfWork
	Repository ports.ProviderBuiltinVoiceRepository
	Identity   *identity.Service
	Authority  func(context.Context, Scope) error
	Cues       ProviderBuiltinVoiceCueAuthority
	Validator  Validator
	Now        func() time.Time
}
type ProviderBuiltinVoiceService struct{ config ProviderBuiltinVoiceConfig }

func NewProviderBuiltinVoiceService(c ProviderBuiltinVoiceConfig) (*ProviderBuiltinVoiceService, error) {
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Enabled && (c.UnitOfWork == nil || c.Repository == nil || c.Identity == nil || c.Authority == nil || c.Validator == nil) {
		return nil, ErrUnavailable
	}
	return &ProviderBuiltinVoiceService{c}, nil
}
func (s *ProviderBuiltinVoiceService) check(name string, v any) error {
	if s == nil || !s.config.Enabled {
		return ErrUnavailable
	}
	b, e := json.Marshal(v)
	if e != nil || s.config.Validator.Validate("#/$defs/"+name, b) != nil {
		return ErrInvalid
	}
	return nil
}
func (s *ProviderBuiltinVoiceService) transaction(ctx context.Context, sub identity.Subject, role string, v Scope, fn func(context.Context, domain.ProviderBuiltinVoiceActor) error) error {
	if s == nil || !s.config.Enabled || v.TenantID != sub.TenantID || v.PrincipalID != sub.PrincipalID || v.Region != sub.Region {
		return ErrUnavailable
	}
	k, e := s.config.UnitOfWork.Within(ctx, v, func(tx context.Context) error {
		if e := s.config.Authority(tx, v); e != nil {
			return e
		}
		until, e := s.config.Identity.AuthorizedUntilInTransaction(tx, sub, role, s.config.Now().UTC())
		if e != nil {
			return e
		}
		a := domain.ProviderBuiltinVoiceActor{Scope: domain.Owner{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region}, Role: role, SessionEpoch: sub.SessionEpoch, AuthorizationVersion: sub.AuthorizationVersion, SubjectExpiresAt: earlier(until, sub.ExpiresAt)}
		if e = fn(tx, a); e != nil {
			return e
		}
		if _, e = s.config.Identity.AuthorizedUntilInTransaction(tx, sub, role, s.config.Now().UTC()); e != nil {
			return e
		}
		return s.config.Authority(tx, v)
	})
	if k == domain.Unknown {
		return errors.Join(ErrUnknown, e)
	}
	if e != nil {
		return e
	}
	if k != domain.Committed {
		return ErrUnavailable
	}
	return nil
}
func (s *ProviderBuiltinVoiceService) Submit(ctx context.Context, sub identity.Subject, q ProviderBuiltinVoiceSubmission) (ProviderBuiltinVoiceCommand, error) {
	var out ProviderBuiltinVoiceCommand
	if e := s.check("ProviderBuiltinVoiceSubmissionRequestV1", q); e != nil {
		return out, e
	}
	if domain.ValidateBuiltinVoiceSubmission(q, s.config.Now().UTC()) != nil || q.ReviewerPrincipalID == sub.PrincipalID {
		return out, ErrInvalid
	}
	fp, e := codec.BuiltinVoiceFingerprint("dreamecho.provider_builtin_voice.submit.v1", q)
	if e != nil {
		return out, e
	}
	e = s.transaction(ctx, sub, "AUTHOR", scope(sub), func(tx context.Context, a domain.ProviderBuiltinVoiceActor) error {
		var e error
		out, e = s.config.Repository.SubmitBuiltinVoice(tx, a, q, fp)
		return e
	})
	return out, e
}
func (s *ProviderBuiltinVoiceService) RegisterReviewer(ctx context.Context, sub identity.Subject, q ProviderBuiltinVoiceReviewerRegistration) (ProviderBuiltinVoiceReviewerReceipt, error) {
	var out ProviderBuiltinVoiceReviewerReceipt
	if e := s.check("ProviderBuiltinVoiceReviewerRegistrationRequestV1", q); e != nil {
		return out, e
	}
	if !domain.BuiltinVoiceID(q.CommandID, "operation") || len(strings.TrimSpace(q.Label)) < 1 || len(q.Label) > 80 || !q.ValidUntil.After(s.config.Now()) {
		return out, ErrInvalid
	}
	fp, e := codec.BuiltinVoiceFingerprint("dreamecho.provider_builtin_voice.reviewer.v1", q)
	if e != nil {
		return out, e
	}
	e = s.transaction(ctx, sub, "OPERATOR", scope(sub), func(tx context.Context, a domain.ProviderBuiltinVoiceActor) error {
		var e error
		out, e = s.config.Repository.RegisterBuiltinReviewer(tx, a, q, fp)
		return e
	})
	return out, e
}
func (s *ProviderBuiltinVoiceService) InspectReviewer(ctx context.Context, sub identity.Subject, q ProviderBuiltinVoiceCommandQuery) (ProviderBuiltinVoiceReviewerReceipt, error) {
	var out ProviderBuiltinVoiceReviewerReceipt
	if e := s.check("ProviderBuiltinVoiceOriginalRequestV1", q); e != nil {
		return out, e
	}
	e := s.transaction(ctx, sub, "OPERATOR", scope(sub), func(tx context.Context, a domain.ProviderBuiltinVoiceActor) error {
		var e error
		out, e = s.config.Repository.InspectBuiltinReviewer(tx, a, q)
		return e
	})
	return out, e
}
func (s *ProviderBuiltinVoiceService) Reviewers(ctx context.Context, sub identity.Subject) ([]ProviderBuiltinVoiceReviewer, error) {
	var out []ProviderBuiltinVoiceReviewer
	e := s.transaction(ctx, sub, "AUTHOR", scope(sub), func(tx context.Context, a domain.ProviderBuiltinVoiceActor) error {
		var e error
		out, e = s.config.Repository.ListBuiltinReviewers(tx, a)
		if e == nil && (out == nil || len(out) > 64) {
			return ErrUnavailable
		}
		return e
	})
	return out, e
}
func (s *ProviderBuiltinVoiceService) ListSubmissions(ctx context.Context, sub identity.Subject, reviewQueue bool) ([]ProviderBuiltinVoiceSubmissionSummary, error) {
	var out []ProviderBuiltinVoiceSubmissionSummary
	role := "AUTHOR"
	if reviewQueue {
		role = "OPERATOR"
	}
	e := s.transaction(ctx, sub, role, scope(sub), func(tx context.Context, a domain.ProviderBuiltinVoiceActor) error {
		var e error
		out, e = s.config.Repository.ListBuiltinSubmissions(tx, a, reviewQueue)
		if e == nil && (out == nil || len(out) > 64) {
			return ErrUnavailable
		}
		return e
	})
	return out, e
}
func (s *ProviderBuiltinVoiceService) ReadReview(ctx context.Context, sub identity.Subject, owner, id string) (ProviderBuiltinVoiceReviewRecord, error) {
	var out ProviderBuiltinVoiceReviewRecord
	if !domain.BuiltinVoiceID(owner, "principal") || !domain.BuiltinVoiceID(id, "voicesubmission") || owner == sub.PrincipalID {
		return out, ErrInvalid
	}
	e := s.transaction(ctx, sub, "OPERATOR", scope(sub), func(tx context.Context, a domain.ProviderBuiltinVoiceActor) error {
		var e error
		out, e = s.config.Repository.ReadBuiltinReview(tx, a, owner, id)
		if e != nil {
			return e
		}
		out.ExpiresAt = earlier(out.ExpiresAt, a.SubjectExpiresAt)
		if !s.config.Now().Before(out.ExpiresAt) || out.ExpiresAt.Sub(out.IssuedAt) > 15*time.Second {
			return ErrRevoked
		}
		return nil
	})
	return out, e
}
func (s *ProviderBuiltinVoiceService) Review(ctx context.Context, sub identity.Subject, q ProviderBuiltinVoiceReview) (ProviderBuiltinVoiceCommand, error) {
	var out ProviderBuiltinVoiceCommand
	if e := s.check("ProviderBuiltinVoiceReviewRequestV1", q); e != nil {
		return out, e
	}
	if q.LicenseOwnerPrincipalID == sub.PrincipalID || (q.Decision != "approve" && q.Decision != "reject") || !q.ValidUntil.After(s.config.Now()) || len(strings.TrimSpace(q.ReviewNote)) < 1 || len(q.ReviewNote) > 4096 || (q.Decision == "approve" && (!domain.BuiltinVoiceID(q.AuthorizationID, "executionauth") || q.AuthorizationRevision < 1 || q.AuthorizationRevision > 9007199254740991)) || (q.Decision == "reject" && (q.AuthorizationID != "" || q.AuthorizationRevision != 0)) {
		return out, ErrInvalid
	}
	fp, e := codec.BuiltinVoiceFingerprint("dreamecho.provider_builtin_voice.review.v1", q)
	if e != nil {
		return out, e
	}
	e = s.transaction(ctx, sub, "OPERATOR", scope(sub), func(tx context.Context, a domain.ProviderBuiltinVoiceActor) error {
		var e error
		out, e = s.config.Repository.ReviewBuiltinVoice(tx, a, q, fp)
		return e
	})
	return out, e
}
func (s *ProviderBuiltinVoiceService) ReviewBackends(ctx context.Context, sub identity.Subject) ([]ProviderBuiltinVoiceReviewBackend, error) {
	var out []ProviderBuiltinVoiceReviewBackend
	e := s.transaction(ctx, sub, "OPERATOR", scope(sub), func(tx context.Context, a domain.ProviderBuiltinVoiceActor) error {
		var e error
		out, e = s.config.Repository.ListBuiltinReviewBackends(tx, a)
		if e == nil && (out == nil || len(out) > 64) {
			return ErrUnavailable
		}
		return e
	})
	return out, e
}
func (s *ProviderBuiltinVoiceService) Change(ctx context.Context, sub identity.Subject, role string, q ProviderBuiltinVoiceLifecycle) (ProviderBuiltinVoiceCommand, error) {
	var out ProviderBuiltinVoiceCommand
	if e := s.check("ProviderBuiltinVoiceLifecycleRequestV1", q); e != nil {
		return out, e
	}
	if (role != "AUTHOR" && role != "OPERATOR") || (role == "AUTHOR" && q.LicenseOwnerPrincipalID != sub.PrincipalID) || (q.Action != "withdraw" && q.Action != "erase") {
		return out, ErrInvalid
	}
	fp, e := codec.BuiltinVoiceFingerprint("dreamecho.provider_builtin_voice.lifecycle.v1", q)
	if e != nil {
		return out, e
	}
	e = s.transaction(ctx, sub, role, scope(sub), func(tx context.Context, a domain.ProviderBuiltinVoiceActor) error {
		var e error
		out, e = s.config.Repository.ChangeBuiltinVoice(tx, a, q, fp)
		return e
	})
	return out, e
}
func (s *ProviderBuiltinVoiceService) Inspect(ctx context.Context, sub identity.Subject, role string, q ProviderBuiltinVoiceCommandQuery) (ProviderBuiltinVoiceCommand, error) {
	var out ProviderBuiltinVoiceCommand
	if e := s.check("ProviderBuiltinVoiceOriginalRequestV1", q); e != nil {
		return out, e
	}
	if role != "AUTHOR" && role != "OPERATOR" {
		return out, ErrInvalid
	}
	e := s.transaction(ctx, sub, role, scope(sub), func(tx context.Context, a domain.ProviderBuiltinVoiceActor) error {
		var e error
		out, e = s.config.Repository.InspectBuiltinVoiceCommand(tx, a, q)
		return e
	})
	return out, e
}
func (s *ProviderBuiltinVoiceService) playerScope(ctx context.Context, sub identity.Subject, q ProviderBuiltinVoiceCue) (Scope, error) {
	if s == nil || !s.config.Enabled || s.config.Cues == nil || !domain.ValidateBuiltinVoiceCue(q) {
		return Scope{}, ErrUnavailable
	}
	return s.config.Cues.LocateBuiltinVoiceCue(ctx, sub, q)
}
func (s *ProviderBuiltinVoiceService) Catalog(ctx context.Context, sub identity.Subject, q ProviderBuiltinVoiceCue) ([]ProviderBuiltinVoiceCatalogOption, error) {
	var out []ProviderBuiltinVoiceCatalogOption
	v, e := s.playerScope(ctx, sub, q)
	if e != nil {
		return nil, e
	}
	e = s.transaction(ctx, sub, "PLAYER", v, func(tx context.Context, a domain.ProviderBuiltinVoiceActor) error {
		w, e := s.config.Cues.CurrentBuiltinVoiceCue(tx, v, q)
		if e != nil {
			return e
		}
		out, e = s.config.Repository.ListBuiltinCatalog(tx, a, w)
		if e != nil {
			return e
		}
		if out == nil || len(out) > 64 {
			return ErrUnavailable
		}
		_, e = s.config.Cues.CurrentBuiltinVoiceCue(tx, v, q)
		return e
	})
	return out, e
}
func builtinGrantID() (string, error) {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", e
	}
	return "de_voicegrant_" + base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(b[:]), nil
}
func (s *ProviderBuiltinVoiceService) Bind(ctx context.Context, sub identity.Subject, q ProviderBuiltinVoiceSelection) (ProviderBuiltinVoiceBinding, error) {
	var out ProviderBuiltinVoiceBinding
	if e := s.check("ProviderBuiltinVoiceSelectRequestV1", q); e != nil {
		return out, e
	}
	if e := domain.ValidateBuiltinVoiceSelection(q); e != nil {
		return out, e
	}
	fp, e := codec.BuiltinVoiceFingerprint("dreamecho.provider_builtin_voice.select.v1", q)
	if e != nil {
		return out, e
	}
	grant, e := builtinGrantID()
	if e != nil {
		return out, e
	}
	v, e := s.playerScope(ctx, sub, q.Source)
	if e != nil {
		return out, e
	}
	e = s.transaction(ctx, sub, "PLAYER", v, func(tx context.Context, a domain.ProviderBuiltinVoiceActor) error {
		old, e := s.config.Repository.InspectBuiltinBinding(tx, a, ProviderBuiltinVoiceCommandQuery{SchemaVersion: "1", CommandID: q.CommandID, RequestFingerprint: fp})
		if e == nil {
			out = old
			return nil
		}
		if !errors.Is(e, ErrUnavailable) {
			return e
		}
		w, e := s.config.Cues.CurrentBuiltinVoiceCue(tx, v, q.Source)
		if e != nil {
			return e
		}
		out, e = s.config.Repository.BindBuiltinVoice(tx, a, w, q, fp, grant)
		if e != nil {
			return e
		}
		_, e = s.config.Cues.CurrentBuiltinVoiceCue(tx, v, q.Source)
		return e
	})
	return out, e
}
func (s *ProviderBuiltinVoiceService) InspectBinding(ctx context.Context, sub identity.Subject, q ProviderBuiltinVoiceCommandQuery) (ProviderBuiltinVoiceBinding, error) {
	var out ProviderBuiltinVoiceBinding
	if e := s.check("ProviderBuiltinVoiceOriginalRequestV1", q); e != nil {
		return out, e
	}
	e := s.transaction(ctx, sub, "PLAYER", scope(sub), func(tx context.Context, a domain.ProviderBuiltinVoiceActor) error {
		var e error
		out, e = s.config.Repository.InspectBuiltinBinding(tx, a, q)
		return e
	})
	return out, e
}
