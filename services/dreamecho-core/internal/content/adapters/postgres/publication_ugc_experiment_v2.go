package postgres

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
)

// Internal entry installer only. No public request/response marshals these
// behavior bodies, and the Content rows have an independent approved V2 grant.
func (st *Store) ReadApprovedExperimentBehaviorsV2(ctx context.Context, s domain.Scope, i, b, grant string) ([]domain.ApprovedExperimentBehaviorV2, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT character_id,behavior_json,behavior_hash FROM dreamecho_content.approved_experiment_behaviors_v2 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND grant_id=$4 AND dreamecho_content.approved_experiment_installer_v2($1,$2,$3,$4) AND dreamecho_operations.object_matches($5,$6) AND behavior_json IS NOT NULL ORDER BY character_id LIMIT 11`, s.TenantID, s.PrincipalID, s.Region, grant, i, b)
	if e != nil {
		return nil, publicationUGCError(e)
	}
	defer rows.Close()
	out := []domain.ApprovedExperimentBehaviorV2{}
	for rows.Next() {
		var v domain.ApprovedExperimentBehaviorV2
		if e = rows.Scan(&v.CharacterID, &v.BehaviorJSON, &v.BehaviorHash); e != nil {
			return nil, e
		}
		if domain.WorldSourceRawHash(string(v.BehaviorJSON)) != v.BehaviorHash {
			return nil, domain.ErrInvalid
		}
		out = append(out, v)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if (len(out) != 0 && len(out) < 2) || len(out) > 10 {
		return nil, domain.ErrInvalid
	}
	return out, nil
}
