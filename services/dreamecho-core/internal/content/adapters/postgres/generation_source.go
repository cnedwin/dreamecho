package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"github.com/jackc/pgx/v5"
)

// GenerationStore uses only the caller's UOW and the actual owner namespace.
// It never inserts a world, a profile fact, or a financial original body.
type GenerationStore struct{}

func NewGenerationStore() *GenerationStore { return &GenerationStore{} }

var _ ports.GenerationSourceStore = (*GenerationStore)(nil)

func generationRawHash(raw []byte) string {
	h := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(h[:])
}
func generationCanonical(v any) ([]byte, error) {
	raw, e := json.Marshal(v)
	if e != nil {
		return nil, e
	}
	return jsoncanonicalizer.Transform(raw)
}
func generationActorJSON(a domain.GenerationSourceActor) ([]byte, error) {
	fields:=map[string]any{"purpose": a.Purpose, "sessionEpoch": a.SessionEpoch, "authorizationVersion": a.AuthorizationVersion, "subjectExpiresAt": a.SubjectExpiresAt, "worker": a.Worker}; if a.RequiredRole=="PLAYER" { fields["requiredRole"]="PLAYER";fields["instanceId"]=a.InstanceID;fields["branchId"]=a.BranchID }; return generationCanonical(fields)
}
func generationExecutor(ctx context.Context, a domain.GenerationSourceActor) (platform.Executor, []byte, error) {
	if a.Validate() != nil {
		return nil, nil, domain.ErrGenerationSourceInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, nil, e
	}
	raw, e := generationActorJSON(a)
	if e != nil {
		return nil, nil, e
	}
	if _, e = tx.Exec(ctx, `SELECT dreamecho_content.require_generation_actor($1,$2,$3,$4::jsonb,false)`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, string(raw)); e != nil {
		return nil, nil, e
	}
	return tx, raw, nil
}
func (s *GenerationStore) LockGenerationGovernance(ctx context.Context, a domain.GenerationSourceActor, mode domain.GenerationGovernanceLock) (domain.GenerationGovernance, error) {
	var out domain.GenerationGovernance
	tx, raw, e := generationExecutor(ctx, a)
	if e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT dreamecho_commerce.performance_owner_scope_hash($1,$2,$3),dreamecho_content.lock_generation_governance($1,$2,$3,$4::jsonb,$5),clock_timestamp()`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, string(raw), string(mode)).Scan(&out.OwnerScopeHash, &out.Revision, &out.EvaluatedAt)
	out.EvaluatedAt = out.EvaluatedAt.UTC()
	return out, e
}
func (*GenerationStore) ReadGenerationClock(ctx context.Context) (time.Time, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return time.Time{}, e
	}
	var now time.Time
	e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now)
	return now.UTC(), e
}

func (s *GenerationStore) ReadGenerationSource(ctx context.Context, a domain.GenerationSourceActor, ref domain.GenerationSourceReference) (domain.GenerationSourceRecord, error) {
	var out domain.GenerationSourceRecord
	if ref.Validate() != nil {
		return out, domain.ErrGenerationSourceInvalid
	}
	g, e := s.LockGenerationGovernance(ctx, a, domain.GenerationReadLock)
	if e != nil {
		return out, e
	}
	if g.OwnerScopeHash != ref.OwnerScopeHash {
		return out, domain.ErrGenerationSourceConflict
	}
	tx, _, e := generationExecutor(ctx, a)
	if e != nil {
		return out, e
	}
	m := &out.Metadata
	m.Reference = ref
	var hash, created string
	var body, erased *string
	e = tx.QueryRow(ctx, `SELECT operation_id,source_kind,content_hash,canonical_bytes,body_json,body_state,source_epoch,owner_governance_epoch,dependency_manifest_hash,created_at_text,erased_at_text FROM dreamecho_content.generation_sources WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND source_id=$4 AND source_revision=$5`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, ref.SourceID, ref.SourceRevision).Scan(&m.OperationID, &m.Kind, &hash, &m.CanonicalBytes, &body, &m.BodyState, &m.SourceEpoch, &m.OwnerGovernanceEpoch, &m.DependencyManifestHash, &created, &erased)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.ErrGenerationSourceNotFound
	}
	if e != nil {
		return out, e
	}
	if hash != ref.ContentHash {
		return out, domain.ErrGenerationSourceConflict
	}
	out.CurrentGovernanceEpoch = g.Revision
	m.CreatedAt, e = time.Parse(time.RFC3339Nano, created)
	if e != nil {
		return out, domain.ErrGenerationSourceUnavailable
	}
	if erased != nil {
		at, e := time.Parse(time.RFC3339Nano, *erased)
		if e != nil {
			return out, domain.ErrGenerationSourceUnavailable
		}
		m.ErasedAt = &at
	}
	if _, e = tx.Exec(ctx, `SELECT dreamecho_content.check_generation_source_access($1,$2,$3,$4,$5,$6::jsonb)`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, ref.SourceID, ref.SourceRevision, string(mustGenerationActor(a))); e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT parent_kind,parent_source_id,parent_source_revision,character_asset_id,character_revision,package_id,draft_id,draft_revision,parent_content_hash,world_source_json FROM dreamecho_content.generation_source_dependencies WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND child_source_id=$4 AND child_revision=$5 ORDER BY ordinal`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, ref.SourceID, ref.SourceRevision)
	if e != nil {
		return out, e
	}
	out.Dependencies = []domain.GenerationDependencyReference{}
	for rows.Next() {
		var d domain.GenerationDependencyReference
		var source, character, pkg, draft *string
		var sourceRevision, characterRevision, draftRevision *uint64
		var h string
		var world *string
		if e = rows.Scan(&d.Kind, &source, &sourceRevision, &character, &characterRevision, &pkg, &draft, &draftRevision, &h, &world); e != nil {
			rows.Close()
			return out, e
		}
		switch d.Kind {
		case "world_delivery":
			if world==nil{rows.Close();return out,domain.ErrGenerationSourceUnavailable};d.WorldSource=json.RawMessage(*world)
		case "generation_source":
			if source == nil || sourceRevision == nil {
				rows.Close()
				return out, domain.ErrGenerationSourceUnavailable
			}
			d.Source = &domain.GenerationSourceReference{OwnerScopeHash: g.OwnerScopeHash, SourceID: *source, SourceRevision: *sourceRevision, ContentHash: h}
		case "character_revision":
			if character == nil || characterRevision == nil {
				rows.Close()
				return out, domain.ErrGenerationSourceUnavailable
			}
			d.CharacterAssetID, d.Revision, d.ContentHash = *character, *characterRevision, h
		case "world_draft_revision":
			if pkg == nil || draft == nil || draftRevision == nil {
				rows.Close()
				return out, domain.ErrGenerationSourceUnavailable
			}
			d.PackageID, d.DraftID, d.Revision, d.ContentHash = *pkg, *draft, *draftRevision, h
		default:
			rows.Close()
			return out, domain.ErrGenerationSourceUnavailable
		}
		out.Dependencies = append(out.Dependencies, d)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	deps, e := generationCanonical(out.Dependencies)
	if e != nil || domain.ValidateGenerationDependencies(out.Dependencies) != nil || generationRawHash(deps) != m.DependencyManifestHash {
		return out, domain.ErrGenerationSourceUnavailable
	}
	var closure string
	if e = tx.QueryRow(ctx, `SELECT dreamecho_content.generation_source_closure($1,$2,$3,$4,$5)::text`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, ref.SourceID, ref.SourceRevision).Scan(&closure); e != nil {
		return out, e
	}
	if len(closure) > 16777216 {
		return out, domain.ErrGenerationSourceUnavailable
	}
	var proof struct {
		Memo                json.RawMessage `json:"memo"`
		Erased              bool            `json:"erased"`
		Nodes, Edges, Depth uint64
	}
	if json.Unmarshal([]byte(closure), &proof) != nil || proof.Nodes < 1 || proof.Nodes > 4096 || proof.Edges > 65536 || proof.Depth > 64 || len(proof.Memo) > 16777216 {
		return out, domain.ErrGenerationSourceUnavailable
	}
	out.CanonicalClosureJSON, e = jsoncanonicalizer.Transform(proof.Memo)
	if e != nil || len(out.CanonicalClosureJSON) > 16777216 {
		return out, domain.ErrGenerationSourceUnavailable
	}
	out.DAGHash = generationRawHash(out.CanonicalClosureJSON)
	out.ResolvedState = domain.GenerationAvailable
	if proof.Erased {
		out.ResolvedState = domain.GenerationErased
	}
	certificate, e := generationCanonical(map[string]any{"ownerScopeHash": g.OwnerScopeHash, "reference": ref, "sourceEpoch": m.SourceEpoch, "currentGovernanceEpoch": out.CurrentGovernanceEpoch, "dagHash": out.DAGHash, "resolvedState": out.ResolvedState})
	if e != nil {
		return out, e
	}
	out.CertificateHash = generationRawHash(certificate)
	if m.BodyState == domain.GenerationAvailable && out.ResolvedState == domain.GenerationAvailable {
		if body == nil || uint64(len(*body)) != m.CanonicalBytes || generationRawHash([]byte(*body)) != hash {
			return out, domain.ErrGenerationSourceUnavailable
		}
		out.CanonicalBody = []byte(*body)
	}
	return out, nil
}

