package facade

import (
	"context"
	memory "dreamecho.local/core/internal/memory/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	"encoding/json"
	"errors"
	"time"
)

func (p *PublicCore) executeStoryProfileCommand(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if p == nil || p.config.Memory == nil || p.config.Identity == nil || p.config.World == nil || p.config.EntryGate == nil || p.config.UnitOfWork == nil || p.config.Coordinator == nil || p.config.Validator == nil {
		return PublicResponse{}, unavailable()
	}
	requestRef, responseRef, status := "", "", 200
	switch r.OperationID {
	case "readStoryProfileCommandTarget":
		requestRef, responseRef = "StoryProfileCommandTargetQueryV1", "StoryProfileCommandTargetReadyV1"
	case "submitStoryProfileCommand":
		requestRef, responseRef, status = "StoryProfileCommandRequestV1", "StoryProfileCommandReceiptV1", 201
	case "readStoryProfileCommandOriginal":
		requestRef, responseRef = "StoryProfileCommandOriginalQueryV1", "StoryProfileCommandOriginalResultV1"
	default:
		return PublicResponse{}, unavailable()
	}
	if len(r.Body) == 0 || len(r.Body) > 16384 || p.config.Validator.Validate("#/$defs/"+requestRef, r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	raw, e := canonical(r.Body)
	if e != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	s := ownerScope(r.Subject)
	s.InstanceID = r.Parameters["instanceId"]
	s.BranchID = r.Parameters["branchId"]
	var value any
	k, e := p.config.UnitOfWork.Within(ctx, s, func(tx context.Context) error {
		admit := func() error {
			if e := p.config.Identity.AuthorizeInTransaction(tx, r.Subject, "PLAYER", time.Now()); e != nil {
				return e
			}
			return p.contentAuthority(tx, r, false)
		}
		if e := admit(); e != nil {
			return e
		}
		if _, e := p.config.World.Read(tx, worldScope(s)); e != nil {
			return e
		}
		if r.OperationID == "readStoryProfileCommandOriginal" {
			var q memory.StoryProfileCommandOriginalQuery
			if json.Unmarshal(raw, &q) != nil {
				return ErrInvalid
			}
			receipt, e := p.config.Memory.InspectStoryProfileCommand(tx, memoryScope(s), q)
			if errors.Is(e, memory.ErrNotFound) {
				value = map[string]any{"kind": "not_located", "resultIsNoncommitProof": false}
			} else if e != nil {
				return e
			} else {
				value = map[string]any{"kind": "located", "receipt": receipt}
			}
			return admit()
		}
		var q memory.StoryProfileTargetQuery
		var request memory.StoryProfileCommandRequest
		if r.OperationID == "submitStoryProfileCommand" {
			if json.Unmarshal(raw, &request) != nil {
				return ErrInvalid
			}
			q = request.StoryProfileTargetQuery
			fp, e := memory.StoryProfileCommandFingerprint(memoryScope(s), raw)
			if e != nil {
				return e
			}
			binding, e := memory.StoryProfileCommandTargetBinding(memoryScope(s), q)
			if e != nil {
				return e
			}
			original := memory.StoryProfileCommandOriginalQuery{SchemaVersion: "1", Protocol: memory.StoryProfileCommandProtocol, ObserverID: q.ObserverID, TargetBindingHash: binding, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: fp}
			if found, e := p.config.Memory.InspectStoryProfileCommand(tx, memoryScope(s), original); e == nil {
				value = found
				return admit()
			} else if !errors.Is(e, memory.ErrNotFound) {
				return e
			}
		} else if json.Unmarshal(raw, &q) != nil {
			return ErrInvalid
		}
		entry, e := p.config.EntryGate.Admit(tx, s)
		if e != nil {
			return e
		}
		if _, e = p.config.Memory.LockGovernanceMetadata(tx, memoryScope(s)); e != nil {
			return e
		}
		if _, e = p.config.World.LockBranch(tx, worldScope(s)); e != nil {
			return e
		}
		state, e := p.config.World.Read(tx, worldScope(s))
		if e != nil {
			return e
		}
		if state.Revision != q.WorldRevision {
			return world.ErrConflict
		}
		if !storyProfileObserverInWorld(state, q.ObserverID) {
			return memory.ErrBlocked
		}
		if r.OperationID == "readStoryProfileCommandTarget" {
			preview, e := p.config.Memory.ReadStoryProfileCommandTarget(tx, memoryScope(s), q, state.SceneID)
			if e != nil {
				return e
			}
			expires := preview.ExpiresAt
			auth, e := p.config.Identity.AuthorizedUntilInTransaction(tx, r.Subject, "PLAYER", time.Now())
			if e != nil {
				return e
			}
			for _, limit := range []time.Time{r.Subject.ExpiresAt, auth, preview.IssuedAt.Add(30 * time.Second)} {
				if limit.Before(expires) {
					expires = limit
				}
			}
			if proof := entry.proof; proof != nil && proof.binding.Kind == "private_playtest" {
				for _, limit := range []time.Time{proof.authorizationExpiresAt, proof.grant.Metadata.ExpiresAt} {
					if limit.Before(expires) {
						expires = limit
					}
				}
			}
			if !expires.After(time.Now()) {
				return memory.ErrBlocked
			}
			value = map[string]any{"kind": "ready", "scope": playtestScopeIdentity(s), "observerCharacterId": q.ObserverID, "targetBindingHash": preview.TargetBindingHash, "annotationRevision": preview.AnnotationRevision, "target": preview.Target, "sourceManifest": preview.Manifest, "lease": map[string]any{"kind": "owner_bound", "principalId": r.Subject.PrincipalID, "sessionEpoch": r.Subject.SessionEpoch, "authorizationVersion": r.Subject.AuthorizationVersion, "sourceManifestHash": preview.Manifest.ManifestHash, "issuedAt": playtestTimestamp(preview.IssuedAt), "expiresAt": playtestTimestamp(expires)}}
		} else {
			fp, e := memory.StoryProfileCommandFingerprint(memoryScope(s), raw)
			if e != nil {
				return e
			}
			op, e := newPublicID("operation")
			if e != nil {
				return e
			}
			deadline, e := p.config.Identity.AuthorizedUntilInTransaction(tx, r.Subject, "PLAYER", time.Now())
			if e != nil {
				return e
			}
			if r.Subject.ExpiresAt.Before(deadline) {
				deadline = r.Subject.ExpiresAt
			}
			if proof := entry.proof; proof != nil && proof.binding.Kind == "private_playtest" {
				for _, limit := range []time.Time{proof.authorizationExpiresAt, proof.grant.Metadata.ExpiresAt} {
					if limit.Before(deadline) {
						deadline = limit
					}
				}
			}
			if deadline.IsZero() || !deadline.After(time.Now()) {
				return memory.ErrBlocked
			}
			receipt, e := p.config.Memory.ApplyStoryProfileCommand(tx, memoryScope(s), memory.StoryProfileCommand{OperationID: op, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: fp, RequestJSON: raw, SceneID: state.SceneID, SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion, SubjectExpiresAt: deadline})
			if e != nil {
				return e
			}
			value = receipt
		}
		if _, e = p.config.EntryGate.Tail(tx, s, entry); e != nil {
			return e
		}
		return admit()
	})
	if k == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if e != nil {
		return PublicResponse{}, memoryPublicError(e)
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	body, e := json.Marshal(value)
	if e != nil || len(body) > 65536 || p.config.Validator.Validate("#/$defs/"+responseRef, body) != nil {
		return PublicResponse{}, unavailable()
	}
	return PublicResponse{Status: status, Body: body, Headers: map[string]string{"Cache-Control": "no-store"}}, nil
}
