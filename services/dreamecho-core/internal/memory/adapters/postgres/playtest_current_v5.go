package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"sort"

	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

func sameCurrentCast(a, b []string) bool {
	if len(a) == 0 || len(a) > 32 || len(a) != len(b) {
		return false
	}
	x, y := append([]string(nil), a...), append([]string(nil), b...)
	sort.Strings(x)
	sort.Strings(y)
	for i := range x {
		if x[i] != y[i] || (i > 0 && x[i] == x[i-1]) {
			return false
		}
	}
	return true
}

// currentPlaytestViewV5 derives a view, never a replacement for the immutable
// ingress bytes. Its own hash and the original source hash have separate roles.
func (r *Repository) currentPlaytestViewV5(ingress domain.PlaytestIngress, c domain.CompileCommand) (map[string]any, error) {
	if r.validator == nil || r.validator.Validate("#/$defs/PublicPlaytestProjectionV5", ingress.ProjectionJSON) != nil {
		return nil, domain.ErrInvalid
	}
	canonical, err := jsoncanonicalizer.Transform(ingress.ProjectionJSON)
	if err != nil || !bytes.Equal(canonical, ingress.ProjectionJSON) {
		return nil, domain.ErrInvalid
	}
	digest := sha256.Sum256(canonical)
	if "sha256:"+hex.EncodeToString(digest[:]) != ingress.Source.ContentHash {
		return nil, domain.ErrConflict
	}
	var full content.PublicWorldProjectionV5
	var origin ingressOrigin
	if json.Unmarshal(canonical, &full) != nil || json.Unmarshal(ingress.OriginJSON, &origin) != nil || full.SchemaVersion != "5" || full.CompilerPolicy != content.PlaytestProjectionPolicyV5 || origin.Version.CompilerPolicy != content.PlaytestProjectionPolicyV5 || origin.Version.ProjectionHash != ingress.Source.ContentHash || c.SceneID != c.World.SceneID || c.World.WorldRevision > 9007199254740991 {
		return nil, domain.ErrInvalid
	}
	if c.Projection != "public" && !(c.Role == "actor" && c.Projection == "private") {
		return nil, domain.ErrInvalid
	}
	cast := map[string]content.PublicWorldCharacterV5{}
	for _, actor := range full.Characters {
		if _, exists := cast[actor.CharacterID]; exists {
			return nil, domain.ErrInvalid
		}
		cast[actor.CharacterID] = actor
	}
	if len(cast) < 2 || len(cast) > 64 {
		return nil, domain.ErrInvalid
	}
	scenes := map[string]content.PublicWorldSceneV5{}
	for _, scene := range full.Scenes {
		if _, exists := scenes[scene.SceneID]; exists {
			return nil, domain.ErrInvalid
		}
		if len(scene.CharacterIDs) == 0 || len(scene.CharacterIDs) > 32 {
			return nil, domain.ErrInvalid
		}
		seen := map[string]bool{}
		for _, id := range scene.CharacterIDs {
			if seen[id] {
				return nil, domain.ErrInvalid
			}
			if _, exists := cast[id]; !exists {
				return nil, domain.ErrInvalid
			}
			seen[id] = true
		}
		scenes[scene.SceneID] = scene
	}
	entry, exists := scenes[full.Scene.SceneID]
	if !exists || !reflect.DeepEqual(entry, full.Scene) || full.Scene.SceneID != ingress.SceneID {
		return nil, domain.ErrConflict
	}
	current, exists := scenes[c.SceneID]
	if !exists || !sameCurrentCast(current.CharacterIDs, c.World.VisibleCharacterIDs) || !sameCurrentCast(c.ParticipantCharacterIDs, c.World.VisibleCharacterIDs) {
		return nil, domain.ErrConflict
	}
	if c.Projection == "private" {
		found := false
		for _, id := range current.CharacterIDs {
			if id == c.ObserverID {
				found = true
			}
		}
		if !found {
			return nil, domain.ErrBlocked
		}
	}
	current.CharacterIDs = append([]string(nil), current.CharacterIDs...)
	sort.Strings(current.CharacterIDs)
	actors := make([]content.PublicWorldCharacterV5, 0, len(current.CharacterIDs))
	for _, id := range current.CharacterIDs {
		actors = append(actors, cast[id])
	}
	story := map[string]any{"background": full.WorldStory.Background, "playerIdentity": full.WorldStory.PlayerIdentity, "rules": full.WorldStory.Rules, "statusDefinitions": full.WorldStory.StatusDefinitions}
	var opening any
	if c.SceneID == ingress.SceneID && c.World.WorldRevision == 0 {
		for _, line := range full.WorldStory.Opening.Lines {
			found := false
			for _, id := range current.CharacterIDs {
				if line.CharacterID == id {
					found = true
				}
			}
			if !found {
				return nil, domain.ErrInvalid
			}
		}
		opening = map[string]any{"kind": "authored_preview", "opening": full.WorldStory.Opening}
	}
	view := map[string]any{"schemaVersion": "5", "compilerPolicy": content.PlaytestProjectionPolicyV5, "title": full.Title, "synopsis": full.Synopsis, "scene": current, "characters": actors, "worldStory": story, "openingPreview": opening, "compatibilityRequirements": full.CompatibilityRequirements}
	viewJSON, err := json.Marshal(view)
	if err != nil || r.validator.Validate("#/$defs/CurrentPublicPlaytestProjectionV5", viewJSON) != nil {
		return nil, domain.ErrInvalid
	}
	viewHash, err := wire.CanonicalHash(viewJSON)
	if err != nil {
		return nil, domain.ErrInvalid
	}
	result := map[string]any{"viewKind": "current_scene_v5", "origin": json.RawMessage(ingress.OriginJSON), "sourceKind": "content_playtest_projection", "ingressSource": ingress.Source, "sourceProjectionHash": ingress.Source.ContentHash, "currentSceneId": c.SceneID, "currentWorldRevision": c.World.WorldRevision, "projection": view, "projectionHash": viewHash}
	if r.validator.Validate("#/$defs/PlaytestContextProjectionV5", mustJSON(result)) != nil {
		return nil, domain.ErrInvalid
	}
	if len(mustJSON(result)) > c.MaxBytes {
		return nil, domain.ErrBudget
	}
	return result, nil
}

