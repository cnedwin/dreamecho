package facade

import (
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	"encoding/json"
	"errors"
)

// Root mounts these operation IDs through the ordinary single-role public
// contract handler (ProblemDetails, requestId, no-store). No Runtime role here.
func (p *PublicCore) actorPrivateConfiguration(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if p == nil || p.config.PublicationUGC == nil || p.config.Identity == nil || p.config.Coordinator == nil || p.config.UnitOfWork == nil || p.config.Validator == nil {
		return PublicResponse{}, unavailable()
	}
	input, output, status := "ActorPrivateConfigurationRequestV1", "ActorPrivateConfigurationReceiptV1", 201
	switch r.OperationID {
	case "saveActorPrivateConfiguration":
	case "getActorPrivateConfiguration":
		input, output, status = "ActorPrivateConfigurationQueryV1", "ActorPrivateConfigurationStateV1", 200
	case "readActorPrivateConfigurationOriginal":
		input, output, status = "ActorPrivateConfigurationOriginalQueryV1", "ActorPrivateConfigurationOriginalResultV1", 200
	default:
		return PublicResponse{}, publicError(ErrInvalid)
	}
	if len(r.Body) > 8192 || p.config.Validator.Validate("#/$defs/"+input, r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	op := ""
	var e error
	if r.OperationID == "saveActorPrivateConfiguration" {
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
		switch r.OperationID {
		case "getActorPrivateConfiguration":
			var q struct{ ReleaseHash, CharacterID string }
			if json.Unmarshal(r.Body, &q) != nil {
				return ErrInvalid
			}
			raw, e := p.config.PublicationUGC.ReadActorPrivateConfiguration(tx, contentOwner(r), q.ReleaseHash, q.CharacterID)
			if errors.Is(e, content.ErrNotFound) {
				result = map[string]any{"kind": "not_configured"}
				return nil
			}
			if e != nil {
				return e
			}
			result = map[string]any{"kind": "configured", "configuration": json.RawMessage(raw)}
			return nil
		case "readActorPrivateConfigurationOriginal":
			var q struct{ IdempotencyKey, RequestFingerprint string }
			if json.Unmarshal(r.Body, &q) != nil {
				return ErrInvalid
			}
			raw, e := p.config.PublicationUGC.ReadActorPrivateConfigurationOriginal(tx, contentOwner(r), q.IdempotencyKey, q.RequestFingerprint)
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
		fp, e := canonicalHash(mustPolicyJSON(map[string]any{"kind": "dreamecho.actor_private_configuration.v1", "request": json.RawMessage(r.Body)}))
		if e != nil {
			return e
		}
		raw, e := p.config.PublicationUGC.SaveActorPrivateConfiguration(tx, contentOwner(r), content.ActorPrivateConfigurationCommand{Actor: actor, OperationID: op, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: fp, RequestJSON: r.Body})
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
	if k == Reconciling && r.OperationID == "saveActorPrivateConfiguration" {
		return PublicResponse{}, DetailedPublicFailure{PublicFailure: PublicFailure{503, "DREAMECHO_WRITE_OUTCOME_UNKNOWN", false}, Details: map[string]any{"operationId": op}}
	}
	if e != nil {
		return PublicResponse{}, publicationUGCPublicError(e)
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	return p.publicationUGCResponse(status, output, result)
}
