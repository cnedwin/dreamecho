package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func (s *Store) RegisterTerminal(ctx context.Context, scope domain.Scope, m domain.TerminalMetadata) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.terminal_artifacts(`+columns+`,kind,receipt_id,abort_decision_id,plan_id,delivery_id,result_source_id,event_id,source_manifest_hash,occurred_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,nullif($9,''),nullif($10,''),nullif($11,''),nullif($12,''),nullif($13,''),nullif($14,''),nullif($15,''),$16)`, args(scope, m.Identity.TurnID, m.Identity.RunID, m.Kind, m.ReceiptID, m.AbortDecisionID, m.PlanID, m.DeliveryID, m.ResultSourceID, m.EventID, m.SourceManifestHash, m.OccurredAt)...)
	return e
}
func (s *Store) TerminalMetadata(ctx context.Context, scope domain.Scope, id domain.Identity) (domain.TerminalMetadata, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.TerminalMetadata{}, e
	}
	m := domain.TerminalMetadata{Identity: id}
	e = tx.QueryRow(ctx, `SELECT kind,coalesce(receipt_id,''),coalesce(abort_decision_id,''),coalesce(plan_id,''),coalesce(delivery_id,''),coalesce(result_source_id,''),coalesce(event_id,''),coalesce(source_manifest_hash,''),occurred_at FROM dreamecho_operations.terminal_artifacts WHERE `+identityWhere, args(scope, id.TurnID, id.RunID)...).Scan(&m.Kind, &m.ReceiptID, &m.AbortDecisionID, &m.PlanID, &m.DeliveryID, &m.ResultSourceID, &m.EventID, &m.SourceManifestHash, &m.OccurredAt)
	return m, missing(e)
}
