package facade

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	memory "dreamecho.local/core/internal/memory/application/facade"
)

func learningSettingsReceiptJSON(v Scope, c memory.LearningSettingsReceipt) map[string]any {
	return map[string]any{"operationId": c.OperationID, "instanceId": v.InstanceID, "branchId": v.BranchID, "idempotencyKey": c.IdempotencyKey, "requestFingerprint": c.RequestFingerprint, "learningEnabled": c.LearningEnabled, "previousGovernanceRevision": c.PreviousGovernanceRevision, "governanceRevision": c.GovernanceRevision, "watermark": c.Watermark, "createdAt": stamp(c.CreatedAt)}
}

func (p *PublicCore) memoryLearningSettings(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if p == nil || p.config.Memory == nil || p.config.World == nil || p.config.Identity == nil || p.config.UnitOfWork == nil || p.config.Validator == nil || p.config.Coordinator == nil || !p.config.Coordinator.ready() {
		return PublicResponse{}, unavailable()
	}
	v := ownerScope(r.Subject)
	v.BranchID = r.Parameters["branchId"]
	var command struct {
		InstanceID                 string
		LearningEnabled            bool
		ExpectedGovernanceRevision memory.GovernanceRevision
	}
	var original struct{ InstanceID, IdempotencyKey, RequestFingerprint string }
	switch r.OperationID {
	case "getMemoryLearningSettings":
		v.InstanceID = r.Parameters["instanceId"]
	case "setMemoryLearningSettings":
		if p.config.Validator.Validate("#/$defs/UpdateMemoryLearningSettingsRequest", r.Body) != nil || json.Unmarshal(r.Body, &command) != nil {
			return PublicResponse{}, publicError(ErrInvalid)
		}
		v.InstanceID = command.InstanceID
	case "readOriginalMemoryLearningSettings":
		if p.config.Validator.Validate("#/$defs/MemoryLearningSettingsOriginalQuery", r.Body) != nil || json.Unmarshal(r.Body, &original) != nil {
			return PublicResponse{}, publicError(ErrInvalid)
		}
		v.InstanceID = original.InstanceID
	default:
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var response PublicResponse
	knowledge, err := p.config.UnitOfWork.Within(ctx, v, func(tx context.Context) error {
		if err := p.config.Identity.AuthorizeInTransaction(tx, r.Subject, "PLAYER", time.Now()); err != nil {
			return err
		}
		if err := p.contentAuthority(tx, r, r.OperationID == "setMemoryLearningSettings"); err != nil {
			return err
		}
		if _, err := p.config.World.Read(tx, worldScope(v)); err != nil {
			return err
		}
		var value any
		schema := "MemoryLearningSettings"
		status := 200
		switch r.OperationID {
		case "getMemoryLearningSettings":
			current, err := p.config.Memory.ReadLearningSettings(tx, memoryScope(v))
			if err != nil {
				return err
			}
			value = map[string]any{"schemaVersion": "1", "scope": playtestScopeIdentity(v), "learningEnabled": current.LearningEnabled, "governanceRevision": current.GovernanceRevision, "watermark": current.Watermark}
		case "setMemoryLearningSettings":
			var body any
			if json.Unmarshal(r.Body, &body) != nil {
				return ErrInvalid
			}
			input, _ := json.Marshal(map[string]any{"operationType": "memory_learning_settings.update", "branchId": v.BranchID, "body": body})
			fingerprint, err := canonicalHash(input)
			if err != nil {
				return ErrInvalid
			}
			operationID, err := newPublicID("operation")
			if err != nil {
				return err
			}
			receipt, err := p.config.Memory.SetLearningSettings(tx, memoryScope(v), memory.LearningSettingsCommand{OperationID: operationID, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: fingerprint, LearningEnabled: command.LearningEnabled, ExpectedGovernanceRevision: command.ExpectedGovernanceRevision})
			if err != nil {
				return err
			}
			value = learningSettingsReceiptJSON(v, receipt)
			schema = "MemoryLearningSettingsReceipt"
			status = 201
		case "readOriginalMemoryLearningSettings":
			receipt, err := p.config.Memory.InspectLearningSettings(tx, memoryScope(v), original.IdempotencyKey, original.RequestFingerprint)
			if errors.Is(err, memory.ErrNotFound) {
				value = map[string]any{"kind": "not_located", "resultIsNoncommitProof": false}
			} else if err != nil {
				return err
			} else {
				value = map[string]any{"kind": "located", "receipt": learningSettingsReceiptJSON(v, receipt)}
			}
			schema = "MemoryLearningSettingsOriginalResult"
		}
		raw, err := json.Marshal(value)
		if err != nil || p.config.Validator.Validate("#/$defs/"+schema, raw) != nil {
			return memory.ErrInvalid
		}
		response = PublicResponse{Status: status, Body: raw}
		if err := p.contentAuthority(tx, r, false); err != nil {
			return err
		}
		return p.config.Identity.AuthorizeInTransaction(tx, r.Subject, "PLAYER", time.Now())
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if err != nil {
		return PublicResponse{}, memoryPublicError(err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
