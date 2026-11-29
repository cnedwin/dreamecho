package postgres

import (
	"context"
	"dreamecho.local/core/internal/interaction/ports"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) FindByClientMessage(ctx context.Context, s ports.Scope, id, fingerprint string) (*ports.Accepted, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	a, e := scanAccepted(tx.QueryRow(ctx, admitted+" AND t.operation_type='TURN' AND t.client_message_id=$6", args(s, id)...))
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, storage(e)
	}
	if a.Identity.InputFingerprint != fingerprint {
		return nil, ports.ErrOriginConflict
	}
	return &a, nil
}
