package postgres

import (
	"context"
	"dreamecho.local/core/internal/world/domain"
	"dreamecho.local/core/internal/world/ports"
	platform "dreamecho.local/core/platform/postgres"
)

var _ ports.PrivatePlaytestChoiceRepository = (*Repository)(nil)

func (r *Repository) ReadPrivatePlaytestChoiceBindings(ctx context.Context, s ports.Scope) ([]domain.PrivatePlaytestChoiceBinding, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	var installed bool
	if e = tx.QueryRow(ctx, `SELECT to_regclass('dreamecho_world.story_decision_scenes')IS NOT NULL`).Scan(&installed); e != nil {
		return nil, e
	}
	if installed {
		var v5 bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_world.story_scene_catalog WHERE `+scopeWhere+`)`, scopeArgs(s)...).Scan(&v5); e != nil {
			return nil, e
		}
		if v5 {
			rows, e := tx.Query(ctx, `SELECT decision_id,scene_id FROM dreamecho_world.story_decision_scenes WHERE `+scopeWhere+` ORDER BY decision_id LIMIT 51`, scopeArgs(s)...)
			if e != nil {
				return nil, storageError(e)
			}
			defer rows.Close()
			result := []domain.PrivatePlaytestChoiceBinding{}
			for rows.Next() {
				var b domain.PrivatePlaytestChoiceBinding
				if e = rows.Scan(&b.DecisionPointID, &b.SceneID); e != nil {
					return nil, e
				}
				result = append(result, b)
			}
			if len(result) > 50 {
				return nil, domain.ErrInvalid
			}
			return result, rows.Err()
		}
	}
	rows, e := tx.Query(ctx, `SELECT decision_id,scene_id FROM dreamecho_world.private_playtest_choice_bindings WHERE `+scopeWhere+` UNION SELECT DISTINCT decision_id,from_scene_id FROM dreamecho_world.private_scene_transition_rules WHERE `+scopeWhere+` ORDER BY decision_id LIMIT 2`, scopeArgs(s)...)
	if e != nil {
		return nil, storageError(e)
	}
	defer rows.Close()
	got := make([]domain.PrivatePlaytestChoiceBinding, 0, 1)
	for rows.Next() {
		var b domain.PrivatePlaytestChoiceBinding
		if e = rows.Scan(&b.DecisionPointID, &b.SceneID); e != nil {
			return nil, storageError(e)
		}
		got = append(got, b)
	}
	if e = rows.Err(); e != nil {
		return nil, storageError(e)
	}
	if len(got) > 1 {
		return nil, domain.ErrInvalid
	}
	return got, nil
}
