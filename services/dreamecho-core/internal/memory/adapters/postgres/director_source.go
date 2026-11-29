package postgres

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"sort"
	"time"
)

var _ ports.DirectorPublicSourceReader = (*Repository)(nil)

// Construct from the public ingress directly. No private actor pack, profile,
// hidden motive, private rule or cross-observer evidence is ever loaded here.
func (r *Repository) ReadDirectorPublicSource(ctx context.Context, s domain.Scope, c domain.DirectorSourceCommand) (domain.DirectorPublicSource, error) {
	ingress, err := r.ReadPlaytestIngress(ctx, s)
	if err != nil {
		return domain.DirectorPublicSource{}, err
	}
	var header struct{ SchemaVersion, CompilerPolicy string }
	if json.Unmarshal(ingress.ProjectionJSON, &header) != nil || header.SchemaVersion != "5" || header.CompilerPolicy != "dreamecho.private_playtest.public_projection.v5" {
		return domain.DirectorPublicSource{}, domain.ErrNotFound
	}
	command := domain.CompileCommand{Role: "director", Projection: "public", Purpose: "story_generation", SceneID: c.SceneID, ParticipantCharacterIDs: c.CharacterIDs, World: domain.WorldPerception{SceneID: c.SceneID, WorldRevision: c.WorldRevision, VisibleCharacterIDs: c.CharacterIDs}, MaxBytes: 262144}
	if _, err = r.currentPlaytestViewV5(ingress, command); err != nil {
		return domain.DirectorPublicSource{}, err
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.DirectorPublicSource{}, err
	}
	var current bool
	if err = tx.QueryRow(ctx, `SELECT dreamecho_memory.v5_context_scene_current($1,$2,$3,$4,$5,$6,$7,$8,$9::text[])`, args(s, ingress.Source.SourceID, c.SceneID, c.WorldRevision, c.CharacterIDs)...).Scan(&current); err != nil {
		return domain.DirectorPublicSource{}, storageError(err)
	}
	if !current {
		var installed bool
		if err = tx.QueryRow(ctx, `SELECT to_regprocedure('dreamecho_memory.branch_fork_scene_current(text,text,text,text,text,text,text,bigint,text[])') IS NOT NULL`).Scan(&installed); err != nil {
			return domain.DirectorPublicSource{}, storageError(err)
		}
		if installed {
			if err = tx.QueryRow(ctx, `SELECT dreamecho_memory.branch_fork_scene_current($1,$2,$3,$4,$5,$6,$7,$8,$9::text[])`, args(s, ingress.Source.SourceID, c.SceneID, c.WorldRevision, c.CharacterIDs)...).Scan(&current); err != nil {
				return domain.DirectorPublicSource{}, storageError(err)
			}
		}
	}
	if !current {
		return domain.DirectorPublicSource{}, domain.ErrConflict
	}
	deadline := time.Time{}
	actors := append([]string{}, c.CharacterIDs...)
	sort.Strings(actors)
	for n, actor := range actors {
		if n > 0 && actor == actors[n-1] {
			return domain.DirectorPublicSource{}, domain.ErrInvalid
		}
		err = withMemoryObserver(ctx, actor, func(ctx context.Context) error {
			actual, e := r.readSource(ctx, s, ingress.Source.SourceID, ingress.Manifest.GovernanceRevision)
			if e != nil || actual.SourceRevision != ingress.Source.SourceRevision || actual.ContentHash != ingress.Source.ContentHash {
				return domain.ErrBlocked
			}
			var metadata, generation, disclosure *time.Time
			q := `SELECT (SELECT max(valid_until)FROM dreamecho_memory.source_grants WHERE ` + whereScope + ` AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose='story_generation'AND permission='metadata.read'AND valid_until>clock_timestamp()),(SELECT max(valid_until)FROM dreamecho_memory.source_grants WHERE ` + whereScope + ` AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose='story_generation'AND permission='generation.use'AND valid_until>clock_timestamp()),(SELECT max(valid_until)FROM dreamecho_memory.disclosure_grants WHERE ` + whereScope + ` AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose='story_generation'AND audience_kind='PUBLIC'AND audience_id IS NULL AND valid_until>clock_timestamp())`
			if e := tx.QueryRow(ctx, q, args(s, ingress.Source.SourceID, ingress.Source.SourceRevision, actor)...).Scan(&metadata, &generation, &disclosure); e != nil {
				return storageError(e)
			}
			for _, limit := range []*time.Time{metadata, generation, disclosure} {
				if limit == nil {
					return domain.ErrBlocked
				}
				if deadline.IsZero() || limit.Before(deadline) {
					deadline = limit.UTC()
				}
			}
			return nil
		})
		if err != nil {
			return domain.DirectorPublicSource{}, err
		}
	}
	return domain.DirectorPublicSource{Ingress: ingress, ValidUntil: deadline}, nil
}