func mustGenerationActor(a domain.GenerationSourceActor) []byte {
	raw, _ := generationActorJSON(a) // Every caller passed Validate + generationExecutor.
	return raw
}
func (s *GenerationStore) WriteGenerationSource(ctx context.Context, a domain.GenerationSourceActor, w domain.GenerationSourceWrite) (domain.GenerationSourceRecord, error) {
	var out domain.GenerationSourceRecord
	if a.Purpose != "input_intake" && a.Purpose != "result_prepare" || a.Purpose == "input_intake" && w.Kind != domain.GenerationInput || a.Purpose == "result_prepare" && w.Kind != domain.GenerationResult || !domain.TypedID(w.SourceID, "gensource") || !domain.TypedID(w.OperationID, "perfop") || domain.ValidateGenerationDependencies(w.Dependencies) != nil {
		return out, domain.ErrGenerationSourceInvalid
	}
	canonical, e := jsoncanonicalizer.Transform(w.CanonicalBody)
	limit := domain.MaxGenerationInputBytes
	if w.Kind == domain.GenerationResult {
		limit = domain.MaxGenerationResultBytes
	}
	deps, de := generationCanonical(w.Dependencies)
	if e != nil || len(w.CanonicalBody) == 0 || len(w.CanonicalBody) > limit || string(canonical) != string(w.CanonicalBody) || uint64(len(canonical)) != w.CanonicalBytes || generationRawHash(canonical) != w.ContentHash || de != nil || generationRawHash(deps) != w.DependencyManifestHash {
		return out, domain.ErrGenerationSourceInvalid
	}
	g, e := s.LockGenerationGovernance(ctx, a, domain.GenerationWriteLock)
	if e != nil {
		return out, e
	}
	if g.Revision != w.ExpectedGovernanceEpoch {
		return out, domain.ErrGenerationSourceConflict
	}
	tx, raw, e := generationExecutor(ctx, a)
	if e != nil {
		return out, e
	}
	now, e := s.ReadGenerationClock(ctx)
	if e != nil {
		return out, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.generation_sources(tenant_id,principal_id,region,source_id,source_revision,owner_scope_hash,source_kind,operation_id,content_hash,canonical_bytes,body_json,body_state,source_epoch,owner_governance_epoch,dependency_manifest_hash,creation_evidence_json,created_at_text,dependencies_json)VALUES($1,$2,$3,$4,1,$5,$6,$7,$8,$9,$10,'AVAILABLE',1,$11,$12,$13,$14,$15)`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, w.SourceID, g.OwnerScopeHash, w.Kind, w.OperationID, w.ContentHash, w.CanonicalBytes, string(canonical), g.Revision+1, w.DependencyManifestHash, string(raw), now.Format(time.RFC3339Nano), string(deps))
	if e != nil {
		return out, e
	}
	for ordinal, d := range w.Dependencies {
		var source, sourceRev, character, characterRev, pkg, draft, draftRev, world any
		hash := d.ContentHash
		switch d.Kind {
		case "world_delivery":
			ref,err:=domain.DecodePlayerMediaWorldDependency(d.WorldSource);if err!=nil{return out,err};world=string(d.WorldSource);hash=ref.Source.ContentHash
		case "generation_source":
			if d.Source.OwnerScopeHash != g.OwnerScopeHash {
				return out, domain.ErrGenerationSourceConflict
			}
			source, sourceRev, hash = d.Source.SourceID, d.Source.SourceRevision, d.Source.ContentHash
		case "character_revision":
			character, characterRev = d.CharacterAssetID, d.Revision
		case "world_draft_revision":
			pkg, draft, draftRev = d.PackageID, d.DraftID, d.Revision
		}
		if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.generation_source_dependencies(tenant_id,principal_id,region,child_source_id,child_revision,ordinal,parent_kind,parent_source_id,parent_source_revision,character_asset_id,character_revision,package_id,draft_id,draft_revision,parent_content_hash,world_source_json)VALUES($1,$2,$3,$4,1,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, w.SourceID, ordinal, d.Kind, source, sourceRev, character, characterRev, pkg, draft, draftRev, hash,world); e != nil {
			return out, e
		}
	}
	return s.ReadGenerationSource(ctx, a, domain.GenerationSourceReference{OwnerScopeHash: g.OwnerScopeHash, SourceID: w.SourceID, SourceRevision: 1, ContentHash: w.ContentHash})
}

func (s *GenerationStore) EraseGenerationSource(ctx context.Context, a domain.GenerationSourceActor, w domain.GenerationSourceErase) (domain.GenerationSourceRecord, error) {
	var out domain.GenerationSourceRecord
	if a.Purpose != "erase" || w.Reference.Validate() != nil || !domain.TypedID(w.ErasureID, "erasure") {
		return out, domain.ErrGenerationSourceInvalid
	}
	g, e := s.LockGenerationGovernance(ctx, a, domain.GenerationWriteLock)
	if e != nil {
		return out, e
	}
	current, e := s.ReadGenerationSource(ctx, a, w.Reference)
	if e != nil {
		return out, e
	}
	tx, raw, e := generationExecutor(ctx, a)
	if e != nil {
		return out, e
	}
	if current.Metadata.BodyState == domain.GenerationErased {
		var id string
		e = tx.QueryRow(ctx, `SELECT erasure_id FROM dreamecho_content.generation_source_suppressions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND source_id=$4 AND source_revision=$5`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, w.Reference.SourceID, w.Reference.SourceRevision).Scan(&id)
		if e != nil || id != w.ErasureID {
			return out, domain.ErrGenerationSourceConflict
		}
		return current, nil
	}
	if g.Revision != w.ExpectedGovernanceEpoch {
		return out, domain.ErrGenerationSourceConflict
	}
	now, e := s.ReadGenerationClock(ctx)
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT set_config('dreamecho.generation.actor',$1,true)`, string(raw)); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.generation_source_suppressions(tenant_id,principal_id,region,source_id,source_revision,erasure_id,content_hash,source_epoch,owner_governance_epoch,occurred_at_text)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, w.Reference.SourceID, w.Reference.SourceRevision, w.ErasureID, w.Reference.ContentHash, current.Metadata.SourceEpoch+1, g.Revision+1, now.Format(time.RFC3339Nano)); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE dreamecho_content.generation_sources SET body_json=NULL,body_state='ERASED',source_epoch=source_epoch+1,owner_governance_epoch=$6,erased_at_text=$7 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND source_id=$4 AND source_revision=$5`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, w.Reference.SourceID, w.Reference.SourceRevision, g.Revision+1, now.Format(time.RFC3339Nano)); e != nil {
		return out, e
	}
	return s.ReadGenerationSource(ctx, a, w.Reference)
}
