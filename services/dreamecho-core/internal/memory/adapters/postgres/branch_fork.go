package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

var _ ports.BranchForkRepository = (*Repository)(nil)

func bodyHashFork(v string) string {
	sum := sha256.Sum256([]byte(v))
	return "sha256:" + hex.EncodeToString(sum[:])
}
func branchForkError(e error) error {
	var pg *pgconn.PgError
	if errors.As(e, &pg) {
		if pg.Code == "42501" {
			return domain.ErrBlocked
		}
		if pg.Code == "23514" && (pg.Message == "Fork complete source budget exceeded" || pg.Message == "Fork Memory transaction byte budget exceeded" || pg.Message == "Complete actor fork budget exceeded" || pg.Message == "Fork cognition closure budget exceeded") {
			return domain.ErrBudget
		}
	}
	return storageError(e)
}
func (r *Repository) ExportBranchFork(ctx context.Context, s domain.Scope, cutoff uint64, at time.Time) ([]byte, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_memory.export_branch_fork_all($1,$2,$3,$4,$5,$6,$7)`, args(s, cutoff, at)...).Scan(&raw)
	return raw, branchForkError(e)
}
func (r *Repository) MountBranchFork(ctx context.Context, s domain.Scope, parent string, cutoff uint64, at time.Time, raw []byte) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_memory.mount_branch_fork($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb)`, args(s, parent, cutoff, at, raw)...)
	return branchForkError(e)
}

