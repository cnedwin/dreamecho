package facade

import (
	"context"
	asset "dreamecho.local/core/internal/asset/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
	"regexp"
	"time"
)

// Adoption attaches a governed result to one exact current saved creator slot.
// Its separate binding revision is a CAS; it never rewrites unrelated editor
// fields or adds a cycle to the immutable predecessor's SourceDAG.
func (s *ImageVideoExecutionService) AdoptProduced(ctx context.Context, sub identity.Subject, q domain.ImageVideoAdoptionRequest, key string) (domain.ImageVideoAdoptionReceipt, error) {
	var out domain.ImageVideoAdoptionReceipt
	if e := s.ready(); e != nil {
		return out, e
	}
	if q.SchemaVersion != "2" || !domain.ValidPerformancePolicyID(q.OperationID, "perfop") || !domain.ValidPerformancePolicyID(q.Asset.AssetID, "asset") || q.Asset.Kind != "generated_visual" || q.ExpectedBindingVersion >= 9007199254740991 || !regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`).MatchString(key) {
		return out, domain.ErrImageVideoInvalid
	}
	fp, e := imageVideoObjectHash(map[string]any{"kind": "dreamecho.visual.adopt.v2", "request": q})
	if e != nil {
		return out, e
	}
	binding, e := newPublicID("assetbinding")
	if e != nil {
		return out, e
	}
	_, e = s.transaction(ctx, s.config.AdmissionUnitOfWork, ownerScope(sub), func(tx context.Context) error {
		if _, e := s.config.Identity.AuthorizedUntilInTransaction(tx, sub, "AUTHOR", s.config.Now()); e != nil {
			return e
		}
		original, e := s.config.Store.InspectAdoption(tx, ownerScope(sub), domain.ImageVideoOriginalQuery{SchemaVersion: "2", IdempotencyKey: key, RequestFingerprint: fp})
		if e != nil {
			return e
		}
		if original.Kind == "located" && original.Receipt != nil {
			out = *original.Receipt
			return nil
		}
		t, a, e := s.config.Store.ReadProducedAsset(tx, ownerScope(sub), q.Asset.AssetID)
		if e != nil {
			return e
		}
		if t.Plan.RequiredRole != "AUTHOR" || t.Receipt.OperationID != q.OperationID || a.Reference != q.Asset {
			return domain.ErrImageVideoConflict
		}
		var creator ImageVideoCreatorSelector
		var target asset.AuthoringTarget
		if json.Unmarshal(t.Source.Selector.Creator, &creator) != nil || json.Unmarshal(q.Target, &target) != nil || !jsonEqual(mustPolicyJSON(creator.Target), q.Target) || creator.Slot != q.Slot || s.config.Source.CreatorTargets == nil {
			return domain.ErrImageVideoConflict
		}
		if e = s.config.Source.CreatorTargets(tx, sub, target); e != nil {
			return e
		}
		actor := content.GenerationSourceActor{Scope: content.Scope{TenantID: sub.TenantID, PrincipalID: sub.PrincipalID, Region: sub.Region}, Purpose: "author_result_read", SessionEpoch: sub.SessionEpoch, AuthorizationVersion: sub.AuthorizationVersion, SubjectExpiresAt: sub.ExpiresAt.UTC().Format(time.RFC3339Nano)}
		if _, e = s.config.Source.Sources.LockGovernance(tx, actor, content.GenerationWriteLock); e != nil {
			return e
		}
		var ref content.GenerationSourceReference
		if json.Unmarshal(a.ResultSourceJSON, &ref) != nil {
			return domain.ErrImageVideoConflict
		}
		record, e := s.config.Source.Sources.Read(tx, actor, ref)
		if e != nil {
			return e
		}
		if record.ResolvedState != content.GenerationAvailable || !jsonEqual(record.CanonicalBody, a.CanonicalPayloadJSON) {
			return domain.ErrImageVideoUnavailable
		}
		actorJSON := mustPolicyJSON(map[string]any{"purpose": "author_result_read", "sessionEpoch": sub.SessionEpoch, "authorizationVersion": sub.AuthorizationVersion, "subjectExpiresAt": sub.ExpiresAt.UTC().Format(time.RFC3339Nano), "worker": nil})
		out, e = s.config.Store.AdoptProduced(tx, ownerScope(sub), actorJSON, key, binding, q)
		if e != nil {
			return e
		}
		if out.RequestFingerprint != fp {
			return domain.ErrImageVideoConflict
		}
		return nil
	})
	if e != nil {
		return domain.ImageVideoAdoptionReceipt{}, e
	}
	return out, nil
}

func (s *ImageVideoExecutionService) InspectAdoption(ctx context.Context, sub identity.Subject, q domain.ImageVideoOriginalQuery) (domain.ImageVideoAdoptionOriginal, error) {
	var out domain.ImageVideoAdoptionOriginal
	if e := s.ready(); e != nil {
		return out, e
	}
	if q.SchemaVersion != "2" || !engineHash(q.RequestFingerprint) || !regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`).MatchString(q.IdempotencyKey) {
		return out, domain.ErrImageVideoInvalid
	}
	_, e := s.transaction(ctx, s.config.AdmissionUnitOfWork, ownerScope(sub), func(tx context.Context) error {
		if _, e := s.config.Identity.AuthorizedUntilInTransaction(tx, sub, "AUTHOR", s.config.Now()); e != nil {
			return e
		}
		var e error
		out, e = s.config.Store.InspectAdoption(tx, ownerScope(sub), q)
		return e
	})
	return out, e
}
func (s *ImageVideoExecutionService) ReadAdoptionHead(ctx context.Context, sub identity.Subject, q domain.ImageVideoAdoptionHeadQuery) (domain.ImageVideoAdoptionHead, error) {
	var out domain.ImageVideoAdoptionHead
	if e := s.ready(); e != nil {
		return out, e
	}
	var target asset.AuthoringTarget
	if q.SchemaVersion != "2" || json.Unmarshal(q.Target, &target) != nil || (q.Slot != "portrait" && q.Slot != "background" && q.Slot != "motion") || s.config.Source.CreatorTargets == nil {
		return out, domain.ErrImageVideoInvalid
	}
	_, e := s.transaction(ctx, s.config.AdmissionUnitOfWork, ownerScope(sub), func(tx context.Context) error {
		if _, e := s.config.Identity.AuthorizedUntilInTransaction(tx, sub, "AUTHOR", s.config.Now()); e != nil {
			return e
		}
		if e := s.config.Source.CreatorTargets(tx, sub, target); e != nil {
			return e
		}
		var e error
		out, e = s.config.Store.ReadAdoptionHead(tx, ownerScope(sub), q)
		return e
	})
	return out, e
}
