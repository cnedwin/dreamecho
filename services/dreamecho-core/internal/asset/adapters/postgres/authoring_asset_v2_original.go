package postgres

import (
	"context"
	"dreamecho.local/core/internal/asset/domain"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
)

func authoringMutationBody(value any, original json.RawMessage) []byte {
	if len(original) > 0 {
		return original
	}
	return raw(value)
}
func (r *Repository) authoringMutation(ctx context.Context, s domain.Owner, kind, key string, body []byte, write func() error) error {
	if e := lock(ctx, s, "authoring-mutation:"+kind+":"+key); e != nil {
		return e
	}
	fp := hash(map[string]any{"kind": "dreamecho.asset.authoring.mutation.v2", "mutationKind": kind, "originalKey": key, "request": json.RawMessage(body)})
	if fp == "" {
		return domain.ErrInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var actual string
	e = tx.QueryRow(ctx, `SELECT request_fingerprint FROM dreamecho_asset.authoring_mutation_commands WHERE `+own+` AND mutation_kind=$4 AND original_key=$5`, args(s, kind, key)...).Scan(&actual)
	if e == nil {
		if actual != fp {
			return domain.ErrConflict
		}
		return nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if e = write(); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.authoring_mutation_commands(tenant_id,principal_id,region,mutation_kind,original_key,request_fingerprint,request_json)VALUES($1,$2,$3,$4,$5,$6,$7::jsonb)`, args(s, kind, key, fp, body)...)
	return storage(e)
}
func (r *Repository) BindAuthoringAsset(ctx context.Context, s domain.Owner, b domain.AuthoringBinding) error {
	return r.authoringMutation(ctx, s, "binding", b.BindingID, authoringMutationBody(b, b.OriginalJSON), func() error { return r.bindAuthoringAsset(ctx, s, b) })
}
func (r *Repository) ShareAuthoringAsset(ctx context.Context, s domain.Owner, q domain.AuthoringShare) error {
	return r.authoringMutation(ctx, s, "share", q.BindingID+":"+q.GrantID, authoringMutationBody(q, q.OriginalJSON), func() error { return r.shareAuthoringAsset(ctx, s, q) })
}
func (r *Repository) SubmitAuthoringReview(ctx context.Context, s domain.Owner, t domain.AuthoringReviewTicket, epoch, auth uint64) error {
	return r.authoringMutation(ctx, s, "review_ticket", t.TicketID, authoringMutationBody(t, t.OriginalJSON), func() error { return r.submitAuthoringReview(ctx, s, t, epoch, auth) })
}
func (r *Repository) DecideAuthoringReview(ctx context.Context, s domain.Owner, d domain.AuthoringReview, epoch, auth uint64) error {
	return r.authoringMutation(ctx, s, "review_decision", d.TicketID+":"+d.Decision, authoringMutationBody(d, d.OriginalJSON), func() error { return r.decideAuthoringReview(ctx, s, d, epoch, auth) })
}
func (r *Repository) InspectAuthoringMutation(ctx context.Context, s domain.Owner, q domain.AuthoringMutationQuery) (domain.AuthoringMutationOriginal, error) {
	if e := lock(ctx, s, "authoring-mutation:"+q.MutationKind+":"+q.OriginalKey); e != nil {
		return domain.AuthoringMutationOriginal{}, e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.AuthoringMutationOriginal{}, e
	}
	out := domain.AuthoringMutationOriginal{MutationKind: q.MutationKind, OriginalKey: q.OriginalKey}
	e = tx.QueryRow(ctx, `SELECT request_fingerprint,created_at FROM dreamecho_asset.authoring_mutation_commands WHERE `+own+` AND mutation_kind=$4 AND original_key=$5`, args(s, q.MutationKind, q.OriginalKey)...).Scan(&out.Fingerprint, &out.CreatedAt)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if out.Fingerprint != q.Fingerprint {
		return out, domain.ErrConflict
	}
	out.Located = true
	return out, nil
}
