package facade

import (
	"context"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	world "dreamecho.local/core/internal/world/application/facade"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
)

type publicRunSnapshot struct {
	JSON               map[string]any
	Result             map[string]any
	Snapshot           interaction.ControlSnapshot
	Terminal           TerminalMetadata
	Events             []domain.Event
	DeletionEpoch      uint64
	PermissionRevision uint64
	ReadReady          bool
	Plan               json.RawMessage
}

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000Z") }
func (p *PublicCore) readRun(ctx context.Context, r PublicRequest, location Location, metadataOnly ...bool) (publicRunSnapshot, error) {
	out := publicRunSnapshot{}
	c := p.config
	if c.Coordinator == nil || !c.Coordinator.ready() || c.UnitOfWork == nil || c.Validator == nil || c.Memory == nil {
		return out, unavailable()
	}
	coordinator := c.Coordinator
	scope := location.Scope
	id := Identity(location.Identity)
	knowledge, e := c.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		if _, e := coordinator.authority(tx, scope, false); e != nil {
			return e
		}
		// Entry admission can already read the ingress source. Coordinate the
		// complete snapshot before that first source lock, so concurrent learning
		// cannot acquire the remaining sources in a different order.
		if _, e := c.Memory.LockReadLineage(tx, memoryScope(scope)); e != nil {
			return e
		}
		entry, entryErr := coordinator.admitEntry(tx, scope)
		entryActive := entryErr == nil
		if entryErr != nil && !privatePlaytestInactive(entryErr) && !errors.Is(entryErr, world.ErrNotFound) {
			return entryErr
		}
		status, e := c.Memory.ReadGovernanceStatus(tx, memoryScope(scope))
		if e != nil {
			return e
		}
		out.DeletionEpoch = status.Revision.DeletionEpoch
		out.PermissionRevision = status.Revision.PermissionRevision
		out.ReadReady = status.ReadReady && entryActive
		snapshot, e := coordinator.config.Interaction.Inspect(tx, interactionScope(scope), id)
		if e != nil {
			return e
		}
		out.Snapshot = snapshot
		events, e := coordinator.config.Store.Events(tx, scope, ownIdentity(id), 0)
		if e != nil {
			return e
		}
		if len(events) == 0 || len(events) >= 256 {
			return ErrInconsistent
		}
		out.Events = events
		next := uint64(0)
		attempt := uint64(0)
		for _, event := range events {
			if event.Sequence != next {
				return ErrInconsistent
			}
			next++
			if event.Attempt > attempt {
				attempt = event.Attempt
			}
		}
		planRevision := uint64(1)
		if snapshot.Prepared != nil {
			planRevision = snapshot.Prepared.PlanRevision
		}
		result := map[string]any{"kind": "pending"}
		out.Result = result
		operation := map[string]any{"operationId": location.OperationID, "operationType": "turn.create", "idempotencyKey": snapshot.Accepted.IdempotencyKey, "ownerPrincipalId": scope.PrincipalID, "sessionEpoch": location.SessionEpoch, "targetId": scope.BranchID, "payloadHash": id.InputFingerprint}
		run := map[string]any{"runId": id.RunID, "turnId": id.TurnID, "commitKey": id.CommitKey, "status": "accepted", "businessOutcome": "open", "commitStatus": "not_started", "deliveryStatus": "pending", "planRevision": planRevision, "attempt": attempt, "operation": operation, "worldRevision": snapshot.Accepted.AcceptedRevision, "createdAt": stamp(location.CreatedAt), "updatedAt": stamp(location.UpdatedAt), "recovery": map[string]any{"mode": "poll", "deletionEpoch": out.DeletionEpoch, "nextSequence": next, "snapshotRequired": false}, "result": result}
		if c.StreamCursors != nil && next > 0 {
			expires := coordinator.config.Now().UTC().Add(2 * time.Minute)
			if r.Subject.ExpiresAt.Before(expires) {
				expires = r.Subject.ExpiresAt.UTC()
			}
			opaque, e := c.StreamCursors.Seal(StreamCursorBinding{TenantID: r.Subject.TenantID, PrincipalID: r.Subject.PrincipalID, SessionEpoch: r.Subject.SessionEpoch, RunID: id.RunID, LastSequence: next - 1, AudienceRevision: snapshot.Accepted.AcceptedRevision, DeletionEpoch: out.DeletionEpoch, PermissionRevision: out.PermissionRevision, ExpiresAt: expires})
			if e != nil {
				return e
			}
			run["recovery"].(map[string]any)["cursor"] = opaque
		}
		var recoveryStatus domain.RecoveryStatus
		if !terminal(snapshot) {
			if reader, ok := coordinator.config.Store.(ports.RecoveryStatusReader); ok {
				recoveryStatus, e = reader.ReadRecoveryStatus(tx, scope, ownIdentity(id))
				if e != nil {
					return e
				}
			}
		}
		if snapshot.ExecutionStatus != "ACCEPTED" || recoveryStatus.HasConsumedDispatch {
			run["status"] = "running"
		}
		// A prepared original or unknown external outcome requires inspection of
		// that same operation. Missing receipts never authorize failure or retry.
		if snapshot.ExecutionStatus == "RECONCILING" || snapshot.CommitStatus == "RECONCILING" || snapshot.Prepared != nil || recoveryStatus.HasUnknownDispatch || recoveryStatus.HasReconcilingJob {
			run["status"] = "reconciling"
			run["commitStatus"] = "reconciling"
			run["recovery"].(map[string]any)["mode"] = "inspect_original"
		}
		if terminal(snapshot) {
			store, ok := coordinator.config.Store.(ports.TerminalStore)
			if !ok {
				return ErrInconsistent
			}
			meta, e := store.TerminalMetadata(tx, scope, ownIdentity(id))
			if e != nil {
				return e
			}
			out.Terminal = meta
			if meta.OccurredAt.IsZero() || meta.OccurredAt.Before(location.CreatedAt) {
				return ErrInconsistent
			}
			run["updatedAt"] = stamp(meta.OccurredAt)
			run["recovery"].(map[string]any)["mode"] = "terminal"
			if snapshot.BusinessOutcome == "COMMITTED" {
				receipt := snapshot.Receipt
				if receipt == nil || meta.Kind != "COMMITTED" || meta.ReceiptID != receipt.ReceiptID {
					return ErrInconsistent
				}
				availability := "revoked"
				if snapshot.Prepared == nil || snapshot.Prepared.SourceManifestHash != meta.SourceManifestHash {
					return ErrInconsistent
				}
				originalManifestCurrent := false
				if status.ReadReady && entryActive {
					original, e := c.Memory.ReadManifest(tx, memoryScope(scope), snapshot.Prepared.SourceManifestID)
					if e == nil {
						if original.TurnID != id.TurnID || original.RunID != id.RunID || original.Manifest.ManifestHash != meta.SourceManifestHash {
							return ErrInconsistent
						}
						originalManifestCurrent = true
					} else if !errors.Is(e, memory.ErrConflict) && !errors.Is(e, memory.ErrBlocked) && !errors.Is(e, memory.ErrNotFound) {
						return e
					}
				}
				if originalManifestCurrent && len(metadataOnly) > 0 && metadataOnly[0] {
					if _, e := c.Memory.ReadSource(tx, memoryScope(scope), meta.ResultSourceID); e == nil {
						availability = "available"
					}
				} else if originalManifestCurrent {
					body, e := c.Memory.ReadSourceBody(tx, memoryScope(scope), meta.ResultSourceID)
					if e == nil {
						if body.Kind != "delivery" || c.Validator.Validate("#/$defs/PresentationPlan", []byte(body.Text)) != nil {
							return ErrInconsistent
						}
						var plan struct {
							PlanID, RunID, TurnID string
							WorldRevision         uint64
						}
						if json.Unmarshal([]byte(body.Text), &plan) != nil || plan.PlanID != meta.PlanID || plan.RunID != id.RunID || plan.TurnID != id.TurnID || plan.WorldRevision != receipt.WorldRevisionAfter {
							return ErrInconsistent
						}
						availability = "available"
						out.Plan = json.RawMessage(body.Text)
					}
				}
				commit := map[string]any{"receiptId": receipt.ReceiptID, "commitKey": id.CommitKey, "turnId": id.TurnID, "runId": id.RunID, "inputFingerprint": id.InputFingerprint, "proposalDigest": receipt.ProposalDigest, "commitAttemptId": receipt.CommitAttemptID, "authorityGeneration": receipt.AuthorityGeneration, "worldRevisionAfter": receipt.WorldRevisionAfter, "userSettlementId": receipt.SettlementID, "capturedUnits": strconv.FormatUint(snapshot.CapturedUnits, 10), "releasedUnits": strconv.FormatUint(snapshot.ReleasedUnits, 10), "heldUnits": "0", "resultRefs": []string{meta.DeliveryID}, "eventRefs": []string{meta.EventID}, "sourceManifestHash": meta.SourceManifestHash, "committedAt": stamp(meta.OccurredAt)}
				result = map[string]any{"kind": "committed", "receipt": commit, "deliveryId": meta.DeliveryID, "presentationPlanId": meta.PlanID, "bodyAvailability": availability}
				run["status"] = "committed"
				run["businessOutcome"] = "committed"
				run["commitStatus"] = "committed"
				run["worldRevision"] = receipt.WorldRevisionAfter
				if availability == "available" {
					run["deliveryStatus"] = "ready"
				} else {
					run["deliveryStatus"] = "revoked"
				}
			} else {
				receipt := snapshot.AbortReceipt
				if receipt == nil || meta.Kind != "ABORTED" || meta.AbortDecisionID != receipt.AbortDecisionID {
					return ErrInconsistent
				}
				reason := strings.ToLower(receipt.Reason)
				if reason == "canceled" {
					reason = "cancelled"
				}
				abort := map[string]any{"abortDecisionId": receipt.AbortDecisionID, "turnId": id.TurnID, "runId": id.RunID, "commitKey": id.CommitKey, "inputFingerprint": id.InputFingerprint, "reason": reason, "releaseOperationId": receipt.ReleaseOperationID, "closedFence": receipt.NextFence, "controlVersion": receipt.ControlVersion, "branchReleased": true, "capturedUnits": "0", "releasedUnits": strconv.FormatUint(receipt.ReleasedUnits, 10), "heldUnits": "0", "abortedAt": stamp(meta.OccurredAt)}
				result = map[string]any{"kind": "aborted", "receipt": abort}
				run["status"] = reason
				run["businessOutcome"] = "aborted"
				run["commitStatus"] = "known_rolled_back"
			}
		}
		run["result"] = result
		out.Result = result
		out.JSON = run
		if entryActive {
			if e := coordinator.tailEntry(tx, scope, entry); e != nil {
				if !privatePlaytestInactive(e) {
					return e
				}
				out.Plan = nil
				out.ReadReady = false
				if result["kind"] == "committed" {
					result["bodyAvailability"] = "revoked"
					run["deliveryStatus"] = "revoked"
				}
			}
		}
		raw, e := json.Marshal(run)
		if e != nil || c.Validator.Validate("#/$defs/Run", raw) != nil {
			return ErrInconsistent
		}
		return nil
	})
	if e == nil && knowledge != Committed {
		return publicRunSnapshot{}, unavailable()
	}
	return out, e
}
func (p *PublicCore) getRun(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	c := p.config
	if c.Coordinator == nil {
		return PublicResponse{}, unavailable()
	}
	location, e := c.Coordinator.Locate(ctx, ownerScope(r.Subject), r.Parameters["runId"])
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	out, e := p.readRun(ctx, r, location)
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	return jsonResponse(200, out.JSON)
}
func (p *PublicCore) recoverOperation(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	c := p.config
	if c.Coordinator == nil || c.Validator == nil || c.UnitOfWork == nil {
		return PublicResponse{}, unavailable()
	}
	if c.Validator.Validate("#/$defs/OperationRecoveryQuery", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var query struct{ Kind, OperationID, OriginalIdempotencyKey, OperationType, TargetID, PayloadHash, ClientMessageID string }
	if json.Unmarshal(r.Body, &query) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	if query.OperationType != "turn.create" {
		return PublicResponse{}, unavailable()
	}
	var location Location
	var e error
	switch query.Kind {
	case "operation_id":
		location, e = c.Coordinator.Locate(ctx, ownerScope(r.Subject), query.OperationID)
	case "idempotency_key", "client_message":
		if query.OperationType != "turn.create" {
			return PublicResponse{}, unavailable()
		}
		scope, err := p.locateBranch(ctx, r, query.TargetID)
		if err != nil {
			e = err
			break
		}
		var original *interaction.Accepted
		_, e = c.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
			var err error
			if query.Kind == "idempotency_key" {
				original, err = c.Coordinator.config.Interaction.FindOriginal(tx, interactionScope(scope), query.OriginalIdempotencyKey, query.PayloadHash)
			} else {
				original, err = c.Coordinator.config.Interaction.FindByClientMessage(tx, interactionScope(scope), query.ClientMessageID, query.PayloadHash)
			}
			return err
		})
		if e == nil && original == nil {
			e = ErrNotFound
		}
		if e == nil {
			location, e = c.Coordinator.Locate(ctx, ownerScope(r.Subject), original.Identity.RunID)
		}
	default:
		return PublicResponse{}, publicError(ErrInvalid)
	}
	if errors.Is(e, ErrNotFound) || errors.Is(e, world.ErrNotFound) {
		return jsonResponse(200, map[string]any{"kind": "not_located", "resultIsNoncommitProof": false})
	}
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	if query.TargetID != location.Scope.BranchID || query.PayloadHash != location.Identity.InputFingerprint {
		return PublicResponse{}, PublicFailure{409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT", false}
	}
	out, e := p.readRun(ctx, r, location)
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	status := out.JSON["status"]
	if out.Snapshot.BusinessOutcome == "ABORTED" {
		status = "aborted"
	}
	return jsonResponse(200, map[string]any{"kind": "located", "operation": out.JSON["operation"], "runId": location.Identity.RunID, "status": status, "receipt": out.Result})
}
func (p *PublicCore) cancel(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	c := p.config
	if c.Coordinator == nil || c.Validator == nil || c.UnitOfWork == nil {
		return PublicResponse{}, unavailable()
	}
	if c.Validator.Validate("#/$defs/CancellationRequest", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	location, e := c.Coordinator.Locate(ctx, ownerScope(r.Subject), r.Parameters["runId"])
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	store, ok := c.Coordinator.config.Store.(ports.CancellationStore)
	if !ok {
		return PublicResponse{}, unavailable()
	}
	fingerprint := jsonHash(map[string]any{"fingerprintVersion": "1", "operationType": "run.cancel", "targetId": location.Identity.RunID, "body": json.RawMessage(r.Body)})
	op, e := newPublicID("operation")
	if e != nil {
		return PublicResponse{}, unavailable()
	}
	knowledge, e := c.UnitOfWork.Within(ctx, location.Scope, func(tx context.Context) error {
		if _, e := c.Coordinator.authority(tx, location.Scope, true); e != nil {
			return e
		}
		_, e := store.ClaimCancellation(tx, domain.CancellationClaim{Scope: location.Scope, Identity: location.Identity, OperationID: op, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: fingerprint, SessionEpoch: r.Subject.SessionEpoch})
		return e
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	decision, _ := newPublicID("decision")
	abort, _ := newPublicID("abortdecision")
	event, _ := newPublicID("event")
	result, e := c.Coordinator.Abort(ctx, location.Scope, AbortCommand{Identity: Identity(location.Identity), DecisionID: decision, AbortDecisionID: abort, OutboxEventID: event, Reason: "CANCELED"})
	// The probe transaction's knowledge does not prove the original business was
	// uncommitted. An OPEN original remains reconciling until a durable receipt.
	if e != nil || result.Knowledge != Committed || !terminal(result.Snapshot) {
		return jsonResponse(200, map[string]any{"status": "reconciling", "runId": location.Identity.RunID, "commitKey": location.Identity.CommitKey})
	}
	out, e := p.readRun(ctx, r, location)
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	status := "cancelled"
	if out.Snapshot.BusinessOutcome == "COMMITTED" {
		status = "already_committed"
	}
	return jsonResponse(200, map[string]any{"status": status, "receipt": out.Result["receipt"]})
}
