package facade

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	memory "dreamecho.local/core/internal/memory/application/facade"
)

func preferenceStateProblem(reason string) error {
	return DetailedPublicFailure{PublicFailure: PublicFailure{503, "DREAMECHO_PROFILE_STATE_UNAVAILABLE", false}, Details: map[string]any{"reason": reason}}
}
func preferencePublicError(err error) error {
	var detailed DetailedPublicFailure
	if errors.As(err, &detailed) {
		return detailed
	}
	var counter memory.PreferenceCounterError
	if errors.As(err, &counter) {
		return DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_PROFILE_COUNTER_EXHAUSTED", false}, Details: map[string]any{"reason": "counter_exhausted", "counter": counter.Counter, "maximum": uint64(9007199254740991)}}
	}
	switch {
	case errors.Is(err, memory.ErrPreferenceFactNotActive):
		return DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_PROFILE_FACT_NOT_ACTIVE", false}, Details: map[string]any{"reason": "fact_not_active"}}
	case errors.Is(err, memory.ErrPreferenceUnmigrated):
		return preferenceStateProblem("unmigrated_account")
	case errors.Is(err, memory.ErrPreferenceNotReady):
		return preferenceStateProblem("governance_not_ready")
	case errors.Is(err, memory.ErrPreferenceRevisionConflict):
		return DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_PROFILE_REVISION_CONFLICT", false}, Details: map[string]any{"reason": "profile_revision_conflict"}}
	case errors.Is(err, memory.ErrConflict), errors.Is(err, memory.ErrPreferenceRegionMismatch):
		return PublicFailure{409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT", false}
	case errors.Is(err, memory.ErrInvalid):
		return PublicFailure{400, "DREAMECHO_REQUEST_INVALID", false}
	case errors.Is(err, memory.ErrNotFound):
		return PublicFailure{404, "DREAMECHO_RESOURCE_NOT_FOUND", false}
	default:
		return publicError(err)
	}
}
func preferenceAccount(r PublicRequest) memory.AccountScope {
	return memory.AccountScope{TenantID: r.Subject.TenantID, PrincipalID: r.Subject.PrincipalID, Region: r.Subject.Region}
}
func (p *PublicCore) preferencesReady() bool {
	return p != nil && p.config.Preferences != nil && p.config.Identity != nil && p.config.UnitOfWork != nil && p.config.Coordinator != nil && p.config.Coordinator.ready() && p.config.Validator != nil
}
func (p *PublicCore) preferenceAuthorize(ctx context.Context, r PublicRequest) error {
	return p.config.Identity.AuthorizeInTransaction(ctx, r.Subject, "PLAYER", time.Now())
}
func (p *PublicCore) preferenceAdmission(ctx context.Context, r PublicRequest) error {
	if err := p.preferenceAuthorize(ctx, r); err != nil {
		return err
	}
	return p.contentAuthority(ctx, r, false)
}
func preferenceTextHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "sha256:" + hex.EncodeToString(sum[:])
}
func preferenceReceiptJSON(receipt memory.PreferenceReceipt) map[string]any {
	return map[string]any{"operationId": receipt.OperationID, "operationType": receipt.OperationType, "targetId": receipt.TargetID, "idempotencyKey": receipt.IdempotencyKey, "requestFingerprint": receipt.RequestFingerprint, "previousProfileRevision": receipt.PreviousProfileRevision, "profileRevision": receipt.ProfileRevision, "factId": receipt.FactID, "sourceId": receipt.SourceID, "sourceRevision": receipt.SourceRevision, "supersededFactIds": append([]string{}, receipt.SupersededFactIDs...), "suppressionIds": append([]string{}, receipt.SuppressionIDs...), "createdAt": stamp(receipt.CreatedAt)}
}
func preferenceWatermark(value memory.Watermark) map[string]any {
	return map[string]any{"sourceSequence": value.SourceSequence, "profileRevision": value.ProfileRevision, "governanceRevision": value.GovernanceRevision, "cutoffAt": stamp(value.CutoffAt)}
}
func preferenceCurrentJSON(r PublicRequest, current memory.CurrentPreference) (map[string]any, error) {
	if current.Watermark.CutoffAt.IsZero() || current.ProfileRevision != current.Watermark.ProfileRevision || current.GovernanceRevision != current.Watermark.GovernanceRevision {
		return nil, memory.ErrPreferenceNotReady
	}
	views := []any{}
	if current.Availability == "available" {
		if current.Fact == nil || current.Fact.RecordedAt.IsZero() || preferenceTextHash(current.Fact.Text) != current.Fact.Source.ContentHash {
			return nil, memory.ErrPreferenceNotReady
		}
		fact := current.Fact
		scope := map[string]any{"kind": "principal", "tenantId": r.Subject.TenantID, "principalId": r.Subject.PrincipalID, "purpose": "profile_personalization", "permissions": []string{"metadata.read", "private_body.read"}, "governanceRevision": current.GovernanceRevision}
		value := map[string]any{"factId": fact.FactID, "subjectKind": "real_user", "subjectId": r.Subject.PrincipalID, "scope": scope, "facet": "address", "value": map[string]any{"kind": "text", "text": fact.Text}, "evidenceStatus": "explicit", "sourceRefs": []memory.SourceRef{fact.Source}, "sourceRevision": fact.Source.SourceRevision, "validPeriod": map[string]any{"startsAt": stamp(fact.RecordedAt)}, "recordedAt": stamp(fact.RecordedAt), "purpose": "profile_personalization", "visibility": map[string]any{"kind": "principal_only", "tenantId": r.Subject.TenantID, "principalId": r.Subject.PrincipalID, "audienceRevision": current.ProfileRevision}, "supportingEvidence": []string{}, "counterEvidence": []string{}, "revision": fact.Revision, "deletionEpoch": current.GovernanceRevision.DeletionEpoch, "lifecycle": "active", "governanceRevision": current.GovernanceRevision}
		views = append(views, map[string]any{"kind": "user_preference", "profileId": current.ProfileID, "tenantId": r.Subject.TenantID, "principalId": r.Subject.PrincipalID, "profileRevision": current.ProfileRevision, "facts": []any{value}, "sourceManifest": current.SourceManifest, "watermark": preferenceWatermark(current.Watermark), "governanceRevision": current.GovernanceRevision})
	} else if current.Availability == "cleared" {
		if current.Fact != nil || current.ProfileRevision == 0 || current.ProfileID == "" || len(current.SourceManifest.Sources) != 0 {
			return nil, memory.ErrPreferenceNotReady
		}
		views = append(views, map[string]any{"kind": "user_preference", "profileId": current.ProfileID, "tenantId": r.Subject.TenantID, "principalId": r.Subject.PrincipalID, "profileRevision": current.ProfileRevision, "facts": []any{}, "sourceManifest": current.SourceManifest, "watermark": preferenceWatermark(current.Watermark), "governanceRevision": current.GovernanceRevision})
	} else if current.Availability != "not_initialized" {
		return nil, memory.ErrPreferenceNotReady
	}
	return map[string]any{"availability": current.Availability, "views": views, "profileRevision": current.ProfileRevision, "watermark": preferenceWatermark(current.Watermark), "governanceRevision": current.GovernanceRevision}, nil
}
func (p *PublicCore) preferenceResponse(status int, ref string, value any) (PublicResponse, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return PublicResponse{}, unavailable()
	}
	raw, err = canonical(raw)
	if err != nil || len(raw) > 1048576 || p.config.Validator.Validate("#/$defs/"+ref, raw) != nil {
		return PublicResponse{}, unavailable()
	}
	return PublicResponse{Status: status, Body: raw, Headers: map[string]string{"Cache-Control": "no-store"}}, nil
}
func (p *PublicCore) preferenceRead(ctx context.Context, r PublicRequest, project func(context.Context) (PublicResponse, error)) (PublicResponse, error) {
	if !p.preferencesReady() {
		return PublicResponse{}, unavailable()
	}
	var response PublicResponse
	knowledge, err := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if err := p.preferenceAuthorize(tx, r); err != nil {
			return err
		}
		if err := p.contentAuthority(tx, r, false); err != nil {
			return err
		}
		var err error
		response, err = project(tx)
		if err != nil {
			return err
		}
		return p.preferenceAdmission(tx, r)
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if err != nil {
		return PublicResponse{}, preferencePublicError(err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
func (p *PublicCore) getCurrentProfiles(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	return p.preferenceRead(ctx, r, func(tx context.Context) (PublicResponse, error) {
		if view := r.Parameters["view"]; view != "" && view != "user_preference" {
			return PublicResponse{}, preferenceStateProblem("unsupported_view_or_scope")
		}
		for _, parameter := range []string{"instanceId", "branchId", "observerCharacterId"} {
			if _, supplied := r.Parameters[parameter]; supplied {
				return PublicResponse{}, preferenceStateProblem("unsupported_view_or_scope")
			}
		}
		current, err := p.config.Preferences.CurrentPreference(tx, preferenceAccount(r))
		if errors.Is(err, memory.ErrPreferenceRegionMismatch) {
			return PublicResponse{}, preferenceStateProblem("unsupported_view_or_scope")
		}
		if err != nil {
			return PublicResponse{}, err
		}
		value, err := preferenceCurrentJSON(r, current)
		if err != nil {
			return PublicResponse{}, err
		}
		return p.preferenceResponse(200, "CurrentProfiles", value)
	})
}
func (p *PublicCore) readExplicitPreferenceCommand(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.preferencesReady() {
		return PublicResponse{}, unavailable()
	}
	raw, err := canonical(r.Body)
	if err != nil || p.config.Validator.Validate("#/$defs/ExplicitPreferenceCommandReadQuery", raw) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var query struct{ OperationType, IdempotencyKey, RequestFingerprint string }
	if json.Unmarshal(raw, &query) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	return p.preferenceRead(ctx, r, func(tx context.Context) (PublicResponse, error) {
		if query.OperationType == memory.PreferenceForgetOperation {
			original, err := p.config.Preferences.InspectPreferenceForget(tx, preferenceAccount(r), query.IdempotencyKey, query.RequestFingerprint)
			if errors.Is(err, memory.ErrNotFound) || errors.Is(err, memory.ErrPreferenceRegionMismatch) {
				return p.preferenceResponse(200, "ExplicitPreferenceCommandReadResult", map[string]any{"kind": "not_located", "resultIsNoncommitProof": false})
			}
			if err != nil {
				return PublicResponse{}, err
			}
			return p.preferenceResponse(200, "ExplicitPreferenceCommandReadResult", map[string]any{"kind": "located", "receipt": preferenceForgetReceiptJSON(original.Receipt)})
		}
		original, err := p.config.Preferences.InspectPreference(tx, preferenceAccount(r), query.OperationType, query.IdempotencyKey, query.RequestFingerprint)
		if errors.Is(err, memory.ErrNotFound) || errors.Is(err, memory.ErrPreferenceRegionMismatch) {
			return p.preferenceResponse(200, "ExplicitPreferenceCommandReadResult", map[string]any{"kind": "not_located", "resultIsNoncommitProof": false})
		}
		if err != nil {
			return PublicResponse{}, err
		}
		return p.preferenceResponse(200, "ExplicitPreferenceCommandReadResult", map[string]any{"kind": "located", "receipt": preferenceReceiptJSON(original.Receipt)})
	})
}
func (p *PublicCore) readExplicitPreferenceSource(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.preferencesReady() {
		return PublicResponse{}, unavailable()
	}
	raw, err := canonical(r.Body)
	if err != nil || p.config.Validator.Validate("#/$defs/ExplicitPreferenceSourceReadQuery", raw) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var query memory.PreferenceSourceQuery
	if json.Unmarshal(raw, &query) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	return p.preferenceRead(ctx, r, func(tx context.Context) (PublicResponse, error) {
		result, err := p.config.Preferences.ReadPreferenceSource(tx, preferenceAccount(r), query)
		if errors.Is(err, memory.ErrPreferenceRegionMismatch) || errors.Is(err, memory.ErrNotFound) {
			result = memory.PreferenceSourceResult{Availability: "unavailable", FactID: query.FactID, SourceID: query.Source.SourceID}
			err = nil
		}
		if err != nil {
			return PublicResponse{}, err
		}
		if result.Availability == "unavailable" {
			return p.preferenceResponse(200, "ExplicitPreferenceSourceReadResult", map[string]any{"kind": "unavailable", "reason": "not_available", "factId": query.FactID, "sourceId": query.Source.SourceID})
		}
		if result.Availability != "available" || result.FactID != query.FactID || result.Source != query.Source || result.RecordedAt.IsZero() || preferenceTextHash(result.Text) != result.Source.ContentHash {
			return PublicResponse{}, memory.ErrPreferenceNotReady
		}
		return p.preferenceResponse(200, "ExplicitPreferenceSourceReadResult", map[string]any{"kind": "available", "factId": result.FactID, "source": result.Source, "sourceKind": "explicit_setting", "recordedAt": stamp(result.RecordedAt), "facet": "address", "value": map[string]any{"kind": "text", "text": result.Text}})
	})
}
func (p *PublicCore) writeExplicitPreference(ctx context.Context, r PublicRequest, correction bool) (PublicResponse, error) {
	if !p.preferencesReady() {
		return PublicResponse{}, unavailable()
	}
	operation, status, ref := "profile.preference.set", 201, "ExplicitPreferenceSettingReceipt"
	var decoded memory.DecodedAddressPreference
	var err error
	if correction {
		operation, status, ref = "profile.correct", 201, "ProfileCorrectionReceipt"
		decoded, err = p.config.Preferences.DecodeCorrection(r.Body)
	} else {
		decoded, err = p.config.Preferences.DecodeAddress(r.Body)
	}
	if err != nil {
		return PublicResponse{}, preferencePublicError(err)
	}
	if decoded.OperationType != operation {
		return PublicResponse{}, unavailable()
	}
	ids := map[string]string{}
	for _, kind := range []string{"operation", "profile", "fact", "source", "suppression"} {
		ids[kind], err = newPublicID(kind)
		if err != nil {
			return PublicResponse{}, unavailable()
		}
	}
	command := memory.AddressPreferenceCommand{OperationID: ids["operation"], ProfileID: ids["profile"], FactID: ids["fact"], SourceID: ids["source"], SuppressionID: ids["suppression"], IdempotencyKey: r.IdempotencyKey, RequestJSON: r.Body, SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion}
	var response PublicResponse
	knowledge, err := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if err := p.preferenceAuthorize(tx, r); err != nil {
			return err
		}
		if err := p.contentAuthority(tx, r, true); err != nil {
			return err
		}
		if err := p.config.Preferences.LockPreferenceKey(tx, preferenceAccount(r), operation, r.IdempotencyKey); err != nil {
			return err
		}
		if err := p.preferenceAdmission(tx, r); err != nil {
			return err
		}
		original, err := p.config.Preferences.InspectPreference(tx, preferenceAccount(r), operation, r.IdempotencyKey, decoded.RequestFingerprint)
		if errors.Is(err, memory.ErrNotFound) {
			if correction {
				original, err = p.config.Preferences.CorrectAddressPreference(tx, preferenceAccount(r), memory.CorrectAddressPreferenceCommand(command))
			} else {
				original, err = p.config.Preferences.SetAddressPreference(tx, preferenceAccount(r), command)
			}
		}
		if err != nil {
			return err
		}
		receipt := original.Receipt
		if receipt.OperationType != operation || receipt.TargetID != "current-user-preferences" || receipt.IdempotencyKey != r.IdempotencyKey || receipt.RequestFingerprint != decoded.RequestFingerprint || receipt.PreviousProfileRevision != decoded.ExpectedProfileRevision || receipt.PreviousProfileRevision >= 9007199254740991 || receipt.ProfileRevision != receipt.PreviousProfileRevision+1 || receipt.CreatedAt.IsZero() {
			return memory.ErrConflict
		}
		value := preferenceReceiptJSON(receipt)
		if _, err = p.preferenceResponse(200, "ExplicitPreferenceCommandReadResult", map[string]any{"kind": "located", "receipt": value}); err != nil {
			return err
		}
		if !original.Replayed {
			current, err := p.config.Preferences.CurrentPreference(tx, preferenceAccount(r))
			if err != nil {
				return err
			}
			body, err := preferenceCurrentJSON(r, current)
			if err != nil {
				return err
			}
			if _, err = p.preferenceResponse(200, "CurrentProfiles", body); err != nil {
				return err
			}
		}
		response, err = p.preferenceResponse(status, ref, value)
		if err != nil {
			return err
		}
		return p.preferenceAdmission(tx, r)
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if err != nil {
		return PublicResponse{}, preferencePublicError(err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
