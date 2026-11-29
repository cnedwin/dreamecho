// Package postgres persists only the world module's approved facts. Every method
// uses the already scoped transaction supplied by the Core unit of work.
package postgres

import (
	"context"
	"errors"

	"dreamecho.local/core/internal/world/domain"
	"dreamecho.local/core/internal/world/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Repository struct{}

func NewRepository() *Repository { return &Repository{} }

var _ ports.Repository = (*Repository)(nil)

const scopeWhere = "tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5"

func scopeArgs(s ports.Scope) []any {
	return []any{s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID}
}
func args(s ports.Scope, extra ...any) []any { return append(scopeArgs(s), extra...) }
func storageError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.ErrNotFound
	}
	var sqlerr *pgconn.PgError
	if errors.As(err, &sqlerr) && sqlerr.Code == "23505" {
		return ports.ErrConflict
	}
	return err
}
func (r *Repository) LockBranch(ctx context.Context, s ports.Scope) (ports.BranchSnapshot, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return ports.BranchSnapshot{}, err
	}
	var b ports.BranchSnapshot
	err = tx.QueryRow(ctx, "SELECT revision,coalesce(active_turn_id,'') FROM dreamecho_world.branches WHERE "+scopeWhere+" FOR UPDATE", scopeArgs(s)...).Scan(&b.Revision, &b.ActiveTurnID)
	return b, storageError(err)
}
func (r *Repository) SetActiveTurn(ctx context.Context, s ports.Scope, revision uint64, expected, next string) error {
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, "UPDATE dreamecho_world.branches SET active_turn_id=nullif($8,'') WHERE "+scopeWhere+" AND revision=$6 AND active_turn_id IS NOT DISTINCT FROM nullif($7,'')::dreamecho_identity.opaque_id", args(s, revision, expected, next)...)
	if err != nil {
		return storageError(err)
	}
	if tag.RowsAffected() != 1 {
		return ports.ErrConflict
	}
	return nil
}
func (r *Repository) Read(ctx context.Context, s ports.Scope) (domain.WorldState, []domain.RelationshipRule, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.WorldState{}, nil, err
	}
	var w domain.WorldState
	err = tx.QueryRow(ctx, "SELECT b.revision,s.scene_id FROM dreamecho_world.branches b JOIN dreamecho_world.runtime_scenes s USING(tenant_id,principal_id,region,instance_id,branch_id) WHERE b."+"tenant_id=$1 AND b.principal_id=$2 AND b.region=$3 AND b.instance_id=$4 AND b.branch_id=$5", scopeArgs(s)...).Scan(&w.Revision, &w.SceneID)
	if err != nil {
		return domain.WorldState{}, nil, storageError(err)
	}
	rows, err := tx.Query(ctx, "SELECT character_id FROM dreamecho_world.runtime_characters WHERE "+scopeWhere+" AND present ORDER BY character_id", scopeArgs(s)...)
	if err != nil {
		return domain.WorldState{}, nil, err
	}
	for rows.Next() {
		var c string
		if err = rows.Scan(&c); err != nil {
			rows.Close()
			return domain.WorldState{}, nil, err
		}
		w.PresentCharacterIDs = append(w.PresentCharacterIDs, c)
	}
	if err = rows.Err(); err != nil {
		return domain.WorldState{}, nil, err
	}
	rows, err = tx.Query(ctx, "SELECT item_id,quantity FROM dreamecho_world.runtime_inventory WHERE "+scopeWhere+" ORDER BY item_id", scopeArgs(s)...)
	if err != nil {
		return domain.WorldState{}, nil, err
	}
	for rows.Next() {
		var i domain.InventoryItem
		if err = rows.Scan(&i.ItemID, &i.Quantity); err != nil {
			rows.Close()
			return domain.WorldState{}, nil, err
		}
		w.Inventory = append(w.Inventory, i)
	}
	if err = rows.Err(); err != nil {
		return domain.WorldState{}, nil, err
	}
	rows, err = tx.Query(ctx, "SELECT decision_id,resolved FROM dreamecho_world.runtime_decisions WHERE "+scopeWhere+" ORDER BY decision_id", scopeArgs(s)...)
	if err != nil {
		return domain.WorldState{}, nil, err
	}
	decisions := map[string]int{}
	for rows.Next() {
		var d domain.DecisionPoint
		if err = rows.Scan(&d.ID, &d.Resolved); err != nil {
			rows.Close()
			return domain.WorldState{}, nil, err
		}
		decisions[d.ID] = len(w.Decisions)
		w.Decisions = append(w.Decisions, d)
	}
	if err = rows.Err(); err != nil {
		return domain.WorldState{}, nil, err
	}
	rows, err = tx.Query(ctx, "SELECT decision_id,option_id,available,coalesce(required_item_id,'') FROM dreamecho_world.runtime_options WHERE "+scopeWhere+" ORDER BY decision_id,option_id", scopeArgs(s)...)
	if err != nil {
		return domain.WorldState{}, nil, err
	}
	for rows.Next() {
		var d string
		var o domain.ChoiceOption
		if err = rows.Scan(&d, &o.ID, &o.Available, &o.RequiredItemID); err != nil {
			rows.Close()
			return domain.WorldState{}, nil, err
		}
		n, ok := decisions[d]
		if !ok {
			rows.Close()
			return domain.WorldState{}, nil, domain.ErrInvalid
		}
		w.Decisions[n].Options = append(w.Decisions[n].Options, o)
	}
	if err = rows.Err(); err != nil {
		return domain.WorldState{}, nil, err
	}
	rows, err = tx.Query(ctx, "SELECT hotspot_id,scene_id,visible FROM dreamecho_world.runtime_hotspots WHERE "+scopeWhere+" ORDER BY hotspot_id", scopeArgs(s)...)
	if err != nil {
		return domain.WorldState{}, nil, err
	}
	for rows.Next() {
		var h domain.Hotspot
		if err = rows.Scan(&h.ID, &h.SceneID, &h.Visible); err != nil {
			rows.Close()
			return domain.WorldState{}, nil, err
		}
		w.Hotspots = append(w.Hotspots, h)
	}
	if err = rows.Err(); err != nil {
		return domain.WorldState{}, nil, err
	}
	rows, err = tx.Query(ctx, "SELECT character_id,metric,value,revision FROM dreamecho_world.runtime_relationship_metrics WHERE "+scopeWhere+" ORDER BY character_id,metric", scopeArgs(s)...)
	if err != nil {
		return domain.WorldState{}, nil, err
	}
	for rows.Next() {
		var state domain.RelationshipState
		if err = rows.Scan(&state.CharacterID, &state.Metric, &state.Value, &state.Revision); err != nil {
			rows.Close()
			return domain.WorldState{}, nil, err
		}
		w.Relationships = append(w.Relationships, state)
	}
	if err = rows.Err(); err != nil {
		return domain.WorldState{}, nil, err
	}
	rows, err = tx.Query(ctx, "SELECT rule_id,trigger_kind,coalesce(trigger_option_id,trigger_item_id,trigger_hotspot_id),character_id,metric,delta,minimum,maximum FROM dreamecho_world.runtime_rules WHERE "+scopeWhere+" ORDER BY rule_ordinal", scopeArgs(s)...)
	if err != nil {
		return domain.WorldState{}, nil, err
	}
	rules := make([]domain.RelationshipRule, 0)
	for rows.Next() {
		var rule domain.RelationshipRule
		if err = rows.Scan(&rule.RuleID, &rule.Trigger, &rule.TriggerObjectID, &rule.CharacterID, &rule.Metric, &rule.Delta, &rule.Minimum, &rule.Maximum); err != nil {
			rows.Close()
			return domain.WorldState{}, nil, err
		}
		rules = append(rules, rule)
	}
	if err = rows.Err(); err != nil {
		return domain.WorldState{}, nil, err
	}
	if err = r.readStoryStateV5(ctx, s, &w); err != nil {
		return domain.WorldState{}, nil, err
	}
	if len(w.SceneCatalog) == 0 {
		if err = r.readPublicSceneState(ctx, s, &w); err != nil {
			return domain.WorldState{}, nil, err
		}
	}
	return w, rules, nil
}
func (r *Repository) Setup(ctx context.Context, s ports.Scope, w domain.WorldState, rules []domain.RelationshipRule) error {
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	b, err := r.LockBranch(ctx, s)
	if err != nil {
		return err
	}
	if b.Revision != 0 || b.ActiveTurnID != "" {
		return ports.ErrConflict
	}
	if _, err = tx.Exec(ctx, "INSERT INTO dreamecho_world.runtime_scenes(tenant_id,principal_id,region,instance_id,branch_id,scene_id) VALUES($1,$2,$3,$4,$5,$6)", args(s, w.SceneID)...); err != nil {
		return storageError(err)
	}
	for _, c := range w.PresentCharacterIDs {
		if _, err = tx.Exec(ctx, "INSERT INTO dreamecho_world.runtime_characters(tenant_id,principal_id,region,instance_id,branch_id,character_id,present) VALUES($1,$2,$3,$4,$5,$6,true)", args(s, c)...); err != nil {
			return storageError(err)
		}
	}
	for _, i := range w.Inventory {
		if _, err = tx.Exec(ctx, "INSERT INTO dreamecho_world.runtime_inventory(tenant_id,principal_id,region,instance_id,branch_id,item_id,quantity) VALUES($1,$2,$3,$4,$5,$6,$7)", args(s, i.ItemID, i.Quantity)...); err != nil {
			return storageError(err)
		}
	}
	for _, d := range w.Decisions {
		if _, err = tx.Exec(ctx, "INSERT INTO dreamecho_world.runtime_decisions(tenant_id,principal_id,region,instance_id,branch_id,decision_id,resolved) VALUES($1,$2,$3,$4,$5,$6,$7)", args(s, d.ID, d.Resolved)...); err != nil {
			return storageError(err)
		}
		for _, o := range d.Options {
			if _, err = tx.Exec(ctx, "INSERT INTO dreamecho_world.runtime_options(tenant_id,principal_id,region,instance_id,branch_id,option_id,decision_id,available,required_item_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,nullif($9,''))", args(s, o.ID, d.ID, o.Available, o.RequiredItemID)...); err != nil {
				return storageError(err)
			}
		}
	}
	for _, h := range w.Hotspots {
		if _, err = tx.Exec(ctx, "INSERT INTO dreamecho_world.runtime_hotspots(tenant_id,principal_id,region,instance_id,branch_id,hotspot_id,scene_id,visible) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", args(s, h.ID, h.SceneID, h.Visible)...); err != nil {
			return storageError(err)
		}
	}
	for _, state := range w.Relationships {
		if _, err = tx.Exec(ctx, "INSERT INTO dreamecho_world.runtime_relationship_metrics(tenant_id,principal_id,region,instance_id,branch_id,character_id,metric,value,revision) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", args(s, state.CharacterID, state.Metric, state.Value, state.Revision)...); err != nil {
			return storageError(err)
		}
	}
	for ordinal, rule := range rules {
		option, item, hotspot := "", "", ""
		switch rule.Trigger {
		case domain.ActionChose:
			option = rule.TriggerObjectID
		case domain.ActionUsedItem:
			item = rule.TriggerObjectID
		case domain.ActionObserved:
			hotspot = rule.TriggerObjectID
		}
		if _, err = tx.Exec(ctx, "INSERT INTO dreamecho_world.runtime_rules(tenant_id,principal_id,region,instance_id,branch_id,rule_id,trigger_kind,trigger_option_id,trigger_item_id,trigger_hotspot_id,character_id,metric,delta,minimum,maximum,rule_ordinal) VALUES($1,$2,$3,$4,$5,$6,$7,nullif($8,''),nullif($9,''),nullif($10,''),$11,$12,$13,$14,$15,$16)", args(s, rule.RuleID, rule.Trigger, option, item, hotspot, rule.CharacterID, rule.Metric, rule.Delta, rule.Minimum, rule.Maximum, ordinal)...); err != nil {
			return storageError(err)
		}
	}
	return nil
}
func (r *Repository) Commit(ctx context.Context, s ports.Scope, c ports.CommitRecord) error {
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	if c.ExpectedRevision >= domain.MaxSafeCounter || c.Result.State.Revision != c.ExpectedRevision+1 || len(c.Result.Actions) != 1 {
		return domain.ErrInvalid
	}
	tag, err := tx.Exec(ctx, "UPDATE dreamecho_world.branches SET revision=$7,active_turn_id=NULL WHERE "+scopeWhere+" AND revision=$6 AND active_turn_id=$8", args(s, c.ExpectedRevision, c.Result.State.Revision, c.TurnID)...)
	if err != nil {
		return storageError(err)
	}
	if tag.RowsAffected() != 1 {
		return ports.ErrConflict
	}
	if len(c.Result.State.SceneCatalog) > 0 {
		if err = r.commitStoryStateV5(ctx, s, c); err != nil {
			return err
		}
	} else if len(c.Result.State.SceneTransitions) > 0 {
		if err = r.commitPublicSceneState(ctx, s, c); err != nil {
			return err
		}
	}
	// Discovery is a world-owned projection of this same root branch commit.
	// Internal branches predating HTTP admission have no catalog row to update.
	if _, err = tx.Exec(ctx, "UPDATE dreamecho_world.instance_catalog SET current_revision=$6,updated_at=greatest(updated_at,clock_timestamp()) WHERE "+scopeWhere, args(s, c.Result.State.Revision)...); err != nil {
		return storageError(err)
	}
	if _, err = tx.Exec(ctx, "INSERT INTO dreamecho_world.events(tenant_id,principal_id,region,instance_id,branch_id,event_id,event_sequence,event_kind,turn_id,run_id,world_revision) VALUES($1,$2,$3,$4,$5,$6,$7,'TURN_COMMITTED',$8,$9,$7)", args(s, c.EventID, c.Result.State.Revision, c.TurnID, c.RunID)...); err != nil {
		return storageError(err)
	}
	a := c.Result.Actions[0]
	if _, err = tx.Exec(ctx, "INSERT INTO dreamecho_world.event_actions(tenant_id,principal_id,region,instance_id,branch_id,event_id,action_kind,object_id,character_id) VALUES($1,$2,$3,$4,$5,$6,$7,nullif($8,''),nullif($9,''))", args(s, c.EventID, a.Kind, a.ObjectID, a.CharacterID)...); err != nil {
		return storageError(err)
	}
	for _, i := range c.Result.State.Inventory {
		tag, err = tx.Exec(ctx, "UPDATE dreamecho_world.runtime_inventory SET quantity=$7 WHERE "+scopeWhere+" AND item_id=$6", args(s, i.ItemID, i.Quantity)...)
		if err != nil {
			return storageError(err)
		}
		if tag.RowsAffected() != 1 {
			return ports.ErrConflict
		}
	}
	for _, d := range c.Result.State.Decisions {
		tag, err = tx.Exec(ctx, "UPDATE dreamecho_world.runtime_decisions SET resolved=$7 WHERE "+scopeWhere+" AND decision_id=$6", args(s, d.ID, d.Resolved)...)
		if err != nil {
			return storageError(err)
		}
		if tag.RowsAffected() != 1 {
			return ports.ErrConflict
		}
	}
	changed := map[string]bool{}
	for _, change := range c.Result.RelationshipChanges {
		changed[change.CharacterID+":"+string(change.Metric)] = true
	}
	for _, state := range c.Result.State.Relationships {
		if !changed[state.CharacterID+":"+string(state.Metric)] {
			continue
		}
		if _, err = tx.Exec(ctx, "INSERT INTO dreamecho_world.runtime_relationship_metrics(tenant_id,principal_id,region,instance_id,branch_id,character_id,metric,value,revision,rule_event_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT(tenant_id,principal_id,region,instance_id,branch_id,character_id,metric) DO UPDATE SET value=excluded.value,revision=excluded.revision,rule_event_id=excluded.rule_event_id", args(s, state.CharacterID, state.Metric, state.Value, state.Revision, c.EventID)...); err != nil {
			return storageError(err)
		}
	}
	for _, change := range c.Result.RelationshipChanges {
		if _, err = tx.Exec(ctx, "INSERT INTO dreamecho_world.relationship_effects(tenant_id,principal_id,region,instance_id,branch_id,event_id,rule_id,character_id,metric,before_value,after_value,delta,metric_revision) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)", args(s, c.EventID, change.RuleID, change.CharacterID, change.Metric, change.Before, change.After, change.Delta, change.Revision)...); err != nil {
			return storageError(err)
		}
	}
	return nil
}
func (r *Repository) CreateInstance(ctx context.Context, s ports.Scope, version string, state domain.WorldState, rules []domain.RelationshipRule) error {
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO dreamecho_world.instances(tenant_id,principal_id,region,instance_id,world_version_id) VALUES($1,$2,$3,$4,nullif($5,''))", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, version); err != nil {
		return storageError(err)
	}
	if _, err = tx.Exec(ctx, "INSERT INTO dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id) VALUES($1,$2,$3,$4,$5)", scopeArgs(s)...); err != nil {
		return storageError(err)
	}
	return r.Setup(ctx, s, state, rules)
}
