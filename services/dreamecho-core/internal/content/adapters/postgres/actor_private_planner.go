package postgres

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"encoding/json"
)

func (st *Store) SaveActorPrivateConfiguration(ctx context.Context, s domain.Scope, c domain.ActorPrivateConfigurationCommand) (json.RawMessage, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return nil, e
	}
	raw, e := json.Marshal(map[string]any{"operationId": c.OperationID, "idempotencyKey": c.IdempotencyKey, "requestFingerprint": c.RequestFingerprint, "sessionEpoch": c.Actor.SessionEpoch, "authorizationVersion": c.Actor.AuthorizationVersion, "subjectExpiresAt": c.Actor.SubjectExpiresAt, "request": c.RequestJSON})
	if e != nil {
		return nil, e
	}
	var out json.RawMessage
	e = tx.QueryRow(ctx, `SELECT dreamecho_content.save_actor_private_configuration_v1($1,$2,$3,$4::jsonb)`, args(s, raw)...).Scan(&out)
	return out, publicationUGCError(e)
}
func (st *Store) ReadActorPrivateConfiguration(ctx context.Context, s domain.Scope, release, actor string) (json.RawMessage, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return nil, e
	}
	var out json.RawMessage
	e = tx.QueryRow(ctx, `SELECT configuration_json FROM dreamecho_content.actor_private_release_policies_v1 WHERE `+ownerWhere+` AND release_hash=$4 AND character_id=$5`, args(s, release, actor)...).Scan(&out)
	return out, publicationUGCError(e)
}
func (st *Store) ReadActorPrivateConfigurationOriginal(ctx context.Context, s domain.Scope, key, fp string) (json.RawMessage, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return nil, e
	}
	var out json.RawMessage
	var actual string
	e = tx.QueryRow(ctx, `SELECT receipt_json,request_fingerprint FROM dreamecho_content.actor_private_configuration_commands_v1 WHERE `+ownerWhere+` AND idempotency_key=$4`, args(s, key)...).Scan(&out, &actual)
	if e != nil {
		return nil, publicationUGCError(e)
	}
	if actual != fp {
		return nil, domain.ErrConflict
	}
	return out, nil
}
