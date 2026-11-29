package postgres

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func (r *Repository) InitializeStoryGovernance(ctx context.Context, s domain.Scope) error {
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.governance_controls(tenant_id,principal_id,region,instance_id,branch_id,learning_enabled,read_ready,generation_ready,journal_digest) VALUES($1,$2,$3,$4,$5,true,true,true,'sha256:'||repeat('0',64)) ON CONFLICT DO NOTHING", args(s)...)
	return storageError(err)
}
