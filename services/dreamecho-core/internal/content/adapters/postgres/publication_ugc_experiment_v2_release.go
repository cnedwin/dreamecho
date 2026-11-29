package postgres

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"encoding/json"
)

func (st *Store) ChangeApprovedWorldReleaseV2(ctx context.Context, s domain.Scope, c domain.ApprovedWorldReleaseCommandV2) (json.RawMessage, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return nil, e
	}
	raw, e := json.Marshal(map[string]any{"operationId": c.OperationID, "idempotencyKey": c.IdempotencyKey, "requestFingerprint": c.RequestFingerprint, "sessionEpoch": c.Actor.SessionEpoch, "authorizationVersion": c.Actor.AuthorizationVersion, "subjectExpiresAt": c.Actor.SubjectExpiresAt, "request": c.RequestJSON})
	if e != nil {
		return nil, e
	}
	var out json.RawMessage
	e = tx.QueryRow(ctx, `SELECT dreamecho_content.change_approved_world_release_v2($1,$2,$3,$4::jsonb)`, args(s, string(raw))...).Scan(&out)
	return out, publicationUGCError(e)
}
func (st *Store) ReadApprovedWorldReleaseOriginalV2(ctx context.Context, s domain.Scope, pub, key, fp string) (json.RawMessage, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return nil, e
	}
	var out json.RawMessage
	var actual string
	e = tx.QueryRow(ctx, `SELECT receipt_json,request_fingerprint FROM dreamecho_content.approved_world_release_commands_v2 WHERE `+ownerWhere+` AND publication_id=$4 AND idempotency_key=$5`, args(s, pub, key)...).Scan(&out, &actual)
	if e != nil {
		return nil, publicationUGCError(e)
	}
	if actual != fp {
		return nil, domain.ErrConflict
	}
	return out, nil
}
func (st *Store) ReadApprovedWorldReleaseStateV2(ctx context.Context, s domain.Scope, pub string) (json.RawMessage, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return nil, e
	}
	var out json.RawMessage
	e = tx.QueryRow(ctx, `SELECT dreamecho_content.read_approved_world_release_state_v2($1,$2,$3,$4)`, args(s, pub)...).Scan(&out)
	return out, publicationUGCError(e)
}
