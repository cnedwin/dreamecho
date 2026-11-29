package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"

	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Repository struct{ validator *wire.Validator }

func NewRepository(validators ...*wire.Validator) *Repository {
	r := &Repository{}
	if len(validators) == 1 {
		r.validator = validators[0]
	}
	return r
}

var _ ports.Repository = (*Repository)(nil)

const whereScope = "tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5"

func args(s domain.Scope, x ...any) []any {
	return append([]any{s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID}, x...)
}
func storageError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	var p *pgconn.PgError
	if errors.As(err, &p) && p.Code == "23505" {
		return domain.ErrConflict
	}
	return err
}
func (r *Repository) InitializeGovernance(ctx context.Context, s domain.Scope) error {
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.governance_controls(tenant_id,principal_id,region,instance_id,branch_id,read_ready,generation_ready,journal_digest) VALUES($1,$2,$3,$4,$5,true,true,'sha256:'||repeat('0',64)) ON CONFLICT DO NOTHING", args(s)...)
	return storageError(err)
}
func (r *Repository) LockGovernance(ctx context.Context, s domain.Scope) (domain.Governance, error) {
	// Generation/write entry points share Core's governance -> branch -> source
	// order. Pure reads use governance() directly and never take this write lock.
	if _, err := r.governance(ctx, s, true); err != nil {
		return domain.Governance{}, err
	}
	if err := lockLineage(ctx, s); err != nil {
		return domain.Governance{}, err
	}
	// A preceding branch writer may have committed while this caller waited.
	return r.governance(ctx, s, true)
}
func (r *Repository) governance(ctx context.Context, s domain.Scope, generationRequired bool) (domain.Governance, error) {
	return r.governanceSnapshot(ctx, s, true, generationRequired)
}
func (r *Repository) LockGovernanceMetadata(ctx context.Context, s domain.Scope) (domain.Governance, error) {
	return r.governanceSnapshot(ctx, s, false, false)
}
func (r *Repository) governanceSnapshot(ctx context.Context, s domain.Scope, readRequired, generationRequired bool) (domain.Governance, error) {
	if e := r.lockBranchForkInstance(ctx, s); e != nil {
		return domain.Governance{}, e
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.Governance{}, err
	}
	var g domain.Governance
	var read, generation bool
	err = tx.QueryRow(ctx, "SELECT governance_epoch,suppression_epoch,learning_enabled,read_ready,generation_ready,statement_timestamp() FROM dreamecho_memory.governance_controls WHERE "+whereScope+" FOR SHARE", args(s)...).Scan(&g.Revision.ScopeRevision, &g.Revision.SuppressionEpoch, &g.LearningEnabled, &read, &generation, &g.CutoffAt)
	if err != nil {
		return g, storageError(err)
	}
	if (readRequired && !read) || (generationRequired && !generation) {
		return g, domain.ErrBlocked
	}
	g.CutoffAt = g.CutoffAt.UTC()
	err = tx.QueryRow(ctx, "SELECT coalesce((SELECT head FROM dreamecho_memory.projection_clocks WHERE "+whereScope+"),0),coalesce(max(sequence) FILTER(WHERE change_kind IN ('BLOCKED','ERASED','CORRECTION')),0),coalesce(max(sequence) FILTER(WHERE change_kind='ERASED'),0),coalesce(max(sequence) FILTER(WHERE change_kind='PERMISSION'),0),coalesce(max(sequence) FILTER(WHERE change_kind='PROFILE'),0) FROM dreamecho_memory.source_changes WHERE "+whereScope, args(s)...).Scan(&g.SourceSequence, &g.Revision.SourceEpoch, &g.Revision.DeletionEpoch, &g.Revision.PermissionRevision, &g.ProfileRevision)
	if err != nil {
		return g, err
	}
	return g, nil
}
func (r *Repository) CreateInputSource(ctx context.Context, s domain.Scope, c domain.InputSource) (domain.SourceRef, error) {
	g, err := r.LockGovernance(ctx, s)
	if err != nil {
		return domain.SourceRef{}, err
	}
	tx, _ := platform.Session(ctx)
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,source_kind,content_hash) VALUES($1,$2,$3,$4,$5,$6,nullif($7,''),$8,$9)", args(s, c.SourceID, c.ObserverID, c.Kind, c.BodyHash)...)
	if err != nil {
		return domain.SourceRef{}, storageError(err)
	}
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.source_bodies(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision,observer_id,body) VALUES($1,$2,$3,$4,$5,$6,1,nullif($7,''),$8)", args(s, c.SourceID, c.ObserverID, c.Text)...)
	if err != nil {
		return domain.SourceRef{}, storageError(err)
	}
	if c.OriginTurnID != "" {
		_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.source_origins(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,turn_id,run_id) VALUES($1,$2,$3,$4,$5,$6,nullif($7,''),$8,$9)", args(s, c.SourceID, c.ObserverID, c.OriginTurnID, c.OriginRunID)...)
		if err != nil {
			return domain.SourceRef{}, storageError(err)
		}
	}
	g, err = r.LockGovernance(ctx, s)
	if err != nil {
		return domain.SourceRef{}, err
	}
	return r.readSource(ctx, s, c.SourceID, g.Revision)
}
func (r *Repository) ReadSource(ctx context.Context, s domain.Scope, id string) (domain.SourceRef, error) {
	g, err := r.governance(ctx, s, false)
	if err != nil {
		return domain.SourceRef{}, err
	}
	if err = r.lockSources(ctx, s, []string{id}, false); err != nil {
		return domain.SourceRef{}, err
	}
	return r.readSource(ctx, s, id, g.Revision)
}
func (r *Repository) ReadSourceBody(ctx context.Context, s domain.Scope, id string) (domain.SourceContent, error) {
	ref, err := r.ReadSource(ctx, s, id)
	if err != nil {
		return domain.SourceContent{}, err
	}
	return readSourceBodyForRef(ctx, s, ref)
}
func readSourceBodyForRef(ctx context.Context, s domain.Scope, ref domain.SourceRef) (domain.SourceContent, error) {
	tx, _ := platform.Session(ctx)
	out := domain.SourceContent{Ref: ref}
	err := tx.QueryRow(ctx, "SELECT s.source_kind,coalesce(s.observer_id,''),b.body FROM dreamecho_memory.sources s JOIN dreamecho_memory.source_bodies b ON b.tenant_id=s.tenant_id AND b.principal_id=s.principal_id AND b.region=s.region AND b.instance_id=s.instance_id AND b.branch_id=s.branch_id AND b.source_id=s.source_id AND b.source_revision=s.revision WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=$6", args(s, ref.SourceID)...).Scan(&out.Kind, &out.ObserverID, &out.Text)
	if err == nil {
		sum := sha256.Sum256([]byte(out.Text))
		if "sha256:"+hex.EncodeToString(sum[:]) != out.Ref.ContentHash {
			return domain.SourceContent{}, domain.ErrConflict
		}
	}
	return out, storageError(err)
}
func (r *Repository) readSource(ctx context.Context, s domain.Scope, id string, g domain.GovernanceRevision) (domain.SourceRef, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.SourceRef{}, err
	}
	var ref domain.SourceRef
	var deletion uint64
	err = tx.QueryRow(ctx, "SELECT source_id,revision,content_hash,deletion_epoch FROM dreamecho_memory.sources WHERE "+whereScope+" AND source_id=$6 AND dreamecho_memory.source_readable(tenant_id,principal_id,region,instance_id,branch_id,source_id)", args(s, id)...).Scan(&ref.SourceID, &ref.SourceRevision, &ref.ContentHash, &deletion)
	if err != nil {
		return ref, storageError(err)
	}
	var permission, correction uint64
	err = tx.QueryRow(ctx, "WITH RECURSIVE ancestors(id) AS(SELECT $6::text UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.instance_id=$4 AND d.branch_id=$5) SELECT coalesce(max(sequence) FILTER(WHERE change_kind='PERMISSION'),0)+(SELECT count(*) FROM dreamecho_memory.source_grants WHERE "+whereScope+" AND source_id IN(SELECT id FROM ancestors) AND valid_until<=statement_timestamp())+(SELECT count(*) FROM dreamecho_memory.disclosure_grants WHERE "+whereScope+" AND source_id IN(SELECT id FROM ancestors) AND valid_until<=statement_timestamp()),coalesce(max(sequence) FILTER(WHERE change_kind='CORRECTION'),0) FROM dreamecho_memory.source_changes WHERE "+whereScope+" AND source_id IN(SELECT id FROM ancestors)", args(s, id)...).Scan(&permission, &correction)
	if err != nil {
		return domain.SourceRef{}, storageError(err)
	}
	if correction < ref.SourceRevision {
		correction = ref.SourceRevision
	}
	var suppression uint64
	err = tx.QueryRow(ctx, "SELECT coalesce(max(x.suppression_epoch),0) FROM dreamecho_memory.profile_suppressions x WHERE x.tenant_id=$1 AND x.principal_id=$2 AND x.region=$3 AND x.instance_id=$4 AND x.branch_id=$5 AND x.active AND (x.source_id=$6 OR x.facet='*' OR EXISTS(SELECT 1 FROM dreamecho_memory.records m WHERE m.tenant_id=x.tenant_id AND m.principal_id=x.principal_id AND m.region=x.region AND m.instance_id=x.instance_id AND m.branch_id=x.branch_id AND m.source_id=$6 AND m.projection->'body'->'fact'->>'facet'=x.facet AND m.projection->'body'->'fact'->>'purpose'=x.purpose))", args(s, id)...).Scan(&suppression)
	ref.GovernanceRevision = domain.GovernanceRevision{ScopeRevision: ref.SourceRevision, SourceEpoch: correction, DeletionEpoch: deletion, SuppressionEpoch: suppression, PurposeControlRevision: g.PurposeControlRevision, PermissionRevision: permission}
	return ref, storageError(err)
}
func makeManifest(refs []domain.SourceRef, g domain.GovernanceRevision) (domain.SourceManifest, error) {
	refs = append([]domain.SourceRef{}, refs...)
	sort.Slice(refs, func(i, j int) bool { return refs[i].SourceID < refs[j].SourceID })
	for i := 1; i < len(refs); i++ {
		if refs[i-1].SourceID == refs[i].SourceID {
			return domain.SourceManifest{}, domain.ErrInvalid
		}
	}
	body := map[string]any{"sources": refs, "governanceRevision": g}
	raw, _ := json.Marshal(body)
	hash, err := wire.CanonicalHash(raw)
	return domain.SourceManifest{ManifestHash: hash, Sources: refs, GovernanceRevision: g}, err
}
func (r *Repository) currentRefs(ctx context.Context, s domain.Scope, refs []domain.SourceRef, g domain.GovernanceRevision) ([]domain.SourceRef, error) {
	out := make([]domain.SourceRef, 0, len(refs))
	for _, ref := range refs {
		actual, err := r.readSource(ctx, s, ref.SourceID, g)
		if err != nil {
			return nil, err
		}
		if actual.SourceRevision != ref.SourceRevision || actual.ContentHash != ref.ContentHash {
			return nil, domain.ErrConflict
		}
		out = append(out, actual)
	}
	return out, nil
}
func (r *Repository) SealManifest(ctx context.Context, s domain.Scope, c domain.ManifestCommand) (domain.SourceManifest, error) {
	g, err := r.LockGovernance(ctx, s)
	if err != nil {
		return domain.SourceManifest{}, err
	}
	if err = r.lockSources(ctx, s, sourceIDs(c.Sources), false); err != nil {
		return domain.SourceManifest{}, err
	}
	refs, err := r.currentRefs(ctx, s, c.Sources, g.Revision)
	if err != nil {
		return domain.SourceManifest{}, err
	}
	manifestRevision := g.Revision
	if c.GovernanceRevision != nil {
		manifestRevision = *c.GovernanceRevision
		for i, ref := range refs {
			if ref.GovernanceRevision != c.Sources[i].GovernanceRevision {
				return domain.SourceManifest{}, domain.ErrConflict
			}
		}
		refs = append([]domain.SourceRef{}, c.Sources...)
	}
	manifest, err := makeManifest(refs, manifestRevision)
	if err != nil {
		return manifest, err
	}
	tx, _ := platform.Session(ctx)
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.manifests(tenant_id,principal_id,region,instance_id,branch_id,manifest_id,turn_id,run_id,context_hash,source_epoch,actual_manifest) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)", args(s, c.ManifestID, c.TurnID, c.RunID, c.ContextHash, manifestRevision.SourceEpoch, mustJSON(manifest))...)
	if err != nil {
		return manifest, storageError(err)
	}
	for _, ref := range refs {
		_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.manifest_sources(tenant_id,principal_id,region,instance_id,branch_id,manifest_id,source_id,source_revision) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", args(s, c.ManifestID, ref.SourceID, ref.SourceRevision)...)
		if err != nil {
			return manifest, storageError(err)
		}
	}
	_, err = tx.Exec(ctx, "UPDATE dreamecho_memory.manifests SET sealed=true WHERE "+whereScope+" AND manifest_id=$6", args(s, c.ManifestID)...)
	return manifest, storageError(err)
}
func (r *Repository) ReadManifest(ctx context.Context, s domain.Scope, id string) (domain.ManifestRecord, error) {
	g, err := r.governance(ctx, s, false)
	if err != nil {
		return domain.ManifestRecord{}, err
	}
	tx, _ := platform.Session(ctx)
	var record domain.ManifestRecord
	var raw []byte
	err = tx.QueryRow(ctx, "SELECT turn_id,run_id,context_hash,actual_manifest FROM dreamecho_memory.manifests WHERE "+whereScope+" AND manifest_id=$6 AND sealed AND actual_manifest IS NOT NULL", args(s, id)...).Scan(&record.TurnID, &record.RunID, &record.ContextHash, &raw)
	if err != nil {
		return record, storageError(err)
	}
	if json.Unmarshal(raw, &record.Manifest) != nil || r.validator == nil || r.validator.Validate("#/$defs/SourceManifest", raw) != nil {
		return domain.ManifestRecord{}, domain.ErrInvalid
	}
	expected, err := makeManifest(record.Manifest.Sources, record.Manifest.GovernanceRevision)
	if err != nil || expected.ManifestHash != record.Manifest.ManifestHash {
		return domain.ManifestRecord{}, domain.ErrInvalid
	}
	if err = r.lockSources(ctx, s, sourceIDs(record.Manifest.Sources), false); err != nil {
		return domain.ManifestRecord{}, err
	}
	refs, err := r.currentRefs(ctx, s, record.Manifest.Sources, g.Revision)
	if err != nil {
		return domain.ManifestRecord{}, err
	}
	byID := map[string]domain.SourceRef{}
	for i, ref := range refs {
		if ref != record.Manifest.Sources[i] {
			return domain.ManifestRecord{}, domain.ErrConflict
		}
		byID[ref.SourceID] = ref
	}
	rows, err := tx.Query(ctx, "SELECT source_id,source_revision FROM dreamecho_memory.manifest_sources WHERE "+whereScope+" AND manifest_id=$6 AND selection='SELECTED' ORDER BY source_id", args(s, id)...)
	if err != nil {
		return domain.ManifestRecord{}, err
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var sourceID string
		var revision uint64
		if err = rows.Scan(&sourceID, &revision); err != nil {
			return domain.ManifestRecord{}, err
		}
		if byID[sourceID].SourceRevision != revision {
			return domain.ManifestRecord{}, domain.ErrInvalid
		}
		count++
	}
	if err = rows.Err(); err != nil {
		return domain.ManifestRecord{}, err
	}
	if count != len(refs) {
		return domain.ManifestRecord{}, domain.ErrInvalid
	}
	return record, nil
}
func (r *Repository) RecordAcquisition(ctx context.Context, s domain.Scope, c domain.Acquisition) error {
	if _, err := r.LockGovernance(ctx, s); err != nil {
		return err
	}
	if err := r.lockSources(ctx, s, []string{c.SourceID}, true); err != nil {
		return err
	}
	if ref, err := r.ReadSource(ctx, s, c.SourceID); err != nil {
		return err
	} else if ref.SourceRevision != c.SourceRevision {
		return domain.ErrConflict
	}
	tx, _ := platform.Session(ctx)
	kinds := map[string]string{"initial_knowledge": "INITIAL", "witnessed": "OBSERVED", "explicitly_told": "TOLD", "approved_disclosure": "DISCLOSED"}
	_, err := tx.Exec(ctx, "INSERT INTO dreamecho_memory.acquisitions(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,acquisition_kind,event_sequence,acquired_at,observation_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)", args(s, c.AcquisitionID, c.SourceID, c.SourceRevision, c.ObserverID, c.Purpose, kinds[c.Kind], c.EventSequence, c.AcquiredAt, c.ObservationID)...)
	return storageError(err)
}
func (r *Repository) GrantSource(ctx context.Context, s domain.Scope, c domain.SourceGrant) error {
	g, err := r.LockGovernance(ctx, s)
	if err != nil {
		return err
	}
	if c.PermissionRevision != g.Revision.PermissionRevision {
		return domain.ErrConflict
	}
	if err := r.lockSources(ctx, s, []string{c.SourceID}, true); err != nil {
		return err
	}
	g, err = r.LockGovernance(ctx, s)
	if err != nil {
		return err
	}
	if c.PermissionRevision != g.Revision.PermissionRevision {
		return domain.ErrConflict
	}
	if ref, err := r.ReadSource(ctx, s, c.SourceID); err != nil {
		return err
	} else if ref.SourceRevision != c.SourceRevision {
		return domain.ErrConflict
	}
	tx, _ := platform.Session(ctx)
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.source_grants(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,permission,valid_until,permission_epoch) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)", args(s, c.GrantID, c.SourceID, c.SourceRevision, c.ObserverID, c.Purpose, c.Permission, c.ValidUntil, c.PermissionRevision)...)
	return storageError(err)
}
func (r *Repository) GrantDisclosure(ctx context.Context, s domain.Scope, c domain.DisclosureGrant) error {
	if _, err := r.LockGovernance(ctx, s); err != nil {
		return err
	}
	if err := r.lockSources(ctx, s, []string{c.SourceID}, true); err != nil {
		return err
	}
	if ref, err := r.ReadSource(ctx, s, c.SourceID); err != nil {
		return err
	} else if ref.SourceRevision != c.SourceRevision {
		return domain.ErrConflict
	}
	tx, _ := platform.Session(ctx)
	_, err := tx.Exec(ctx, "INSERT INTO dreamecho_memory.disclosure_grants(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,audience_kind,audience_id,valid_until) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,nullif($12,''),$13)", args(s, c.GrantID, c.SourceID, c.SourceRevision, c.ObserverID, c.Purpose, c.AudienceKind, c.AudienceID, c.ValidUntil)...)
	return storageError(err)
}
func components(c domain.EvidenceComponents) []domain.EvidenceComponent {
	out := []domain.EvidenceComponent{c.Claim, c.SubjectBinding}
	out = append(out, c.Corrections...)
	out = append(out, c.Negations...)
	out = append(out, c.Conditions...)
	out = append(out, c.CounterEvidence...)
	return append(out, c.TemporalLimits...)
}
func (r *Repository) PutEvidenceGroup(ctx context.Context, s domain.Scope, c domain.EvidenceGroup) error {
	g, err := r.LockGovernance(ctx, s)
	if err != nil {
		return err
	}
	if r.validator == nil {
		return domain.ErrInvalid
	}
	refsByID := map[string]domain.SourceRef{}
	for _, component := range components(c.Components) {
		expected := component.Source
		actual, alreadyRead := refsByID[expected.SourceID]
		if !alreadyRead {
			// Each source is resolved against live authority for this write.
			// Repeated components must match the same checked version.
			actual, err = r.readSource(ctx, s, expected.SourceID, g.Revision)
			if err != nil {
				return err
			}
		}
		if actual.ContentHash != expected.ContentHash || actual.SourceRevision != expected.SourceRevision {
			return domain.ErrConflict
		}
		if c.Public && !alreadyRead {
			public, e := r.publicSource(ctx, s, actual.SourceID)
			if e != nil {
				return e
			}
			if !public {
				return domain.ErrInvalid
			}
		}
		refsByID[actual.SourceID] = actual
	}
	refs := []domain.SourceRef{}
	for _, v := range refsByID {
		refs = append(refs, v)
	}
	if len(refs) > 32 {
		return domain.ErrInvalid
	}
	manifest, err := makeManifest(refs, g.Revision)
	if err != nil {
		return err
	}
	c.Components = normalizeComponents(c.Components, refsByID)
	group := groupProjection(s, c, manifest, g, publicReadScope(s, c.SceneID, c.Purpose, nil, g.Revision))
	raw, _ := json.Marshal(group)
	if err = r.validator.Validate("#/$defs/PublicEvidenceGroup", raw); err != nil {
		return domain.ErrInvalid
	}
	body, _ := json.Marshal(c.Components)
	tx, _ := platform.Session(ctx)
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.evidence_groups(tenant_id,principal_id,region,instance_id,branch_id,group_id,scene_id,observer_id,public,purpose,components,valid_from,valid_until) VALUES($1,$2,$3,$4,$5,$6,$7,nullif($8,''),$9,$10,$11,$12,$13)", args(s, c.GroupID, c.SceneID, c.ObserverID, c.Public, c.Purpose, body, c.ValidFrom, c.ValidUntil)...)
	if err != nil {
		return storageError(err)
	}
	for _, ref := range refs {
		_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.evidence_group_sources(tenant_id,principal_id,region,instance_id,branch_id,group_id,source_id,source_revision) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", args(s, c.GroupID, ref.SourceID, ref.SourceRevision)...)
		if err != nil {
			return storageError(err)
		}
	}
	return nil
}
func (r *Repository) publicSource(ctx context.Context, s domain.Scope, id string) (bool, error) {
	tx, _ := platform.Session(ctx)
	var public bool
	err := tx.QueryRow(ctx, "SELECT observer_id IS NULL FROM dreamecho_memory.sources WHERE "+whereScope+" AND source_id=$6", args(s, id)...).Scan(&public)
	return public, storageError(err)
}
func (r *Repository) AppendEvidence(ctx context.Context, s domain.Scope, groupID string, component domain.EvidenceComponent) error {
	g, err := r.LockGovernance(ctx, s)
	if err != nil {
		return err
	}
	if r.validator == nil {
		return domain.ErrInvalid
	}
	tx, _ := platform.Session(ctx)
	var c domain.EvidenceGroup
	var raw []byte
	c.GroupID = groupID
	err = tx.QueryRow(ctx, "SELECT scene_id,coalesce(observer_id,''),public,purpose,components,valid_from,valid_until FROM dreamecho_memory.evidence_groups WHERE "+whereScope+" AND group_id=$6 FOR UPDATE", args(s, groupID)...).Scan(&c.SceneID, &c.ObserverID, &c.Public, &c.Purpose, &raw, &c.ValidFrom, &c.ValidUntil)
	if err != nil {
		return storageError(err)
	}
	if json.Unmarshal(raw, &c.Components) != nil {
		return domain.ErrInvalid
	}
	ids := []string{component.Source.SourceID}
	for _, v := range components(c.Components) {
		ids = append(ids, v.Source.SourceID)
	}
	if err = r.lockSources(ctx, s, ids, true); err != nil {
		return err
	}
	actual, err := r.readSource(ctx, s, component.Source.SourceID, g.Revision)
	if err != nil {
		return err
	}
	if actual.SourceRevision != component.Source.SourceRevision || actual.ContentHash != component.Source.ContentHash {
		return domain.ErrConflict
	}
	if c.Public {
		public, e := r.publicSource(ctx, s, actual.SourceID)
		if e != nil {
			return e
		}
		if !public {
			return domain.ErrInvalid
		}
	}
	component.Source = actual
	switch component.Role {
	case "correction":
		c.Components.Corrections = append(c.Components.Corrections, component)
	case "negation":
		c.Components.Negations = append(c.Components.Negations, component)
	case "condition":
		c.Components.Conditions = append(c.Components.Conditions, component)
	case "counterexample":
		c.Components.CounterEvidence = append(c.Components.CounterEvidence, component)
	case "temporal_limit":
		c.Components.TemporalLimits = append(c.Components.TemporalLimits, component)
	default:
		return domain.ErrInvalid
	}
	refsByID := map[string]domain.SourceRef{}
	for _, v := range components(c.Components) {
		refsByID[v.Source.SourceID] = v.Source
	}
	if len(refsByID) > 32 {
		return domain.ErrInvalid
	}
	refs := []domain.SourceRef{}
	for _, v := range refsByID {
		refs = append(refs, v)
	}
	manifest, err := makeManifest(refs, g.Revision)
	if err != nil {
		return err
	}
	if r.validator.Validate("#/$defs/PublicEvidenceGroup", mustJSON(groupProjection(s, c, manifest, g, publicReadScope(s, c.SceneID, c.Purpose, nil, g.Revision)))) != nil {
		return domain.ErrInvalid
	}
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.evidence_group_sources(tenant_id,principal_id,region,instance_id,branch_id,group_id,source_id,source_revision) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING", args(s, groupID, actual.SourceID, actual.SourceRevision)...)
	if err != nil {
		return storageError(err)
	}
	_, err = tx.Exec(ctx, "UPDATE dreamecho_memory.evidence_groups SET components=$7 WHERE "+whereScope+" AND group_id=$6", args(s, groupID, mustJSON(c.Components))...)
	return storageError(err)
}
func (r *Repository) PutMemoryRecord(ctx context.Context, s domain.Scope, c domain.MemoryRecord) error {
	g, err := r.LockGovernance(ctx, s)
	if err != nil {
		return err
	}
	if !g.LearningEnabled && c.Layer != "L1" {
		return domain.ErrBlocked
	}
	if r.validator == nil || r.validator.Validate("#/$defs/MemoryRecord", c.Projection) != nil {
		return domain.ErrInvalid
	}
	var body map[string]any
	if err = json.Unmarshal(c.Projection, &body); err != nil {
		return domain.ErrInvalid
	}
	layers := map[string]string{"L1": "l1_working", "L2": "l2_session", "L3": "l3_episodic", "L4": "l4_semantic", "L5": "l5_relationship"}
	if body["memoryId"] != c.MemoryID || body["ownerPrincipalId"] != s.PrincipalID || body["observerCharacterId"] != c.ObserverID || body["layer"] != layers[c.Layer] {
		return domain.ErrInvalid
	}
	if c.SubjectKind != "STORY_PERSONA" && c.SubjectKind != "CHARACTER" {
		return domain.ErrInvalid
	}
	if fact, ok := body["fact"].(map[string]any); ok && fact["subjectKind"] != "player_persona" && fact["subjectKind"] != "character_perspective" {
		return domain.ErrInvalid
	}
	identity, _ := json.Marshal(scopeIdentity(s))
	actual, _ := json.Marshal(body["scope"])
	if string(identity) != string(actual) {
		return domain.ErrInvalid
	}
	manifestJSON, _ := json.Marshal(body["sourceManifest"])
	var manifest domain.SourceManifest
	if json.Unmarshal(manifestJSON, &manifest) != nil || len(manifest.Sources) == 0 {
		return domain.ErrInvalid
	}
	actualRefs, err := r.currentRefs(ctx, s, manifest.Sources, g.Revision)
	if err != nil {
		return err
	}
	actualByID := map[string]domain.SourceRef{}
	hasPrimary := false
	for i, ref := range actualRefs {
		if ref != manifest.Sources[i] {
			return domain.ErrConflict
		}
		actualByID[ref.SourceID] = ref
		if ref.SourceID == c.SourceID && ref.SourceRevision == c.SourceRevision {
			hasPrimary = true
		}
	}
	if !hasPrimary || !projectionSourcesMatch(body, actualByID) {
		return domain.ErrInvalid
	}
	// Lineage is declared before the final record certificates are admitted.
	// Adding an edge later would change SourceEpoch after storing the projection.
	tx, _ := platform.Session(ctx)
	for _, ref := range manifest.Sources {
		if ref.SourceID != c.SourceID {
			var declared bool
			err = tx.QueryRow(ctx, "WITH RECURSIVE ancestors(id) AS(SELECT $6::text UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.instance_id=$4 AND d.branch_id=$5) SELECT EXISTS(SELECT 1 FROM ancestors WHERE id=$7)", args(s, c.SourceID, ref.SourceID)...).Scan(&declared)
			if err != nil {
				return err
			}
			if !declared {
				return domain.ErrInvalid
			}
		}
	}
	want, err := makeManifest(manifest.Sources, manifest.GovernanceRevision)
	if err != nil || want.ManifestHash != manifest.ManifestHash {
		return domain.ErrInvalid
	}
	if c.Layer == "L1" {
		if body["runId"] != c.CommitRunID && c.CommitRunID != "" {
			return domain.ErrInvalid
		}
	}
	raw, _ := json.Marshal(map[string]any{"schemaVersion": "1", "body": body})
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.records(tenant_id,principal_id,region,instance_id,branch_id,memory_id,layer,subject_kind,subject_id,observer_id,source_id,source_revision,evidence_status,projection,event_time,valid_from,valid_until) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)", args(s, c.MemoryID, c.Layer, c.SubjectKind, c.SubjectID, c.ObserverID, c.SourceID, c.SourceRevision, c.EvidenceStatus, raw, c.EventTime, c.ValidFrom, c.ValidUntil)...)
	if err != nil {
		return storageError(err)
	}
	if c.Layer != "L1" {
		for _, ref := range manifest.Sources {
			var originTurn, originRun, kind, observer string
			err = tx.QueryRow(ctx, "SELECT s.source_kind,coalesce(o.turn_id,''),coalesce(o.run_id,''),coalesce(o.observer_id,'') FROM dreamecho_memory.sources s LEFT JOIN dreamecho_memory.source_origins o ON o.tenant_id=s.tenant_id AND o.principal_id=s.principal_id AND o.region=s.region AND o.instance_id=s.instance_id AND o.branch_id=s.branch_id AND o.source_id=s.source_id WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=$6", args(s, ref.SourceID)...).Scan(&kind, &originTurn, &originRun, &observer)
			if err != nil {
				return storageError(err)
			}
			if originTurn == "" {
				validIngress := false
				if kind == "content_playtest_projection" {
					err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins WHERE "+whereScope+" AND source_id=$6 AND projection_hash=$7 AND dreamecho_memory.source_readable(tenant_id,principal_id,region,instance_id,branch_id,source_id))", args(s, ref.SourceID, ref.ContentHash)...).Scan(&validIngress)
					if err != nil {
						return err
					}
				}
				if kind == "memory" && ref.SourceID != c.SourceID && c.Purpose != "" {
					statement, statementErr := r.storyStatementSourceCurrent(ctx, s, ref, c.ObserverID, c.Purpose)
					if statementErr != nil {
						return statementErr
					}
					if statement {
						continue
					} // Real TOLD authority: never insert a fake World source_commitment.
				}
				if ref.SourceID == c.SourceID || (kind != "event" && !validIngress) {
					return domain.ErrInvalid
				}
				continue
			}
			if ref.SourceID == c.SourceID && (originTurn != c.CommitTurnID || originRun != c.CommitRunID) {
				return domain.ErrConflict
			}
			_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.source_commitments(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,turn_id,run_id) VALUES($1,$2,$3,$4,$5,$6,nullif($7,''),$8,$9) ON CONFLICT DO NOTHING", args(s, ref.SourceID, observer, originTurn, originRun)...)
			if err != nil {
				return storageError(err)
			}
		}
		_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.committed_memory_provenance(tenant_id,principal_id,region,instance_id,branch_id,memory_id,source_id,observer_id,turn_id,run_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)", args(s, c.MemoryID, c.SourceID, c.ObserverID, c.CommitTurnID, c.CommitRunID)...)
	}
	return storageError(err)
}
func (r *Repository) PutStoryProfileFact(ctx context.Context, s domain.Scope, c domain.StoryProfileFact) error {
	g, err := r.LockGovernance(ctx, s)
	if err != nil {
		return err
	}
	if !g.LearningEnabled {
		return domain.ErrBlocked
	}
	tx, _ := platform.Session(ctx)
	var raw []byte
	err = tx.QueryRow(ctx, "SELECT projection->'body'->'fact' FROM dreamecho_memory.records WHERE "+whereScope+" AND memory_id=$6 AND layer='L4' AND observer_id=$7 AND source_id=$8 AND source_revision=$9", args(s, c.MemoryID, c.ObserverID, c.SourceID, c.SourceRevision)...).Scan(&raw)
	if err != nil {
		return storageError(err)
	}
	var fact map[string]any
	if json.Unmarshal(raw, &fact) != nil {
		return domain.ErrInvalid
	}
	kind := "player_persona"
	if c.ViewKind == "CHARACTER_PERSPECTIVE" {
		kind = "character_perspective"
	}
	if fact["factId"] != c.FactID || fact["subjectKind"] != kind || fact["facet"] != c.Facet || fact["purpose"] != c.Purpose {
		return domain.ErrInvalid
	}
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.profile_facts(tenant_id,principal_id,region,instance_id,branch_id,fact_id,memory_id,observer_id,view_kind,facet,purpose,source_id,source_revision,counterevidence_memory_id,suppression_epoch) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,nullif($14,''),$15)", args(s, c.FactID, c.MemoryID, c.ObserverID, c.ViewKind, c.Facet, c.Purpose, c.SourceID, c.SourceRevision, c.CounterEvidenceMemoryID, g.Revision.SuppressionEpoch)...)
	return storageError(err)
}
func (r *Repository) AddDependency(ctx context.Context, s domain.Scope, parent, child string) error {
	if _, err := r.LockGovernance(ctx, s); err != nil {
		return err
	}
	if err := lockLineage(ctx, s); err != nil {
		return err
	}
	if err := r.lockSources(ctx, s, []string{parent, child}, true); err != nil {
		return err
	}
	tx, _ := platform.Session(ctx)
	_, err := tx.Exec(ctx, "INSERT INTO dreamecho_memory.dependencies VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING", args(s, parent, child)...)
	return lineageError(err)
}
func (r *Repository) EraseSource(ctx context.Context, s domain.Scope, id string) error {
	if _, err := r.LockGovernance(ctx, s); err != nil {
		return err
	}
	tx, _ := platform.Session(ctx)
	var erased bool
	err := tx.QueryRow(ctx, "SELECT dreamecho_memory.erase_source($1,$2,$3,$4,$5,$6)", args(s, id)...).Scan(&erased)
	if err != nil {
		return storageError(err)
	}
	if !erased {
		return domain.ErrNotFound
	}
	return nil
}

