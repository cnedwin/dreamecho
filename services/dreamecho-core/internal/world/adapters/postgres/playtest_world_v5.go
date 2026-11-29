package postgres

import (
	"context"
	"dreamecho.local/core/internal/world/domain"
	"dreamecho.local/core/internal/world/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"sort"
)

const storyPolicyV5 = "dreamecho.private_playtest.public_projection.v5"

type storyChoiceV5 struct {
	SchemaVersion, DecisionPointID string
	Options                        []struct{ OptionID string }
}
type storyConsequenceV5 struct {
	SchemaVersion, DecisionPointID, CharacterID, Metric string
	InitialValue, Minimum, Maximum                      int64
	OptionEffects                                       []struct {
		OptionID string
		Delta    int64
	}
}
type storyTransitionV5 struct {
	SchemaVersion, DecisionPointID string
	OptionTargets                  []struct{ OptionID, TargetSceneID string }
}
type storySceneV5 struct {
	SceneID                    string
	CharacterIDs               []string
	AuthoredChoices            []storyChoiceV5
	AuthoredChoiceConsequences []storyConsequenceV5
	AuthoredSceneTransitions   []storyTransitionV5
}
type storyProjectionV5 struct {
	WorldStory struct {
		Gameplay *struct {
			Items []struct {
				ItemID          string
				InitialQuantity uint64
			}
			Hotspots []struct {
				HotspotID, SceneID string
				Visible            bool
			}
			RelationshipRules []struct {
				RuleID, Trigger, ObjectID, CharacterID, Metric string
				Delta, Minimum, Maximum, InitialValue          int64
			}
		}
	}
	SchemaVersion, CompilerPolicy string
	Scene                         storySceneV5
	Scenes                        []storySceneV5
	Characters                    []struct{ CharacterID string }
}

func prepareStoryStateV5(raw []byte, projectionHash string) (domain.WorldState, []domain.RelationshipRule, []string, error) {
	return prepareBoundStoryState(raw, projectionHash, "5", storyPolicyV5)
}