func (r *Repository) MountBranchForkSnapshot(ctx context.Context, s domain.Scope, parent string, cutoff uint64, at time.Time) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_memory.mount_branch_fork($1,$2,$3,$4,$5,$6,$7,$8,NULL::jsonb)`, args(s, parent, cutoff, at)...)
	return branchForkError(e)
}

// This reads an inherited projection through a child-owned source alias. The
// alias retains a live, exact original source gate; it has no fabricated INITIAL
// acquisition and no additional Content grant adoption.
func (r *Repository) readForkPlaytestIngress(ctx context.Context, s domain.Scope, g domain.Governance) (domain.PlaytestIngress, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.PlaytestIngress{}, e
	}
	var installed bool
	if e = tx.QueryRow(ctx, `SELECT to_regclass('dreamecho_memory.branch_fork_ingresses')IS NOT NULL`).Scan(&installed); e != nil {
		return domain.PlaytestIngress{}, e
	}
	if !installed {
		return domain.PlaytestIngress{}, domain.ErrNotFound
	}
	var row []byte
	e = tx.QueryRow(ctx, `SELECT origin_row FROM dreamecho_memory.branch_fork_ingresses WHERE `+whereScope+` AND origin_row->>'fork_origin_kind' IS DISTINCT FROM 'approved_experiment'`, args(s)...).Scan(&row)
	if e != nil {
		return domain.PlaytestIngress{}, storageError(e)
	}
	var original struct {
		SourceID          string          `json:"source_id"`
		OriginJSON        json.RawMessage `json:"origin_json"`
		SceneID           string          `json:"scene_id"`
		FirstCharacterID  string          `json:"first_character_id"`
		SecondCharacterID string          `json:"second_character_id"`
	}
	if json.Unmarshal(row, &original) != nil {
		return domain.PlaytestIngress{}, domain.ErrInvalid
	}
	source, e := r.ReadSourceBody(ctx, s, original.SourceID)
	if e != nil {
		return domain.PlaytestIngress{}, domain.ErrBlocked
	}
	if r.validator == nil || r.validator.Validate("#/$defs/PrivatePlaytestContentOrigin", original.OriginJSON) != nil || r.validator.Validate("#/$defs/SupportedPublicPlaytestProjection", []byte(source.Text)) != nil {
		return domain.PlaytestIngress{}, domain.ErrInvalid
	}
	out := domain.PlaytestIngress{Source: source.Ref, OriginJSON: original.OriginJSON, ProjectionJSON: []byte(source.Text), SceneID: original.SceneID, CharacterIDs: []string{original.FirstCharacterID, original.SecondCharacterID}, Watermark: watermark(g)}
	var projection ingressProjection
	if json.Unmarshal(out.ProjectionJSON, &projection) != nil {
		return out, domain.ErrInvalid
	}
	if projection.SchemaVersion == "5" {
		out.CharacterIDs = []string{}
		for _, a := range projection.Characters {
			out.CharacterIDs = append(out.CharacterIDs, a.CharacterID)
		}
	}
	out.Manifest, e = makeManifest([]domain.SourceRef{source.Ref}, g.Revision)
	return out, e
}
func (r *Repository) forkIngressExists(ctx context.Context, s domain.Scope) (bool, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return false, e
	}
	var exists bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_ingresses WHERE `+whereScope+`)`, args(s)...).Scan(&exists)
	return exists, e
}
func (r *Repository) forkCurrentV5(ctx context.Context, s domain.Scope, c domain.CompileCommand, ingress domain.PlaytestIngress) (bool, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return false, e
	}
	var current bool
	var installed bool
	if e = tx.QueryRow(ctx, `SELECT to_regprocedure('dreamecho_memory.branch_fork_scene_current(text,text,text,text,text,text,text,bigint,text[])')IS NOT NULL`).Scan(&installed); e != nil || !installed {
		return false, e
	}
	e = tx.QueryRow(ctx, `SELECT dreamecho_memory.branch_fork_scene_current($1,$2,$3,$4,$5,$6,$7,$8,$9::text[])`, args(s, ingress.Source.SourceID, c.SceneID, c.World.WorldRevision, c.World.VisibleCharacterIDs)...).Scan(&current)
	return current, storageError(e)
}
func (r *Repository) readForkCharacterBootstrap(ctx context.Context, s domain.Scope, actor string) (domain.CharacterBootstrapProjection, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.CharacterBootstrapProjection{}, e
	}
	var installed bool
	if e = tx.QueryRow(ctx, `SELECT to_regclass('dreamecho_memory.branch_fork_bootstraps')IS NOT NULL`).Scan(&installed); e != nil {
		return domain.CharacterBootstrapProjection{}, e
	}
	if !installed {
		return domain.CharacterBootstrapProjection{}, domain.ErrNotFound
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT bootstrap_row FROM dreamecho_memory.branch_fork_bootstraps WHERE `+whereScope+` AND observer_id=$6`, args(s, actor)...).Scan(&raw)
	if e != nil {
		return domain.CharacterBootstrapProjection{}, storageError(e)
	}
	var row struct {
		ConfigurationSourceID   string             `json:"configuration_source_id"`
		ContentHash             string             `json:"content_hash"`
		InitialKnowledgeSources []domain.SourceRef `json:"initial_knowledge_sources"`
		ExpiresAt               time.Time          `json:"expires_at"`
	}
	if json.Unmarshal(raw, &row) != nil {
		return domain.CharacterBootstrapProjection{}, domain.ErrInvalid
	}
	ref, e := r.ReadSource(ctx, s, row.ConfigurationSourceID)
	if e != nil {
		return domain.CharacterBootstrapProjection{}, e
	}
	var text string
	e = tx.QueryRow(ctx, `SELECT dreamecho_memory.read_branch_fork_configuration($1,$2,$3,$4,$5,$6,$7)`, args(s, row.ConfigurationSourceID, actor)...).Scan(&text)
	if e != nil {
		return domain.CharacterBootstrapProjection{}, storageError(e)
	}
	body := domain.SourceContent{Ref: ref, Kind: "profile", ObserverID: actor, Text: text}
	if body.Ref.ContentHash != row.ContentHash || body.Ref.ContentHash != bodyHashFork(text) || r.validator == nil || r.validator.Validate("#/$defs/CharacterBehaviorConfigurationV1", []byte(body.Text)) != nil {
		return domain.CharacterBootstrapProjection{}, domain.ErrBlocked
	}
	g, e := r.governance(ctx, s, false)
	if e != nil {
		return domain.CharacterBootstrapProjection{}, e
	}
	refs := []domain.SourceRef{}
	for _, ref := range row.InitialKnowledgeSources {
		var known bool
		e = tx.QueryRow(ctx, `SELECT dreamecho_memory.branch_fork_acquired($1,$2,$3,$4,$5,$6,$7,$8,'character_response','INITIAL')`, args(s, ref.SourceID, ref.SourceRevision, actor)...).Scan(&known)
		if e != nil {
			return domain.CharacterBootstrapProjection{}, e
		}
		if !known {
			return domain.CharacterBootstrapProjection{}, domain.ErrBlocked
		}
		actual, e := r.readSource(ctx, s, ref.SourceID, g.Revision)
		if e != nil {
			return domain.CharacterBootstrapProjection{}, e
		}
		if actual.SourceRevision != ref.SourceRevision || actual.ContentHash != ref.ContentHash {
			return domain.CharacterBootstrapProjection{}, domain.ErrConflict
		}
		refs = append(refs, actual)
	}
	return domain.CharacterBootstrapProjection{CharacterID: actor, Source: body.Ref, BehaviorJSON: []byte(body.Text), InitialKnowledgeSources: refs}, nil
}

// Kept separate from actual acquisitions. Context carries the original observer,
// observation, time, sequence and scope plus its complete inherited path.
func (r *Repository) forkAcquisitionProjection(ctx context.Context, s domain.Scope, c domain.CompileCommand, ref domain.SourceRef, g domain.Governance) ([]any, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	var installed bool
	if e = tx.QueryRow(ctx, `SELECT to_regclass('dreamecho_memory.branch_fork_acquisitions')IS NOT NULL`).Scan(&installed); e != nil || !installed {
		return nil, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT coalesce(jsonb_agg(jsonb_build_object('origin',origin_acquisition,'originScope',origin_scope,'lineage',lineage) ORDER BY record_id),'[]') FROM dreamecho_memory.branch_fork_acquisitions WHERE `+whereScope+` AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose=$9 AND dreamecho_memory.branch_fork_copy_current(tenant_id,principal_id,region,instance_id,branch_id,source_id)`, args(s, ref.SourceID, ref.SourceRevision, c.ObserverID, c.Purpose)...).Scan(&raw)
	if e != nil {
		return nil, storageError(e)
	}
	var rows []struct {
		Origin struct {
			RecordID        string    `json:"record_id"`
			ObserverID      string    `json:"observer_id"`
			ObservationID   string    `json:"observation_id"`
			AcquisitionKind string    `json:"acquisition_kind"`
			EventSequence   uint64    `json:"event_sequence"`
			AcquiredAt      time.Time `json:"acquired_at"`
		}
		OriginScope map[string]any `json:"originScope"`
		Lineage     []any
	}
	if json.Unmarshal(raw, &rows) != nil {
		return nil, domain.ErrInvalid
	}
	out := []any{}
	kinds := map[string]string{"INITIAL": "initial_knowledge", "OBSERVED": "witnessed", "TOLD": "explicitly_told", "DISCLOSED": "approved_disclosure"}
	for _, row := range rows {
		a := row.Origin
		lineage, e := forkLineageWire(row.Lineage)
		if e != nil {
			return nil, e
		}
		out = append(out, map[string]any{"acquisitionId": a.RecordID, "observerCharacterId": a.ObserverID, "source": ref, "scope": row.OriginScope, "acquiredAt": a.AcquiredAt.UTC(), "eventSequence": a.EventSequence, "acquisitionKind": kinds[a.AcquisitionKind], "purposeScope": []string{c.Purpose}, "observationId": a.ObservationID, "governanceRevision": g.Revision, "lifecycle": "active", "inheritedVia": lineage})
	}
	return out, nil
}