func accountArgs(s domain.AccountScope, x ...any) []any {
	return append([]any{s.TenantID, s.PrincipalID, s.Region}, x...)
}

const whereAccount = "tenant_id=$1 AND principal_id=$2 AND region=$3"

func (r *Repository) SetAccountPreference(ctx context.Context, s domain.AccountScope, c domain.AccountPreference) error {
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	// Only explicit account commands can initialize learning, independently of any story.
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.account_governance(tenant_id,principal_id,region,learning_enabled,read_ready) VALUES($1,$2,$3,true,true) ON CONFLICT DO NOTHING", accountArgs(s)...)
	if err != nil {
		return storageError(err)
	}
	var enabled, ready bool
	err = tx.QueryRow(ctx, "SELECT learning_enabled,read_ready FROM dreamecho_memory.account_governance WHERE "+whereAccount+" FOR UPDATE", accountArgs(s)...).Scan(&enabled, &ready)
	if err != nil {
		return storageError(err)
	}
	if !enabled || !ready {
		return domain.ErrBlocked
	}
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.account_sources(tenant_id,principal_id,region,source_id,source_kind,content_hash,private_body) VALUES($1,$2,$3,$4,$5,$6,$7)", accountArgs(s, c.SourceID, c.SourceKind, c.BodyHash, c.Text)...)
	if err != nil {
		return storageError(err)
	}
	var value any
	if c.ValueKind == "TEXT" {
		value = c.TextValue
	}
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.account_preference_facts(tenant_id,principal_id,region,fact_id,source_id,source_revision,facet,purpose,value_kind,text_value,boolean_value,integer_value,evidence_status,valid_until) VALUES($1,$2,$3,$4,$5,1,$6,$7,$8,$9,$10,$11,$12,$13)", accountArgs(s, c.FactID, c.SourceID, c.Facet, c.Purpose, c.ValueKind, value, c.BooleanValue, c.IntegerValue, c.EvidenceStatus, c.ValidUntil)...)
	return storageError(err)
}
func (r *Repository) ReadAccountPreferences(ctx context.Context, s domain.AccountScope, purpose string) ([]domain.AccountFact, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return nil, err
	}
	var enabled, ready bool
	err = tx.QueryRow(ctx, "SELECT learning_enabled,read_ready FROM dreamecho_memory.account_governance WHERE "+whereAccount+" FOR SHARE", accountArgs(s)...).Scan(&enabled, &ready)
	if err != nil {
		return nil, storageError(err)
	}
	if !enabled || !ready {
		return nil, domain.ErrBlocked
	}
	rows, err := tx.Query(ctx, "SELECT fact_id,source_id,source_revision,facet,purpose,value_kind,coalesce(text_value,''),boolean_value,integer_value,evidence_status FROM dreamecho_memory.current_account_preference_facts WHERE "+whereAccount+" AND purpose=$4 ORDER BY recorded_at,fact_id", accountArgs(s, purpose)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.AccountFact{}
	for rows.Next() {
		var f domain.AccountFact
		if err = rows.Scan(&f.FactID, &f.SourceID, &f.SourceRevision, &f.Facet, &f.Purpose, &f.ValueKind, &f.TextValue, &f.BooleanValue, &f.IntegerValue, &f.EvidenceStatus); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
func (r *Repository) SuppressAccountPreference(ctx context.Context, s domain.AccountScope, c domain.AccountSuppression) error {
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.account_suppressions(tenant_id,principal_id,region,suppression_id,facet,purpose,source_id) VALUES($1,$2,$3,$4,$5,$6,nullif($7,''))", accountArgs(s, c.SuppressionID, c.Facet, c.Purpose, c.SourceID)...)
	return storageError(err)
}