// Deterministic public shape compiler. Callers retain their own versioned Content authority.
func prepareBoundStoryState(raw []byte, projectionHash, schemaVersion, compilerPolicy string) (domain.WorldState, []domain.RelationshipRule, []string, error) {
	var p storyProjectionV5
	var state domain.WorldState
	if json.Unmarshal(raw, &p) != nil || p.SchemaVersion != schemaVersion || p.CompilerPolicy != compilerPolicy || len(p.Characters) < 2 || len(p.Characters) > 10 || len(p.Scenes) < 1 || len(p.Scenes) > 50 {
		return state, nil, nil, domain.ErrInvalid
	}
	all := []string{}
	cast := map[string]bool{}
	for _, c := range p.Characters {
		if cast[c.CharacterID] {
			return state, nil, nil, domain.ErrInvalid
		}
		cast[c.CharacterID] = true
		all = append(all, c.CharacterID)
	}
	scenes := map[string]bool{}
	seenDecisions := map[string]bool{}
	seenOptions := map[string]bool{}
	metrics := map[string]bool{}
	rules := []domain.RelationshipRule{}
	state.SceneID = p.Scene.SceneID
	state.PresentationSceneID = p.Scene.SceneID
	for _, s := range p.Scenes {
		if scenes[s.SceneID] || len(s.CharacterIDs) < 1 || len(s.CharacterIDs) > 32 || len(s.AuthoredChoices) > 1 || len(s.AuthoredChoiceConsequences) > 1 || len(s.AuthoredSceneTransitions) > 1 {
			return state, nil, nil, domain.ErrInvalid
		}
		scenes[s.SceneID] = true
		present := map[string]bool{}
		for _, id := range s.CharacterIDs {
			if !cast[id] || present[id] {
				return state, nil, nil, domain.ErrInvalid
			}
			present[id] = true
		}
		ids := append([]string{}, s.CharacterIDs...)
		sort.Strings(ids)
		state.SceneCatalog = append(state.SceneCatalog, domain.StoryScene{SceneID: s.SceneID, CharacterIDs: ids})
		if s.SceneID == state.SceneID {
			state.PresentCharacterIDs = append([]string{}, ids...)
		}
		for _, c := range s.AuthoredChoices {
			if c.SchemaVersion != "1" || seenDecisions[c.DecisionPointID] || len(c.Options) < 2 || len(c.Options) > 4 {
				return state, nil, nil, domain.ErrInvalid
			}
			seenDecisions[c.DecisionPointID] = true
			decision := domain.DecisionPoint{ID: c.DecisionPointID}
			for _, o := range c.Options {
				if seenOptions[o.OptionID] {
					return state, nil, nil, domain.ErrInvalid
				}
				seenOptions[o.OptionID] = true
				decision.Options = append(decision.Options, domain.ChoiceOption{ID: o.OptionID, Available: true})
			}
			state.Decisions = append(state.Decisions, decision)
			state.DecisionScenes = append(state.DecisionScenes, domain.StoryDecisionScene{DecisionPointID: c.DecisionPointID, SceneID: s.SceneID})
		}
		for _, c := range s.AuthoredChoiceConsequences {
			if len(s.AuthoredChoices) != 1 || c.SchemaVersion != "1" || c.DecisionPointID != s.AuthoredChoices[0].DecisionPointID || !present[c.CharacterID] || c.Metric != "trust" || c.InitialValue != 50 || c.Minimum != 0 || c.Maximum != 100 || len(c.OptionEffects) != len(s.AuthoredChoices[0].Options) {
				return state, nil, nil, domain.ErrInvalid
			}
			if !metrics[c.CharacterID+":trust"] {
				state.Relationships = append(state.Relationships, domain.RelationshipState{CharacterID: c.CharacterID, Metric: domain.Trust, Value: 50})
				metrics[c.CharacterID+":trust"] = true
			}
			for i, o := range c.OptionEffects {
				if o.OptionID != s.AuthoredChoices[0].Options[i].OptionID || o.Delta < -10 || o.Delta > 10 {
					return state, nil, nil, domain.ErrInvalid
				}
				id, e := publicChoiceRuleID(projectionHash, o.OptionID)
				if e != nil {
					return state, nil, nil, e
				}
				rules = append(rules, domain.RelationshipRule{RuleID: id, Trigger: domain.ActionChose, TriggerObjectID: o.OptionID, CharacterID: c.CharacterID, Metric: domain.Trust, Delta: o.Delta, Minimum: 0, Maximum: 100})
			}
		}
		for _, t := range s.AuthoredSceneTransitions {
			if len(s.AuthoredChoices) != 1 || t.SchemaVersion != "1" || t.DecisionPointID != s.AuthoredChoices[0].DecisionPointID || len(t.OptionTargets) != len(s.AuthoredChoices[0].Options) {
				return state, nil, nil, domain.ErrInvalid
			}
			for i, o := range t.OptionTargets {
				if o.OptionID != s.AuthoredChoices[0].Options[i].OptionID {
					return state, nil, nil, domain.ErrInvalid
				}
				state.SceneTransitions = append(state.SceneTransitions, domain.SceneTransitionRule{DecisionPointID: t.DecisionPointID, OptionID: o.OptionID, FromSceneID: s.SceneID, ToSceneID: o.TargetSceneID})
			}
		}
	}
	if game := p.WorldStory.Gameplay; game != nil {
		if len(game.Items) > 64 || len(game.Hotspots) > 64 || len(game.RelationshipRules) > 64 {
			return state, nil, nil, domain.ErrInvalid
		}
		for _, item := range game.Items {
			if item.InitialQuantity > 999 {
				return state, nil, nil, domain.ErrInvalid
			}
			state.Inventory = append(state.Inventory, domain.InventoryItem{ItemID: item.ItemID, Quantity: item.InitialQuantity})
		}
		for _, h := range game.Hotspots {
			if !scenes[h.SceneID] {
				return state, nil, nil, domain.ErrInvalid
			}
			state.Hotspots = append(state.Hotspots, domain.Hotspot{ID: h.HotspotID, SceneID: h.SceneID, Visible: h.Visible})
		}
		for _, r := range game.RelationshipRules {
			if !cast[r.CharacterID] || r.InitialValue != 50 || r.Minimum != 0 || r.Maximum != 100 || r.Delta < -10 || r.Delta > 10 {
				return state, nil, nil, domain.ErrInvalid
			}
			metric := domain.RelationshipMetric(r.Metric)
			key := r.CharacterID + ":" + r.Metric
			if !metrics[key] {
				state.Relationships = append(state.Relationships, domain.RelationshipState{CharacterID: r.CharacterID, Metric: metric, Value: 50})
				metrics[key] = true
			}
			var trigger domain.ActionKind
			switch r.Trigger {
			case "choose":
				trigger = domain.ActionChose
			case "use_item":
				trigger = domain.ActionUsedItem
			case "explore":
				trigger = domain.ActionObserved
			default:
				return state, nil, nil, domain.ErrInvalid
			}
			rules = append(rules, domain.RelationshipRule{RuleID: r.RuleID, Trigger: trigger, TriggerObjectID: r.ObjectID, CharacterID: r.CharacterID, Metric: metric, Delta: r.Delta, Minimum: 0, Maximum: 100})
		}
	}

	if !scenes[state.SceneID] || len(state.PresentCharacterIDs) == 0 {
		return state, nil, nil, domain.ErrInvalid
	}
	for _, t := range state.SceneTransitions {
		if !scenes[t.ToSceneID] {
			return state, nil, nil, domain.ErrInvalid
		}
	}
	if _, e := domain.Evaluate(state, domain.SayIntent{Text: "validate actual V5 source setup"}, domain.Proposal{}, rules); e != nil {
		return state, nil, nil, e
	}
	return state, rules, all, nil
}

