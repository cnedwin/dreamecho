package postgres

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"time"
)

var _ ports.PublicationUGCStore = (*Store)(nil)

func publicationUGCError(e error) error {
	var p *pgconn.PgError
	if errors.As(e, &p) {
		switch p.Code {
		case "42501":
			return domain.ErrPublicationUGCForbidden
		case "P6301":
			return domain.ErrPublicationUGCBlocked
		case "P6302":
			return domain.ErrETagConflict
		case "P6303":
			return domain.ErrPublicationUGCUnavailable
		case "P6304":
			return domain.ErrNotFound
		case "P6305":
			return domain.ErrConflict
		case "P6306":
			return domain.ErrPublicationUGCConsentRequired
		}
	}
	return classify(e)
}
func (st *Store) ReadPublicationUGCPolicy(ctx context.Context, s domain.Scope) (domain.PublicationUGCPolicy, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return domain.PublicationUGCPolicy{}, e
	}
	var v domain.PublicationUGCPolicy
	e = tx.QueryRow(ctx, `SELECT policy_hash,reader_hash,route_hash,valid_until,enabled FROM dreamecho_content.publication_ugc_current_policy($1,$2,$3)`, args(s)...).Scan(&v.PolicyHash, &v.ReaderHash, &v.RouteHash, &v.ValidUntil, &v.Enabled)
	return v, publicationUGCError(e)
}
func (st *Store) PublicationUGCDependencyHash(ctx context.Context, s domain.Scope, t domain.PublicationUGCTarget) (string, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return "", e
	}
	b, e := json.Marshal(t)
	if e != nil {
		return "", e
	}
	var h string
	e = tx.QueryRow(ctx, `SELECT dreamecho_content.publication_ugc_dependency_hash($1,$2,$3,$4::jsonb)`, args(s, string(b))...).Scan(&h)
	return h, publicationUGCError(e)
}
func (st *Store) ReadPublicationUGCValidation(ctx context.Context, s domain.Scope, b domain.PublicationUGCBinding) (domain.PublicationUGCValidation, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return domain.PublicationUGCValidation{}, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_content.publication_ugc_validation($1,$2,$3,$4)`, args(s, b.BindingHash)...).Scan(&raw)
	if e != nil {
		return domain.PublicationUGCValidation{}, publicationUGCError(e)
	}
	var v domain.PublicationUGCValidation
	if json.Unmarshal(raw, &v) != nil || v.BindingHash != b.BindingHash {
		return v, domain.ErrInvalid
	}
	if v.Status == "PASS" && !v.Passed(b.BindingHash, time.Now()) {
		return v, domain.ErrPublicationUGCBlocked
	}
	return v, nil
}
func (st *Store) WritePublicationUGC(ctx context.Context, s domain.Scope, c domain.PublicationUGCCommand, p *domain.PreparedPublicationUGC) (json.RawMessage, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return nil, e
	}
	v := map[string]any{"operationId": c.OperationID, "operationType": c.OperationType, "targetId": c.TargetID, "idempotencyKey": c.IdempotencyKey, "requestFingerprint": c.RequestFingerprint, "sessionEpoch": c.Actor.SessionEpoch, "authorizationVersion": c.Actor.AuthorizationVersion, "subjectExpiresAt": c.Actor.SubjectExpiresAt, "request": json.RawMessage(c.RequestJSON), "submissionId": c.SubmissionID, "publicationId": c.PublicationID, "versionId": c.VersionID, "proofId": c.ProofID}
	if p != nil {
		v["binding"] = p.Binding
		v["preview"] = json.RawMessage(p.PreviewJSON)
	}
	raw, e := json.Marshal(v)
	if e != nil {
		return nil, e
	}
	var result []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_content.write_publication_ugc($1,$2,$3,$4::jsonb)`, args(s, string(raw))...).Scan(&result)
	return result, publicationUGCError(e)
}
func (st *Store) ReadPublicationUGCOriginal(ctx context.Context, s domain.Scope, q domain.PublicationUGCOriginalQuery) (json.RawMessage, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return nil, e
	}
	var raw []byte
	var fingerprint string
	e = tx.QueryRow(ctx, `SELECT receipt_json,request_fingerprint FROM dreamecho_content.publication_ugc_commands WHERE `+ownerWhere+` AND operation_type=$4 AND target_id=$5 AND idempotency_key=$6`, args(s, q.OperationType, q.TargetID, q.IdempotencyKey)...).Scan(&raw, &fingerprint)
	if e != nil {
		return nil, publicationUGCError(e)
	}
	if fingerprint != q.RequestFingerprint {
		return nil, domain.ErrConflict
	}
	return raw, nil
}
func (st *Store) ReadPublicationUGCSubmission(ctx context.Context, s domain.Scope, a domain.PublicationUGCActor, author, id string) (json.RawMessage, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return nil, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_content.read_publication_ugc_submission($1,$2,$3,$4,$5,$6,$7,$8)`, args(s, a.SessionEpoch, a.AuthorizationVersion, a.SubjectExpiresAt, author, id)...).Scan(&raw)
	return raw, publicationUGCError(e)
}
func (st *Store) ReadPublicationUGC(ctx context.Context, s domain.Scope, a domain.PublicationUGCActor, author, id, h string) (json.RawMessage, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return nil, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_content.read_publication_ugc($1,$2,$3,$4,$5,$6,$7,$8,$9)`, args(s, a.SessionEpoch, a.AuthorizationVersion, a.SubjectExpiresAt, author, id, h)...).Scan(&raw)
	return raw, publicationUGCError(e)
}
