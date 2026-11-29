package facade

import (
	"context"
	"encoding/json"
	"time"

	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

func (s *PlayerMediaExecutionService) Voices(ctx context.Context, sub identity.Subject, q PlayerMediaSelector) ([]domain.PlayerMediaVoiceOption, error) {
	if e := s.ready(); e != nil {
		return nil, e
	}
	scope, e := s.config.Source.Locate(ctx, sub, q.SourceRunID)
	if e != nil {
		return nil, e
	}
	var out []domain.PlayerMediaVoiceOption
	_, e = s.transaction(ctx, s.config.AdmissionUnitOfWork, scope, func(tx context.Context) error {
		if _, e := s.actor(tx, sub); e != nil {
			return e
		}
		if _, e := s.config.Source.Current(tx, scope, q); e != nil {
			return e
		}
		out, e = s.config.Store.ListVoices(tx, scope, q.SpeakerCharacterID)
		return e
	})
	return out, e
}
func (s *PlayerMediaExecutionService) ReviewVoice(ctx context.Context, sub identity.Subject, q domain.PlayerMediaVoiceReview) error {
	if e := s.ready(); e != nil {
		return e
	}
	b := mustPolicyJSON(q)
	if s.config.Validator.Validate("#/$defs/PlayerMediaVoiceReviewRequestV1", b) != nil {
		return ErrPlayerMediaInvalid
	}
	scope := Scope{TenantID: sub.TenantID, PrincipalID: sub.PrincipalID, Region: sub.Region}
	_, e := s.transaction(ctx, s.config.AdmissionUnitOfWork, scope, func(tx context.Context) error {
		if _, e := s.config.Identity.AuthorizedUntilInTransaction(tx, sub, "OPERATOR", s.config.Now().UTC()); e != nil {
			return e
		}
		return s.config.Store.RegisterVoice(tx, domain.PlayerMediaVoiceReviewer{Scope: scope, SessionEpoch: sub.SessionEpoch, AuthorizationVersion: sub.AuthorizationVersion, ExpiresAt: sub.ExpiresAt}, q)
	})
	return e
}

type PlayerMediaAssetView struct {
	Sidecar   PlayerMediaSidecar
	ExpiresAt time.Time
}

func (s *PlayerMediaExecutionService) InspectRunOriginal(ctx context.Context, sub identity.Subject, run string, q PlayerMediaOriginalQuery) (PlayerMediaOriginal, error) {
	if e := s.ready(); e != nil {
		return PlayerMediaOriginal{}, e
	}
	scope, e := s.config.Source.Locate(ctx, sub, run)
	if e != nil {
		return PlayerMediaOriginal{}, e
	}
	return s.Inspect(ctx, sub, scope, q)
}
func (s *PlayerMediaExecutionService) InspectSource(ctx context.Context, sub identity.Subject, q PlayerMediaSelector) (PlayerMediaOriginal, error) {
	if e := s.ready(); e != nil {
		return PlayerMediaOriginal{}, e
	}
	scope, e := s.config.Source.Locate(ctx, sub, q.SourceRunID)
	if e != nil {
		return PlayerMediaOriginal{}, e
	}
	var out PlayerMediaOriginal
	_, e = s.transaction(ctx, s.config.AdmissionUnitOfWork, scope, func(tx context.Context) error {
		if _, e := s.actor(tx, sub); e != nil {
			return e
		}
		out, e = s.config.Store.InspectSourceOriginal(tx, scope, q)
		if e != nil {
			return e
		}
		if out.Sidecar != nil {
			if _, e = s.config.Source.Current(tx, scope, out.Sidecar.Source); e != nil {
				out.Sidecar = nil
			} else if _, e = s.config.Store.ReadVoice(tx, scope, out.Sidecar.VoiceGrantID, out.Sidecar.Source.SpeakerCharacterID); e != nil {
				out.Sidecar = nil
			}
		}
		return nil
	})
	return out, e
}
func (s *PlayerMediaExecutionService) SidecarForAsset(ctx context.Context, sub identity.Subject, run, plan, assetID string, version uint64) (PlayerMediaAssetView, error) {
	var out PlayerMediaAssetView
	if e := s.ready(); e != nil {
		return out, e
	}
	scope, e := s.config.Source.Locate(ctx, sub, run)
	if e != nil {
		return out, e
	}
	_, e = s.transaction(ctx, s.config.AdmissionUnitOfWork, scope, func(tx context.Context) error {
		until, e := s.actor(tx, sub)
		if e != nil {
			return e
		}
		sidecar, e := s.config.Store.ReadSidecarAsset(tx, scope, run, plan, assetID, version)
		if e != nil {
			return e
		}
		source, e := s.config.Source.Current(tx, scope, sidecar.Source)
		if e != nil || source.TextHash != sidecar.TextHash {
			return ErrPlayerMediaUnavailable
		}
		voice, e := s.config.Store.ReadVoice(tx, scope, sidecar.VoiceGrantID, sidecar.Source.SpeakerCharacterID)
		if e != nil {
			return e
		}
		var ref struct {
			SourceManifest json.RawMessage `json:"sourceManifest"`
		}
		if json.Unmarshal(sidecar.Asset, &ref) != nil || jsonHash(ref.SourceManifest) != jsonHash(source.SourceManifest) {
			return ErrPlayerMediaConflict
		}
		out = PlayerMediaAssetView{Sidecar: sidecar, ExpiresAt: mediaLeaseLimit(s.config.Now(), until, source.ValidUntil, voice.ValidUntil)}
		return nil
	})
	return out, e
}

// Metadata-only discovery is scoped to the actual registered service. Each
// returned task re-enters its real owner/World UOW and independent writer proof.
func (s *PlayerMediaExecutionService) RunPending(ctx context.Context, namespace Scope, limit uint32) error {
	if e := s.ready(); e != nil {
		return e
	}
	if e := s.processBuiltinVoiceErasures(ctx, namespace, limit); e != nil {
		return e
	}
	if e := s.processStageErasures(ctx, namespace, limit); e != nil {
		return e
	}
	var claims []domain.PlayerMediaClaim
	k, e := s.config.WorkerUnitOfWork.Within(ctx, namespace, func(tx context.Context) error { var e error; claims, e = s.config.Store.Discover(tx, limit); return e })
	if e != nil {
		return e
	}
	if k != Committed {
		return ErrPlayerMediaUnknown
	}
	for _, claim := range claims {
		claim.ClaimID, e = newPublicID("claim")
		if e != nil {
			return e
		}
		_, _ = s.Execute(ctx, claim)
		if e = ctx.Err(); e != nil {
			return e
		}
	}
	return nil
}