// Static IDs are source-bound; prose remains in the governed Memory ingress.
func (r *Repository) setupStoryStateV5(ctx context.Context, s ports.Scope, w domain.WorldState, all []string) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	for _, id := range all {
		if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.runtime_characters(tenant_id,principal_id,region,instance_id,branch_id,character_id,present)VALUES($1,$2,$3,$4,$5,$6,false)ON CONFLICT DO NOTHING`, args(s, id)...); e != nil {
			return storageError(e)
		}
	}
	for ordinal, c := range w.SceneCatalog {
		if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.story_scene_catalog(tenant_id,principal_id,region,instance_id,branch_id,scene_id,scene_ordinal,character_ids)VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, args(s, c.SceneID, ordinal, c.CharacterIDs)...); e != nil {
			return storageError(e)
		}
	}
	for _, b := range w.DecisionScenes {
		if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.story_decision_scenes(tenant_id,principal_id,region,instance_id,branch_id,decision_id,scene_id)VALUES($1,$2,$3,$4,$5,$6,$7)`, args(s, b.DecisionPointID, b.SceneID)...); e != nil {
			return storageError(e)
		}
	}
	for ordinal, t := range w.SceneTransitions {
		if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.story_transition_rules(tenant_id,principal_id,region,instance_id,branch_id,decision_id,option_id,from_scene_id,to_scene_id,rule_ordinal)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, args(s, t.DecisionPointID, t.OptionID, t.FromSceneID, t.ToSceneID, ordinal)...); e != nil {
			return storageError(e)
		}
	}
	_, e = tx.Exec(ctx, `UPDATE dreamecho_world.runtime_scenes SET last_presentation_scene_id=$6 WHERE `+scopeWhere, args(s, w.PresentationSceneID)...)
	if e != nil {
		return storageError(e)
	}
	_, e = tx.Exec(ctx, `UPDATE dreamecho_world.runtime_characters SET present=(character_id=ANY($6::text[]))WHERE `+scopeWhere, args(s, w.PresentCharacterIDs)...)
	return storageError(e)
}

func (r *Repository) readStoryStateV5(ctx context.Context, s ports.Scope, w *domain.WorldState) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var installed bool
	if e = tx.QueryRow(ctx, `SELECT to_regclass('dreamecho_world.story_scene_catalog')IS NOT NULL`).Scan(&installed); e != nil || !installed {
		return e
	}
	rows, e := tx.Query(ctx, `SELECT scene_id,character_ids FROM dreamecho_world.story_scene_catalog WHERE `+scopeWhere+` ORDER BY scene_ordinal`, scopeArgs(s)...)
	if e != nil {
		return storageError(e)
	}
	for rows.Next() {
		var c domain.StoryScene
		if e = rows.Scan(&c.SceneID, &c.CharacterIDs); e != nil {
			rows.Close()
			return e
		}
		w.SceneCatalog = append(w.SceneCatalog, c)
	}
	rows.Close()
	if rows.Err() != nil {
		return rows.Err()
	}
	if len(w.SceneCatalog) == 0 {
		return nil
	}
	rows, e = tx.Query(ctx, `SELECT decision_id,scene_id FROM dreamecho_world.story_decision_scenes WHERE `+scopeWhere+` ORDER BY decision_id`, scopeArgs(s)...)
	if e != nil {
		return storageError(e)
	}
	for rows.Next() {
		var b domain.StoryDecisionScene
		if e = rows.Scan(&b.DecisionPointID, &b.SceneID); e != nil {
			rows.Close()
			return e
		}
		w.DecisionScenes = append(w.DecisionScenes, b)
	}
	rows.Close()
	if rows.Err() != nil {
		return rows.Err()
	}
	rows, e = tx.Query(ctx, `SELECT decision_id,option_id,from_scene_id,to_scene_id FROM dreamecho_world.story_transition_rules WHERE `+scopeWhere+` ORDER BY rule_ordinal`, scopeArgs(s)...)
	if e != nil {
		return storageError(e)
	}
	for rows.Next() {
		var t domain.SceneTransitionRule
		if e = rows.Scan(&t.DecisionPointID, &t.OptionID, &t.FromSceneID, &t.ToSceneID); e != nil {
			rows.Close()
			return e
		}
		w.SceneTransitions = append(w.SceneTransitions, t)
	}
	rows.Close()
	if rows.Err() != nil {
		return rows.Err()
	}
	return tx.QueryRow(ctx, `SELECT last_presentation_scene_id FROM dreamecho_world.runtime_scenes WHERE `+scopeWhere, scopeArgs(s)...).Scan(&w.PresentationSceneID)
}
func (r *Repository) commitStoryStateV5(ctx context.Context, s ports.Scope, c ports.CommitRecord) error {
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
	if _, e = tx.Exec(ctx, `UPDATE dreamecho_world.runtime_characters SET present=(character_id=ANY($6::text[]))WHERE `+scopeWhere, args(s, c.Result.State.PresentCharacterIDs)...); e != nil {
		return storageError(e)
	}
	if t := c.Result.SceneTransition; t != nil {
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.story_scene_transitions(tenant_id,principal_id,region,instance_id,branch_id,event_id,decision_id,option_id,from_scene_id,to_scene_id)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, args(s, c.EventID, t.DecisionPointID, t.OptionID, t.FromSceneID, t.ToSceneID)...)
	}
	return storageError(e)
}
