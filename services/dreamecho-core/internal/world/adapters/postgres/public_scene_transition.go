package postgres

import (
	"context"
	"dreamecho.local/core/internal/world/domain"
	"dreamecho.local/core/internal/world/ports"
	platform "dreamecho.local/core/platform/postgres"
)

func (r *Repository) setupPublicSceneState(ctx context.Context, s ports.Scope, w domain.WorldState) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	first := w.SceneTransitions[0]
	for _, id := range []string{first.FromSceneID, first.ToSceneID} {
		if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.public_scene_catalog(tenant_id,principal_id,region,instance_id,branch_id,scene_id)VALUES($1,$2,$3,$4,$5,$6)`, args(s, id)...); e != nil {
			return storageError(e)
		}
	}
	for n, r := range w.SceneTransitions {
		if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.private_scene_transition_rules(tenant_id,principal_id,region,instance_id,branch_id,option_id,decision_id,from_scene_id,to_scene_id,option_ordinal)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, args(s, r.OptionID, r.DecisionPointID, r.FromSceneID, r.ToSceneID, n)...); e != nil {
			return storageError(e)
		}
	}
	_, e = tx.Exec(ctx, `UPDATE dreamecho_world.runtime_scenes SET last_presentation_scene_id=$6 WHERE `+scopeWhere, args(s, w.PresentationSceneID)...)
	return storageError(e)
}
func (r *Repository) readPublicSceneState(ctx context.Context, s ports.Scope, w *domain.WorldState) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	rows, e := tx.Query(ctx, `SELECT decision_id,option_id,from_scene_id,to_scene_id FROM dreamecho_world.private_scene_transition_rules WHERE `+scopeWhere+` ORDER BY option_ordinal`, scopeArgs(s)...)
	if e != nil {
		return storageError(e)
	}
	for rows.Next() {
		var r domain.SceneTransitionRule
		if e = rows.Scan(&r.DecisionPointID, &r.OptionID, &r.FromSceneID, &r.ToSceneID); e != nil {
			rows.Close()
			return e
		}
		w.SceneTransitions = append(w.SceneTransitions, r)
	}
	rows.Close()
	if rows.Err() != nil {
		return rows.Err()
	}
	if len(w.SceneTransitions) == 0 {
		return nil
	}
	return tx.QueryRow(ctx, `SELECT last_presentation_scene_id FROM dreamecho_world.runtime_scenes WHERE `+scopeWhere, scopeArgs(s)...).Scan(&w.PresentationSceneID)
}
func (r *Repository) commitPublicSceneState(ctx context.Context, s ports.Scope, c ports.CommitRecord) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	tag, e := tx.Exec(ctx, `UPDATE dreamecho_world.runtime_scenes SET scene_id=$6,last_presentation_scene_id=$7 WHERE `+scopeWhere, args(s, c.Result.State.SceneID, c.Result.State.PresentationSceneID)...)
	if e != nil {
		return storageError(e)
	}
	if tag.RowsAffected() != 1 {
		return ports.ErrConflict
	}
	if t := c.Result.SceneTransition; t != nil {
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.public_scene_transitions(tenant_id,principal_id,region,instance_id,branch_id,event_id,option_id,from_scene_id,to_scene_id)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, args(s, c.EventID, t.OptionID, t.FromSceneID, t.ToSceneID)...)
	}
	return storageError(e)
}