func (r *Repository) forkSourceLineage(ctx context.Context, s domain.Scope, refs []domain.SourceRef) ([]any, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	out := []any{}
	var installed bool
	if e = tx.QueryRow(ctx, `SELECT to_regclass('dreamecho_memory.branch_fork_sources')IS NOT NULL`).Scan(&installed); e != nil || !installed {
		return out, e
	}
	for _, ref := range refs {
		var raw []byte
		e = tx.QueryRow(ctx, `SELECT coalesce((SELECT jsonb_build_object('source',origin_source,'originScope',origin_scope,'inheritedVia',lineage,'parentCertificate',parent_certificates->>coalesce(current_setting('dreamecho.observer_id',true),'')) FROM dreamecho_memory.branch_fork_sources WHERE `+whereScope+` AND source_id=$6 AND (origin_source->>'sourceKind' IN('message','event','delivery','memory','content_playtest_projection','content_approved_experiment_projection') OR EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_bootstraps b WHERE (b.tenant_id,b.principal_id,b.region,b.instance_id,b.branch_id)=(branch_fork_sources.tenant_id,branch_fork_sources.principal_id,branch_fork_sources.region,branch_fork_sources.instance_id,branch_fork_sources.branch_id) AND b.bootstrap_row->>'configuration_source_id'=branch_fork_sources.source_id))),'null')`, args(s, ref.SourceID)...).Scan(&raw)
		if e != nil {
			return nil, e
		}
		if string(raw) == "null" {
			continue
		}
		var v any
		if json.Unmarshal(raw, &v) != nil {
			return nil, domain.ErrInvalid
		}
		item, ok := v.(map[string]any)
		if !ok {
			return nil, domain.ErrInvalid
		}
		path, ok := item["inheritedVia"].([]any)
		if !ok {
			return nil, domain.ErrInvalid
		}
		lineage, e := forkLineageWire(path)
		if e != nil {
			return nil, e
		}
		item["inheritedVia"] = lineage
		out = append(out, item)
	}
	return out, nil
}

