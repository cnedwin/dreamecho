package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

var _ ports.PortraitRepository = (*Repository)(nil)

func portraitInstalled(ctx context.Context) (bool, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return false, e
	}
	var yes bool
	e = tx.QueryRow(ctx, `SELECT to_regclass('dreamecho_asset.portrait_presentations_v1')IS NOT NULL AND to_regprocedure('dreamecho_asset.portrait_selections_v1(text,text,text,text,text,text[])')IS NOT NULL`).Scan(&yes)
	return yes, e
}
func (r *Repository) WithinPortraitCapture(ctx context.Context, fn func(context.Context) error) error {
	installed, e := portraitInstalled(ctx)
	if e != nil {
		return e
	}
	if !installed {
		return domain.ErrUnavailable
	}
	tx, _ := platform.Session(ctx)
	if _, e = tx.Exec(ctx, `SAVEPOINT dreamecho_portrait_performance_v1`); e != nil {
		return e
	}
	e = fn(ctx)
	if e != nil {
		if _, rollback := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT dreamecho_portrait_performance_v1`); rollback != nil {
			return rollback
		}
		if _, release := tx.Exec(ctx, `RELEASE SAVEPOINT dreamecho_portrait_performance_v1`); release != nil {
			return release
		}
		var pg *pgconn.PgError
		if errors.Is(e, domain.ErrInvalid) || errors.Is(e, domain.ErrConflict) || (errors.As(e, &pg) && (pg.Code == "42501" || pg.Code == "23514" || pg.Code == "23505")) {
			return domain.ErrRevoked
		}
		return e
	}
	_, e = tx.Exec(ctx, `RELEASE SAVEPOINT dreamecho_portrait_performance_v1`)
	return e
}
func (r *Repository) PortraitSelections(ctx context.Context, s domain.Scope, actors []string) ([]domain.PortraitSelection, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	var body []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_asset.portrait_selections_v1($1,$2,$3,$4,$5,$6)`, scopedArgs(s, actors)...).Scan(&body)
	if e != nil {
		return nil, storage(e)
	}
	out := []domain.PortraitSelection{}
	if json.Unmarshal(body, &out) != nil || len(out) > 8 {
		return nil, domain.ErrInvalid
	}
	return out, nil
}
func (r *Repository) PortraitCaptureCapacity(ctx context.Context, s domain.Scope, bindings, parents int) error {
	if bindings < 1 || bindings > 8 || parents < 1 || parents > 255 {
		return domain.ErrInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var edges int
	e = tx.QueryRow(ctx, `SELECT count(*)FROM(SELECT 1 FROM dreamecho_memory.lineage_graph($1,$2,$3,$4,$5)LIMIT 16385)bounded`, scopedArgs(s)...).Scan(&edges)
	if e != nil {
		return e
	}
	if edges+bindings*parents > 16384 {
		return domain.ErrInvalid
	}
	return nil
}
func (r *Repository) RegisterPortraitPresentation(ctx context.Context, s domain.Scope, p domain.PortraitPresentation) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.portrait_presentations_v1(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,plan_id,presentation_version,body_json)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb)`, scopedArgs(s, p.TurnID, p.RunID, p.PlanID, p.PresentationVersion, raw(p))...)
	return storage(e)
}
func (r *Repository) ReadPortraitPresentation(ctx context.Context, s domain.Scope, run, plan string) (domain.PortraitPresentation, error) {
	var out domain.PortraitPresentation
	installed, e := portraitInstalled(ctx)
	if e != nil {
		return out, e
	}
	if !installed {
		return out, domain.ErrUnavailable
	}
	tx, _ := platform.Session(ctx)
	var body []byte
	e = tx.QueryRow(ctx, `SELECT body_json FROM dreamecho_asset.portrait_presentations_v1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND run_id=$6 AND plan_id=$7`, scopedArgs(s, run, plan)...).Scan(&body)
	if e != nil {
		return out, storage(e)
	}
	if json.Unmarshal(body, &out) != nil {
		return out, domain.ErrConflict
	}
	return out, nil
}

// Each observer is an already approved public-plan actor, not another account
// Subject. The published Memory lease supplies real source/ancestor/grant times;
// no fixed source permission deadline is invented by Asset.
func (r *Repository) PortraitSourceDeadline(ctx context.Context, s domain.Scope, manifest json.RawMessage, actors []string) (time.Time, error) {
	var m struct {
		Sources []struct {
			SourceID string `json:"sourceId"`
		} `json:"sources"`
	}
	if json.Unmarshal(manifest, &m) != nil || len(m.Sources) < 1 || len(m.Sources) > 256 || len(actors) < 1 || len(actors) > 32 {
		return time.Time{}, domain.ErrInvalid
	}
	ids := []string{}
	seen := map[string]bool{}
	for _, ref := range m.Sources {
		if seen[ref.SourceID] {
			return time.Time{}, domain.ErrInvalid
		}
		seen[ref.SourceID] = true
		ids = append(ids, ref.SourceID)
	}
	sort.Strings(ids)
	observers := append([]string{""}, actors...)
	sort.Strings(observers)
	tx, e := platform.Session(ctx)
	if e != nil {
		return time.Time{}, e
	}
	var previous string
	if e = tx.QueryRow(ctx, `SELECT coalesce(current_setting('dreamecho.observer_id',true),'')`).Scan(&previous); e != nil {
		return time.Time{}, e
	}
	until := time.Time{}
	var work error
	for _, observer := range observers {
		if _, work = tx.Exec(ctx, `SELECT set_config('dreamecho.observer_id',$1,true)`, observer); work != nil {
			break
		}
		var current time.Time
		work = tx.QueryRow(ctx, `SELECT expires_at FROM dreamecho_memory.player_memory_sources_view_lease($1,$2,$3,$4,$5,$6)`, scopedArgs(s, ids)...).Scan(&current)
		if work != nil {
			break
		}
		if until.IsZero() || current.Before(until) {
			until = current
		}
	}
	_, restore := tx.Exec(ctx, `SELECT set_config('dreamecho.observer_id',$1,true)`, previous)
	if work != nil {
		return time.Time{}, storage(work)
	}
	if restore != nil {
		return time.Time{}, restore
	}
	if until.IsZero() {
		return until, domain.ErrRevoked
	}
	return until, nil
}