func (r *Repository) mandatoryCurrentPlaytestV5(ctx context.Context, s domain.Scope, c domain.CompileCommand, ingress domain.PlaytestIngress) (map[string]any, *domain.SourceRef, error) {
	view, err := r.currentPlaytestViewV5(ingress, c)
	if err != nil {
		return nil, nil, err
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return nil, nil, err
	}
	var current bool
	err = tx.QueryRow(ctx, `SELECT dreamecho_memory.v5_context_scene_current($1,$2,$3,$4,$5,$6,$7,$8,$9::text[])`, args(s, ingress.Source.SourceID, c.SceneID, c.World.WorldRevision, c.World.VisibleCharacterIDs)...).Scan(&current)
	if err != nil {
		return nil, nil, storageError(err)
	}
	if !current {
		current,err=r.forkCurrentV5(ctx,s,c,ingress);if err!=nil{return nil,nil,err}
		if !current{return nil,nil,domain.ErrConflict}
	}
	// This is publicly authored configuration. Grants do not fabricate an
	// INITIAL acquisition for an actor who was absent from the initial scene.
	for _, actor := range c.ParticipantCharacterIDs {
		var granted bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.v5_ingress_bindings($1,$2,$3,$4,$5,$6) b WHERE b.observer_id=$7) AND EXISTS(SELECT 1 FROM dreamecho_memory.source_grants WHERE `+whereScope+` AND source_id=$6 AND source_revision=1 AND observer_id=$7 AND purpose=$8 AND permission='metadata.read' AND valid_until>clock_timestamp()) AND EXISTS(SELECT 1 FROM dreamecho_memory.source_grants WHERE `+whereScope+` AND source_id=$6 AND source_revision=1 AND observer_id=$7 AND purpose=$8 AND permission='generation.use' AND valid_until>clock_timestamp())`, args(s, ingress.Source.SourceID, actor, c.Purpose)...).Scan(&granted)
		if err != nil {
			return nil, nil, storageError(err)
		}
		if !granted {
			granted,err=r.forkIngressActor(ctx,s,ingress.Source,actor,c.Purpose);if err!=nil{return nil,nil,err}
			if !granted{return nil,nil,domain.ErrBlocked}
		}
	}
	ref := ingress.Source
	return view, &ref, nil
}
