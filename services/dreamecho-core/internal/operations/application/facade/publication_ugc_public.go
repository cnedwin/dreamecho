package facade

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	content "dreamecho.local/core/internal/content/application/facade"
)

func publicationUGCPublicError(e error) error {
	switch {
	case errors.Is(e, content.ErrPublicationUGCConsentRequired):
		return DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_APPROVED_ROLE_CONSENT_REQUIRED", false}, Details: map[string]any{"reason": "actual_role_versions_require_explicit_world_use_consent"}}
	case errors.Is(e, content.ErrPublicationUGCBlocked):
		return DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_PUBLICATION_EVIDENCE_REQUIRED", false}, Details: map[string]any{"reason": "current_exact_validation_and_independent_approval_required"}}
	case errors.Is(e, content.ErrPublicationUGCUnavailable):
		return DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_PUBLICATION_NOT_CONFIGURED", false}, Details: map[string]any{"reason": "publication_policy_or_trusted_validation_not_configured"}}
	case errors.Is(e, content.ErrPublicationUGCForbidden):
		return PublicFailure{403, "DREAMECHO_IDENTITY_FORBIDDEN", false}
	default:
		return contentPublicError(e)
	}
}
func (p *PublicCore) publicationUGCResponse(status int, ref string, v any) (PublicResponse, error) {
	raw, e := json.Marshal(v)
	if e != nil {
		return PublicResponse{}, unavailable()
	}
	raw, e = canonical(raw)
	if e != nil || len(raw) > 393216 || p.config.Validator.Validate("#/$defs/"+ref, raw) != nil {
		return PublicResponse{}, unavailable()
	}
	return PublicResponse{Status: status, Body: raw, Headers: map[string]string{"Cache-Control": "no-store"}}, nil
}
func (p *PublicCore) publicationUGCAnyRole(ctx context.Context, r PublicRequest) (time.Time, error) {
	var until time.Time
	for _, role := range []string{"PLAYER", "AUTHOR", "OPERATOR"} {
		for _, actual := range r.Subject.Roles {
			if actual != role {
				continue
			}
			u, e := p.config.Identity.AuthorizedUntilInTransaction(ctx, r.Subject, role, time.Now())
			if e == nil && u.After(until) {
				until = u
			}
		}
	}
	if until.IsZero() {
		return until, ErrAuthority
	}
	return until, nil
}
func (p *PublicCore) executePublicationUGC(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if p == nil || p.config.PublicationUGC == nil || p.config.Identity == nil || p.config.Validator == nil || p.config.UnitOfWork == nil || p.config.Coordinator == nil {
		return PublicResponse{}, unavailable()
	}
	refs := map[string][2]string{"readPublicationUGCReadiness": {"PublicationUGCReadinessQueryV1", "PublicationUGCReadinessV1"}, "submitPublicationUGCReview": {"SubmitPublicationUGCReviewRequestV1", "PublicationUGCCommandReceiptV1"}, "readPublicationUGCSubmission": {"PublicationUGCSubmissionQueryV1", "PublicationUGCSubmissionV1"}, "reviewPublicationUGCSubmission": {"ReviewPublicationUGCRequestV1", "PublicationUGCCommandReceiptV1"}, "publishPublicationUGC": {"PublishPublicationUGCRequestV1", "PublicationUGCCommandReceiptV1"}, "withdrawPublicationUGC": {"WithdrawPublicationUGCRequestV1", "PublicationUGCCommandReceiptV1"}, "readPublicationUGCOriginal": {"PublicationUGCOriginalQueryV1", "PublicationUGCOriginalResultV1"}, "readPublicationUGC": {"ReadPublicationUGCQueryV1", "PublicationUGCReadViewV1"}, "getCreatorWorkspaceAccess": {"", "CreatorWorkspaceAccessV1"}}
	refs["getAuthorCreatorWorkspaceAccess"], refs["getReviewerCreatorWorkspaceAccess"] = refs["getCreatorWorkspaceAccess"], refs["getCreatorWorkspaceAccess"]
	refs["readPublicationUGCReviewSubmission"], refs["readPublicationUGCReviewOriginal"] = refs["readPublicationUGCSubmission"], refs["readPublicationUGCOriginal"]
	ref, ok := refs[r.OperationID]
	if !ok {
		return PublicResponse{}, unavailable()
	}
	raw := r.Body
	var e error
	if ref[0] != "" {
		if len(raw) > 16384 || p.config.Validator.Validate("#/$defs/"+ref[0], raw) != nil {
			return PublicResponse{}, publicError(ErrInvalid)
		}
		raw, e = canonical(raw)
		if e != nil {
			return PublicResponse{}, publicError(ErrInvalid)
		}
	}
	scope := contentOwner(r)
	status := 200
	var response PublicResponse
	k, e := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		until, e := p.publicationUGCAnyRole(tx, r)
		if e != nil {
			return e
		}
		if e = p.contentAuthority(tx, r, false); e != nil {
			return e
		}
		actor := content.PublicationUGCActor{SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion, SubjectExpiresAt: until}
		var value any
		requiredRole := ""
		require := func(role string) error {
			u, e := p.config.Identity.AuthorizedUntilInTransaction(tx, r.Subject, role, time.Now())
			if e != nil {
				return e
			}
			actor.SubjectExpiresAt = u
			requiredRole = role
			return nil
		}
		switch r.OperationID {
		case "getCreatorWorkspaceAccess", "getAuthorCreatorWorkspaceAccess", "getReviewerCreatorWorkspaceAccess":
			baseRole := "PLAYER"
			if r.OperationID == "getAuthorCreatorWorkspaceAccess" {
				baseRole = "AUTHOR"
			}
			if r.OperationID == "getReviewerCreatorWorkspaceAccess" {
				baseRole = "OPERATOR"
			}
			if e = require(baseRole); e != nil {
				return e
			}
			now := time.Now()
			expiry := now.Add(30 * time.Second)
			if actor.SubjectExpiresAt.Before(expiry) {
				expiry = actor.SubjectExpiresAt
			}
			canAuthor := require("AUTHOR") == nil
			if canAuthor && actor.SubjectExpiresAt.Before(expiry) {
				expiry = actor.SubjectExpiresAt
			}
			canReview := require("OPERATOR") == nil
			if canReview && actor.SubjectExpiresAt.Before(expiry) {
				expiry = actor.SubjectExpiresAt
			}
			requiredRole = baseRole
			if until.Before(expiry) {
				expiry = until
			}
			value = map[string]any{"schemaVersion": "1", "principalId": r.Subject.PrincipalID, "canAuthor": canAuthor, "canReview": canReview, "enrollment": "requires_configured_identity_authorization", "checkedAt": stamp(now), "validUntil": stamp(expiry)}
		case "readPublicationUGCReadiness":
			if e = require("AUTHOR"); e != nil {
				return e
			}
			var q struct {
				SchemaVersion string                       `json:"schemaVersion"`
				Target        content.PublicationUGCTarget `json:"target"`
			}
			if content.DecodePublicationUGC(raw, &q) != nil {
				return ErrInvalid
			}
			value, e = p.config.PublicationUGC.Readiness(tx, scope, q.Target)
		case "readPublicationUGCSubmission", "readPublicationUGCReviewSubmission":
			var q struct {
				AuthorPrincipalID string `json:"authorPrincipalId"`
				SubmissionID      string `json:"submissionId"`
			}
			if content.DecodePublicationUGC(raw, &q) != nil {
				return ErrInvalid
			}
			role := "AUTHOR"
			if r.OperationID == "readPublicationUGCReviewSubmission" {
				role = "OPERATOR"
				if q.AuthorPrincipalID == r.Subject.PrincipalID {
					return content.ErrPublicationUGCForbidden
				}
			} else if q.AuthorPrincipalID != r.Subject.PrincipalID {
				return content.ErrPublicationUGCForbidden
			}
			if e = require(role); e != nil {
				return e
			}
			value, e = p.config.PublicationUGC.Submission(tx, scope, actor, q.AuthorPrincipalID, q.SubmissionID)
		case "readPublicationUGC":
			var q struct {
				AuthorPrincipalID       string `json:"authorPrincipalId"`
				PublicationID           string `json:"publicationId"`
				ExpectedPublicationHash string `json:"expectedPublicationHash"`
			}
			if content.DecodePublicationUGC(raw, &q) != nil {
				return ErrInvalid
			}
			value, e = p.config.PublicationUGC.Read(tx, scope, actor, q.AuthorPrincipalID, q.PublicationID, q.ExpectedPublicationHash)
		case "readPublicationUGCOriginal", "readPublicationUGCReviewOriginal":
			var q content.PublicationUGCOriginalQuery
			if content.DecodePublicationUGC(raw, &q) != nil {
				return ErrInvalid
			}
			role := "AUTHOR"
			if r.OperationID == "readPublicationUGCReviewOriginal" {
				role = "OPERATOR"
				if q.OperationType != "publication_ugc.review" {
					return content.ErrPublicationUGCForbidden
				}
			} else if q.OperationType == "publication_ugc.review" {
				return content.ErrPublicationUGCForbidden
			}
			if e = require(role); e != nil {
				return e
			}
			receipt, re := p.config.PublicationUGC.Original(tx, scope, q)
			if errors.Is(re, content.ErrNotFound) {
				value = map[string]any{"kind": "not_located", "resultIsNoncommitProof": false}
			} else if re != nil {
				return re
			} else {
				value = map[string]any{"kind": "located", "receipt": receipt}
			}
		default:
			kind, target, role := "", "", "AUTHOR"
			switch r.OperationID {
			case "submitPublicationUGCReview":
				var q content.SubmitPublicationUGCReviewRequest
				if content.DecodePublicationUGC(raw, &q) != nil {
					return ErrInvalid
				}
				kind = "publication_ugc.submit"
				target = q.Target.Kind + ":" + q.Target.TargetID + ":" + strconv.FormatUint(q.Target.Revision, 10)
			case "reviewPublicationUGCSubmission":
				var q content.ReviewPublicationUGCRequest
				if content.DecodePublicationUGC(raw, &q) != nil {
					return ErrInvalid
				}
				kind, target, role = "publication_ugc.review", q.AuthorPrincipalID+":"+q.SubmissionID, "OPERATOR"
			case "publishPublicationUGC":
				var q content.PublishPublicationUGCRequest
				if content.DecodePublicationUGC(raw, &q) != nil {
					return ErrInvalid
				}
				kind, target = "publication_ugc.publish", q.SubmissionID
			case "withdrawPublicationUGC":
				var q content.WithdrawPublicationUGCRequest
				if content.DecodePublicationUGC(raw, &q) != nil {
					return ErrInvalid
				}
				kind, target = "publication_ugc.withdraw", q.PublicationID
			}
			if e = require(role); e != nil {
				return e
			}
			fp, e := p.config.PublicationUGC.Fingerprint(kind, target, raw)
			if e != nil {
				return e
			}
			ids := make([]string, 5)
			for index, name := range []string{"operation", "submission", "publication", "worldversion", "proof"} {
				ids[index], e = newPublicID(name)
				if e != nil {
					return e
				}
			}
			value, e = p.config.PublicationUGC.Write(tx, scope, content.PublicationUGCCommand{OperationID: ids[0], OperationType: kind, TargetID: target, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: fp, Actor: actor, RequestJSON: raw, SubmissionID: ids[1], PublicationID: ids[2], VersionID: ids[3], ProofID: ids[4]})
			status = 201
		}
		if e != nil {
			return e
		}
		response, e = p.publicationUGCResponse(status, ref[1], value)
		if e != nil {
			return e
		}
		if requiredRole != "" {
			if e = require(requiredRole); e != nil {
				return e
			}
		} else if _, e = p.publicationUGCAnyRole(tx, r); e != nil {
			return e
		}
		return p.contentAuthority(tx, r, false)
	})
	if k == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if e != nil {
		return PublicResponse{}, publicationUGCPublicError(e)
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