func (r *Repository) forkAcquired(ctx context.Context, s domain.Scope, ref domain.SourceRef, observer, purpose string) (bool, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return false, e
	}
	var installed, known bool
	if e = tx.QueryRow(ctx, `SELECT to_regprocedure('dreamecho_memory.branch_fork_acquired(text,text,text,text,text,text,bigint,text,text,text)')IS NOT NULL`).Scan(&installed); e != nil || !installed {
		return false, e
	}
	e = tx.QueryRow(ctx, `SELECT dreamecho_memory.branch_fork_acquired($1,$2,$3,$4,$5,$6,$7,$8,$9,NULL)`, args(s, ref.SourceID, ref.SourceRevision, observer, purpose)...).Scan(&known)
	return known, storageError(e)
}
func (r *Repository) forkIngressActor(ctx context.Context, s domain.Scope, ref domain.SourceRef, actor, purpose string) (bool, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return false, e
	}
	var installed, known bool
	if e = tx.QueryRow(ctx, `SELECT to_regprocedure('dreamecho_memory.branch_fork_ingress_actor(text,text,text,text,text,text,text)')IS NOT NULL`).Scan(&installed); e != nil || !installed {
		return false, e
	}
	e = tx.QueryRow(ctx, `SELECT dreamecho_memory.branch_fork_ingress_actor($1,$2,$3,$4,$5,$6,$7)AND count(DISTINCT permission)=2 FROM dreamecho_memory.source_grants WHERE `+whereScope+` AND source_id=$6 AND source_revision=1 AND observer_id=$7 AND purpose=$8 AND permission IN('metadata.read','generation.use')AND valid_until>clock_timestamp()`, args(s, ref.SourceID, actor, purpose)...).Scan(&known)
	return known, storageError(e)
}
func (r *Repository) setForkSourceLineage(ctx context.Context, s domain.Scope, pack map[string]any, refs []domain.SourceRef) error {
	lineage, e := r.forkSourceLineage(ctx, s, refs)
	if e != nil {
		return e
	}
	if len(lineage) > 0 {
		pack["inheritedSourceLineage"] = lineage
	} else {
		delete(pack, "inheritedSourceLineage")
	}
	return nil
}

func (r *Repository) lockBranchForkInstance(ctx context.Context, s domain.Scope) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var installed bool
	// Historical schema fixtures deliberately predate the additive fork capability.
	if e = tx.QueryRow(ctx, `SELECT to_regprocedure('dreamecho_memory.lock_branch_fork_instance(text,text,text,text,text)')IS NOT NULL`).Scan(&installed); e != nil || !installed {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_memory.lock_branch_fork_instance($1,$2,$3,$4,$5)`, args(s)...)
	return e
}

// forkContextGroupIDs returns only RLS-visible metadata. The origin group and
// its sources are checked later within the optional query budget.
func (r *Repository) forkContextGroupIDs(ctx context.Context, s domain.Scope, c domain.CompileCommand) ([]domain.EvidenceGroup, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	var installed bool
	if e = tx.QueryRow(ctx, `SELECT to_regprocedure('dreamecho_memory.read_branch_fork_group(text,text,text,text,text,text,text,text,text)') IS NOT NULL`).Scan(&installed); e != nil || !installed {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT group_id FROM dreamecho_memory.branch_fork_groups WHERE `+whereScope+` AND purpose=$6 AND (public OR ($7='private' AND observer_id=$8)) ORDER BY group_id LIMIT 128`, args(s, c.Purpose, c.Projection, c.ObserverID)...)
	if e != nil {
		return nil, storageError(e)
	}
	defer rows.Close()
	var out []domain.EvidenceGroup
	for rows.Next() {
		var group domain.EvidenceGroup
		if e = rows.Scan(&group.GroupID); e != nil {
			return nil, e
		}
		out = append(out, group)
	}
	return out, rows.Err()
}

// A nil result means the original group is no longer fully authorized.
func (r *Repository) forkContextGroup(ctx context.Context, s domain.Scope, c domain.CompileCommand, id string) (*domain.EvidenceGroup, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT group_id,scene_id,public,coalesce(observer_id,''),purpose,components,valid_from,valid_until FROM dreamecho_memory.read_branch_fork_group($1,$2,$3,$4,$5,$6,$7,$8,$9)`, args(s, c.Purpose, c.Projection, c.ObserverID, id)...)
	if e != nil {
		return nil, storageError(e)
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	var group domain.EvidenceGroup
	var raw []byte
	if e = rows.Scan(&group.GroupID, &group.SceneID, &group.Public, &group.ObserverID, &group.Purpose, &raw, &group.ValidFrom, &group.ValidUntil); e != nil {
		return nil, e
	}
	if json.Unmarshal(raw, &group.Components) != nil {
		return nil, domain.ErrInvalid
	}
	if rows.Next() {
		return nil, domain.ErrInvalid
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	return &group, nil
}
