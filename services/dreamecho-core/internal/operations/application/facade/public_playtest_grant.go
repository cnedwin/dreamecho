package facade

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
)

func privatePlaytestUnavailable() error {
	return DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_PRIVATE_PLAYTEST_UNAVAILABLE", false}, Details: map[string]any{"reason": "private_playtest_unavailable"}}
}
func privatePlaytestError(e error) error {
	var detailed DetailedPublicFailure
	if errors.As(e, &detailed) {
		return detailed
	}
	var budget content.PlaytestBudgetError
	var unsupported content.PlaytestUnsupportedError
	if errors.As(e, &unsupported) {
		allowed := map[string]bool{"scene_count": true, "actor_count": true, "media": true, "initial_knowledge": true, "gameplay": true, "fallback": true, "projection_size": true, "locale": true}
		if !allowed[unsupported.Violation] {
			return unavailable()
		}
		return playtestUnsupported(unsupported.Violation)
	}
	if errors.As(e, &budget) {
		limits := map[string]struct {
			name    string
			maximum uint64
		}{"content_ancestors": {"ancestors", 16}, "revision_grants": {"version_grants", 8}, "world_owner_hash_grants": {"ancestor_grants", 32}, "character_owner_hash_grants": {"ancestor_grants", 32}}
		limit, ok := limits[budget.Limit]
		if !ok || limit.maximum != budget.Max {
			return unavailable()
		}
		return DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_PRIVATE_PLAYTEST_LIMIT", false}, Details: map[string]any{"reason": "private_playtest_limit", "limit": limit.name, "maximum": limit.maximum}}
	}
	switch {
	case errors.Is(e, world.ErrPlaytestGrantConsumed):
		return DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_PRIVATE_PLAYTEST_GRANT_CONSUMED", false}, Details: map[string]any{"reason": "private_playtest_grant_consumed"}}
	case errors.Is(e, content.ErrPreconditionRequired):
		return PublicFailure{428, "DREAMECHO_OPERATION_PRECONDITION_REQUIRED", false}
	case errors.Is(e, content.ErrETagConflict):
		return DetailedPublicFailure{PublicFailure: PublicFailure{412, "DREAMECHO_PRIVATE_PLAYTEST_ETAG_CONFLICT", false}, Details: map[string]any{"reason": "private_playtest_etag_conflict"}}
	case errors.Is(e, content.ErrPlaytestUnavailable), errors.Is(e, content.ErrSuppressed), errors.Is(e, identity.ErrPlaytestUnavailable):
		return privatePlaytestUnavailable()
	case errors.Is(e, content.ErrConflict):
		return PublicFailure{409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT", false}
	case errors.Is(e, world.ErrConflict):
		return PublicFailure{409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT", false}
	case errors.Is(e, content.ErrNotFound):
		return PublicFailure{404, "DREAMECHO_RESOURCE_NOT_FOUND", false}
	case errors.Is(e, content.ErrInvalid):
		return publicError(ErrInvalid)
	default:
		return publicError(e)
	}
}
func privatePlaytestInactive(e error) bool {
	return errors.Is(e, content.ErrPlaytestUnavailable) || errors.Is(e, content.ErrSuppressed) || errors.Is(e, content.ErrNotFound) || errors.Is(e, identity.ErrPlaytestUnavailable) || errors.Is(e, identity.ErrUnauthorized)
}
func playtestTimestamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
func playtestVersion(v content.PlaytestVersionMetadata) map[string]any {
	return map[string]any{"worldVersionId": v.WorldVersionID, "contentRevision": revisionMetadata(v.ContentRevision), "compilerPolicy": v.CompilerPolicy, "projectionHash": v.ProjectionHash, "castHash": v.CastHash, "capabilityHash": v.CapabilityHash, "contentVersion": v.ContentVersion}
}
func playtestMetadata(m content.PlaytestGrantMetadata) map[string]any {
	l := m.Limits
	return map[string]any{"grantId": m.GrantID, "version": playtestVersion(m.Version), "viewerBindingHash": m.ViewerBindingHash, "createdAt": playtestTimestamp(m.CreatedAt), "expiresAt": playtestTimestamp(m.ExpiresAt), "limits": map[string]any{"grantDurationSeconds": l.GrantDurationSeconds, "maxWorldInstances": l.MaxWorldInstances, "maxRootBranches": l.MaxRootBranches, "maxAcceptedTurns": l.MaxAcceptedTurns, "maxProjectionBytes": l.MaxProjectionBytes, "maxActors": l.MaxActors, "maxScenes": l.MaxScenes}}
}
func playtestReceipt(r content.PlaytestGrantReceipt) map[string]any {
	v := map[string]any{"operationId": r.OperationID, "operationType": r.OperationType, "targetId": r.TargetID, "idempotencyKey": r.IdempotencyKey, "requestFingerprint": r.RequestFingerprint, "grant": playtestMetadata(r.Metadata), "grantRevision": r.GrantRevision, "etag": r.ETag, "createdAt": playtestTimestamp(r.CreatedAt)}
	if r.OperationType == content.PlaytestGrantRevoke {
		v["previousGrantRevision"] = 1
		v["ifMatch"] = r.IfMatch
	}
	return v
}
func (p *PublicCore) playtestReady() error {
	if p == nil || !p.config.PrivatePlaytestEnabled {
		return DetailedPublicFailure{PublicFailure: PublicFailure{503, "DREAMECHO_PRIVATE_PLAYTEST_DEVELOPMENT_ONLY", false}, Details: map[string]any{"reason": "private_playtest_development_only"}}
	}
	if !p.contentReady() {
		return unavailable()
	}
	if p.config.EntryGate == nil || p.config.Coordinator.config.EntryGate != p.config.EntryGate || p.config.EntryGate.identity != p.config.Identity || p.config.EntryGate.content != p.config.Content || p.config.EntryGate.world != p.config.World {
		return unavailable()
	}
	return nil
}
func (p *PublicCore) playtestResponse(status int, ref string, value any) (PublicResponse, error) {
	raw, e := json.Marshal(value)
	if e != nil {
		return PublicResponse{}, unavailable()
	}
	raw, e = canonical(raw)
	if e != nil || len(raw) > 1048576 || p.config.Validator.Validate("#/$defs/"+ref, raw) != nil {
		return PublicResponse{}, unavailable()
	}
	return PublicResponse{Status: status, Body: raw}, nil
}
func privatePlaytestWriteUnknown(operation string) error {
	if operation == "" {
		return unavailable()
	}
	return DetailedPublicFailure{PublicFailure: PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}, Details: map[string]any{"operationId": operation, "recoveryAction": "inspect_original"}}
}

// Availability is a separate, current authorization decision. Failure to retain
// a grant never destroys the immutable metadata receipt of a past write.
func (p *PublicCore) playtestGrantAvailability(ctx context.Context, r PublicRequest, receipt content.PlaytestGrantReceipt) (map[string]any, error) {
	no := map[string]any{"availability": "unavailable"}
	if receipt.OperationType == content.PlaytestGrantRevoke {
		return no, nil
	}
	binding, _, e := p.config.Coordinator.playtestPair(ctx, ownerScope(r.Subject), p.config.Identity)
	if privatePlaytestInactive(e) {
		return no, nil
	}
	if e != nil {
		return nil, e
	}
	view, e := p.config.Content.ReadPrivatePlaytestMetadata(ctx, contentOwner(r), receipt.Metadata.GrantID, binding)
	if privatePlaytestInactive(e) {
		return no, nil
	}
	if e != nil {
		return nil, e
	}
	if view.GrantRevision != 1 || jsonHash(playtestMetadata(view.Metadata)) != jsonHash(playtestMetadata(receipt.Metadata)) {
		return nil, ErrInconsistent
	}
	return map[string]any{"availability": "available", "grantRevision": 1, "etag": view.ETag}, nil
}

func (p *PublicCore) writePrivatePlaytestGrant(ctx context.Context, r PublicRequest, revoke bool) (PublicResponse, error) {
	if e := p.playtestReady(); e != nil {
		return PublicResponse{}, e
	}
	if len(r.Body) == 0 || len(r.Body) > 16384 {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var decoded content.DecodedPlaytestGrant
	var e error
	if revoke {
		decoded, e = p.config.Content.DecodePlaytestGrantRevoke(r.Parameters["grantId"], r.Parameters["If-Match"], r.Body)
	} else {
		decoded, e = p.config.Content.DecodePlaytestGrantCreate(r.Parameters["packageId"], r.Body)
	}
	if e != nil {
		return PublicResponse{}, privatePlaytestError(e)
	}
	op, e := newPublicID("operation")
	if e != nil {
		return PublicResponse{}, unavailable()
	}
	grant, version := "", ""
	if !revoke {
		grant, e = newPublicID("playtestgrant")
		if e != nil {
			return PublicResponse{}, unavailable()
		}
		version, e = newPublicID("worldversion")
		if e != nil {
			return PublicResponse{}, unavailable()
		}
	}
	var response PublicResponse
	wrote := false
	unknownOperation := ""
	knowledge, e := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if e := p.contentAuthorize(tx, r); e != nil {
			return e
		}
		if e := p.contentAuthority(tx, r, true); e != nil {
			return e
		}
		receipt, e := p.config.Content.InspectPlaytestGrantOperation(tx, contentOwner(r), decoded.OperationType, decoded.TargetID, r.IdempotencyKey, decoded.RequestFingerprint)
		if errors.Is(e, content.ErrNotFound) {
			var result content.PlaytestGrantWrite
			if revoke {
				result, e = p.config.Content.RevokePlaytestGrant(tx, contentOwner(r), content.PlaytestGrantRevokeCommand{OperationID: op, GrantID: decoded.TargetID, IdempotencyKey: r.IdempotencyKey, IfMatch: decoded.IfMatch, RequestJSON: decoded.RequestJSON()})
			} else {
				binding, _, err := p.config.Coordinator.playtestPair(tx, ownerScope(r.Subject), p.config.Identity)
				if err != nil {
					return err
				}
				result, e = p.config.Content.CreatePlaytestGrant(tx, contentOwner(r), content.PlaytestGrantCreateCommand{OperationID: op, GrantID: grant, WorldVersionID: version, PackageID: decoded.TargetID, IdempotencyKey: r.IdempotencyKey, RequestJSON: decoded.RequestJSON(), Binding: binding})
			}
			if e == nil {
				receipt = result.Receipt
				wrote = !result.Replayed
				unknownOperation = receipt.OperationID
			}
		}
		if e != nil {
			return e
		}
		if receipt.OperationType != decoded.OperationType || receipt.TargetID != decoded.TargetID || receipt.IdempotencyKey != r.IdempotencyKey || receipt.RequestFingerprint != decoded.RequestFingerprint || receipt.Metadata.Validate() != nil {
			return ErrInconsistent
		}
		availability, e := p.playtestGrantAvailability(tx, r, receipt)
		if e != nil {
			return e
		}
		status := 201
		if revoke {
			status = 200
		}
		response, e = p.playtestResponse(status, "PrivatePlaytestGrantWrite", map[string]any{"kind": "located", "receipt": playtestReceipt(receipt), "availability": availability})
		if e != nil {
			return e
		}
		return p.contentAdmission(tx, r)
	})
	if knowledge == Reconciling {
		if wrote {
			return PublicResponse{}, privatePlaytestWriteUnknown(unknownOperation)
		}
		return PublicResponse{}, unavailable()
	}
	if e != nil {
		return PublicResponse{}, privatePlaytestError(e)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}

func (p *PublicCore) readPrivatePlaytestGrantOriginal(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if e := p.playtestReady(); e != nil {
		return PublicResponse{}, e
	}
	if len(r.Body) > 16384 || p.config.Validator.Validate("#/$defs/PrivatePlaytestGrantOriginalReadQuery", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var q struct{ OperationType, TargetID, IdempotencyKey, RequestFingerprint string }
	if json.Unmarshal(r.Body, &q) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var response PublicResponse
	k, e := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if e := p.contentAuthorize(tx, r); e != nil {
			return e
		}
		if e := p.contentAuthority(tx, r, false); e != nil {
			return e
		}
		receipt, e := p.config.Content.InspectPlaytestGrantOperation(tx, contentOwner(r), q.OperationType, q.TargetID, q.IdempotencyKey, q.RequestFingerprint)
		if errors.Is(e, content.ErrNotFound) {
			response, e = p.playtestResponse(200, "PrivatePlaytestGrantOriginalReadResult", map[string]any{"kind": "not_located", "resultIsNoncommitProof": false})
		} else if e == nil {
			availability, err := p.playtestGrantAvailability(tx, r, receipt)
			if err != nil {
				return err
			}
			response, e = p.playtestResponse(200, "PrivatePlaytestGrantOriginalReadResult", map[string]any{"kind": "located", "receipt": playtestReceipt(receipt), "availability": availability})
		}
		if e != nil {
			return e
		}
		return p.contentAdmission(tx, r)
	})
	// A read-only COMMIT/ACK uncertainty never publishes pre-read metadata or a
	// negative result, and never invents a write operation identity.
	if k != Committed {
		if e != nil && k == KnownNotCommitted {
			return PublicResponse{}, privatePlaytestError(e)
		}
		return PublicResponse{}, unavailable()
	}
	if e != nil {
		return PublicResponse{}, privatePlaytestError(e)
	}
	return response, nil
}

