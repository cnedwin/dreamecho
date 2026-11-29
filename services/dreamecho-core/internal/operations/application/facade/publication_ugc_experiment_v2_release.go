package facade

import (
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	"encoding/json"
	"errors"
)

func (p *PublicCore) approvedWorldReleaseV2(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if p == nil || p.config.PublicationUGC == nil || p.config.Identity == nil || p.config.Coordinator == nil || p.config.UnitOfWork == nil || p.config.Validator == nil {
		return PublicResponse{}, unavailable()
	}
	original := r.OperationID == "readApprovedWorldReleaseOriginalV2"
	state := r.OperationID == "getApprovedWorldReleaseStateV2"
	ref := "ChangeApprovedWorldReleaseRequestV2"
	outref := "ApprovedWorldReleaseReceiptV2"
	status := 201
	if original {
		ref = "ApprovedWorldReleaseOriginalQueryV2"
		outref = "ApprovedWorldReleaseOriginalResultV2"
		status = 200
	}
	if state {
		outref = "ApprovedWorldReleaseStateV2"
		status = 200
	}
	if !state && (len(r.Body) > 16384 || p.config.Validator.Validate("#/$defs/"+ref, r.Body) != nil) {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	op := ""
	var e error
	if !original && !state {
		op, e = newPublicID("operation")
		if e != nil {
			return PublicResponse{}, unavailable()
		}
	}
	var result any
	k, e := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		actor, e := p.approvedExperimentActor(tx, r, "AUTHOR")
		if e != nil {
			return e
		}
		if state {
			raw, e := p.config.PublicationUGC.ReadApprovedWorldReleaseStateV2(tx, contentOwner(r), r.Parameters["publicationId"])
			if e != nil {
				return e
			}
			result = json.RawMessage(raw)
			return nil
		}
		if original {
			var q struct{ PublicationID, IdempotencyKey, RequestFingerprint string }
			if json.Unmarshal(r.Body, &q) != nil {
				return ErrInvalid
			}
			raw, e := p.config.PublicationUGC.ReadApprovedWorldReleaseOriginalV2(tx, contentOwner(r), q.PublicationID, q.IdempotencyKey, q.RequestFingerprint)
			if errors.Is(e, content.ErrNotFound) {
				result = map[string]any{"kind": "not_located", "resultIsNoncommitProof": false}
				return nil
			}
			if e != nil {
				return e
			}
			result = map[string]any{"kind": "located", "receipt": json.RawMessage(raw)}
			return nil
		}
		fp, e := canonicalHash(mustPolicyJSON(map[string]any{"kind": "dreamecho.approved_experiment.world_release.v2", "request": json.RawMessage(r.Body)}))
		if e != nil {
			return e
		}
		raw, e := p.config.PublicationUGC.ChangeApprovedWorldReleaseV2(tx, contentOwner(r), content.ApprovedWorldReleaseCommandV2{Actor: actor, OperationID: op, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: fp, RequestJSON: r.Body})
		if e != nil {
			return e
		}
		var receipt struct{ OperationID string }
		if json.Unmarshal(raw, &receipt) != nil {
			return ErrInconsistent
		}
		op = receipt.OperationID
		result = json.RawMessage(raw)
		return nil
	})
	if k == Reconciling && !original && !state {
		return PublicResponse{}, DetailedPublicFailure{PublicFailure: PublicFailure{503, "DREAMECHO_WRITE_OUTCOME_UNKNOWN", false}, Details: map[string]any{"operationId": op}}
	}
	if e != nil {
		return PublicResponse{}, publicationUGCPublicError(e)
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	return p.publicationUGCResponse(status, outref, result)
}