func (p *PublicCore) getPrivatePlaytest(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if e := p.playtestReady(); e != nil {
		return PublicResponse{}, e
	}
	grantID := r.Parameters["grantId"]
	var response PublicResponse
	k, e := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if e := p.config.Identity.AuthorizeInTransaction(tx, r.Subject, "PLAYER", time.Now()); e != nil {
			return e
		}
		binding, _, e := p.config.Coordinator.playtestPair(tx, ownerScope(r.Subject), p.config.Identity)
		if privatePlaytestInactive(e) {
			response, e = p.playtestResponse(200, "PrivatePlaytestDescriptor", map[string]any{"kind": "unavailable", "grantId": grantID})
			return e
		}
		if e != nil {
			return e
		}
		view, e := p.config.Content.ReadPrivatePlaytestMetadata(tx, contentOwner(r), grantID, binding)
		if privatePlaytestInactive(e) {
			response, e = p.playtestResponse(200, "PrivatePlaytestDescriptor", map[string]any{"kind": "unavailable", "grantId": grantID})
			return e
		}
		if e != nil {
			return e
		}
		admission, e := p.config.Content.AdmitPrivatePlaytest(tx, contentOwner(r), grantID, binding)
		if e != nil {
			return e
		}
		projected, e := p.config.Content.ReadPrivatePlaytestProjection(tx, contentOwner(r), admission)
		if e != nil {
			return e
		}
		response, e = p.playtestResponse(200, "PrivatePlaytestDescriptor", map[string]any{"kind": "available", "grant": playtestMetadata(view.Metadata), "grantRevision": 1, "etag": view.ETag, "compatibilityRequirements": json.RawMessage(projected.Projection.CompatibilityJSON)})
		if e != nil {
			return e
		}
		return p.config.Content.CheckPrivatePlaytestAdmission(tx, contentOwner(r), admission)
	})
	if k != Committed {
		if e != nil && k == KnownNotCommitted {
			return PublicResponse{}, privatePlaytestError(e)
		}
		return PublicResponse{}, unavailable()
	}
	if e != nil {
		return PublicResponse{}, privatePlaytestError(e)
	}
	return response, nil
}
