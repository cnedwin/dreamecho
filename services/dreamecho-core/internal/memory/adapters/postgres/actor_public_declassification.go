package postgres

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

var _ ports.ActorPrivatePlanningRepository = (*Repository)(nil)

func (r *Repository) LockActorPrivatePlanningGovernance(ctx context.Context, s domain.Scope, actor, release string) (domain.Governance, error) {
	var out domain.Governance
	e := withMemoryObserver(ctx, actor, func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		var allowed bool
		if e = tx.QueryRow(ctx, `SELECT dreamecho_content.approved_actor_private_planning_current_v1($1,$2,$3,$4,$5,$6,$7)`, args(s, actor, release)...).Scan(&allowed); e != nil {
			return e
		}
		if !allowed {
			return domain.ErrBlocked
		}
		out, e = r.LockGovernance(ctx, s)
		return e
	})
	return out, e
}

func (r *Repository) CompileActorPrivatePlanning(ctx context.Context, s domain.Scope, c domain.ActorPrivateContextCommand) (domain.CompiledContext, error) {
	var result domain.CompiledContext
	e := withMemoryObserver(ctx, c.Compile.ObserverID, func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		var allowed bool
		e = tx.QueryRow(ctx, `SELECT dreamecho_content.approved_actor_private_planning_current_v1($1,$2,$3,$4,$5,$6,$7)`, args(s, c.Compile.ObserverID, c.ReleaseHash)...).Scan(&allowed)
		if e != nil {
			return e
		}
		if !allowed {
			return domain.ErrBlocked
		}
		result, e = r.Compile(ctx, s, c.Compile)
		return e
	})
	return result, e
}

func (r *Repository) SealActorPublicDeclassification(ctx context.Context, s domain.Scope, c domain.ActorPublicDeclassification) (domain.SourceRef, error) {
	var out domain.SourceRef
	canonical, e := jsoncanonicalizer.Transform(c.PublicJSON)
	if e != nil {
		return out, domain.ErrInvalid
	}
	c.PublicJSON = canonical
	e = withMemoryObserver(ctx, c.ActorCharacterID, func(ctx context.Context) error {
		if r.validator == nil || r.validator.Validate("#/$defs/ActorPublicCertificateV1", c.PublicJSON) != nil {
			return domain.ErrInvalid
		}
		if _, e := r.LockGovernance(ctx, s); e != nil {
			return e
		}
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		// Reconstruct the complete erasure closure from the actual persisted private
		// receipt, not from a caller-supplied list or a public model manifest.
		rows, e := tx.Query(ctx, `WITH RECURSIVE roots(id)AS(SELECT x->>'sourceId' FROM dreamecho_memory.context_receipts c CROSS JOIN LATERAL jsonb_array_elements(c.receipt#>'{sourceManifest,sources}')x WHERE `+`c.tenant_id=$1 AND c.principal_id=$2 AND c.region=$3 AND c.instance_id=$4 AND c.branch_id=$5 AND c.context_hash=$6 AND c.turn_id=$7 AND c.run_id=$8),ancestors(id)AS(SELECT id FROM roots UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=($1,$2,$3,$4,$5))SELECT id FROM ancestors ORDER BY id LIMIT 257`, args(s, c.PrivateContextHash, c.TurnID, c.RunID)...)
		if e != nil {
			return e
		}
		ids := []string{}
		for rows.Next() {
			var id string
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return e
			}
			ids = append(ids, id)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if len(ids) < 1 || len(ids) > 256 {
			return domain.ErrBlocked
		}
		c.ErasureDependencies = nil
		for _, id := range ids {
			ref, e := r.ReadSource(ctx, s, id)
			if e != nil {
				return e
			}
			c.ErasureDependencies = append(c.ErasureDependencies, ref)
		}
		// Retained public content follows real source/disclosure leases, not the
		// two-minute procurement/send window. Missing permissions still fail in
		// the independent deferred complete-DAG guard; a minimum is not a grant.
		e = tx.QueryRow(ctx, `SELECT least($6::timestamptz,coalesce(min(lease.valid_until),$6::timestamptz))FROM(
 SELECT g.valid_until FROM dreamecho_memory.sources x JOIN dreamecho_memory.source_grants g ON(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.source_revision)=(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id,x.revision)WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=($1,$2,$3,$4,$5)AND x.source_id=ANY($7::text[])AND x.observer_id=$8 AND g.observer_id=$8 AND g.purpose='character_response'AND g.permission IN('generation.use','private_body.read')AND g.valid_until>clock_timestamp()
 UNION ALL
 SELECT g.valid_until FROM dreamecho_memory.sources x JOIN dreamecho_memory.disclosure_grants g ON(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.source_revision)=(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id,x.revision)WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=($1,$2,$3,$4,$5)AND x.source_id=ANY($7::text[])AND x.observer_id=$8 AND g.observer_id=$8 AND g.purpose='character_response'AND g.audience_kind='PUBLIC'AND g.valid_until>clock_timestamp()AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.approved_experiment_bootstraps_v2 bootstrap WHERE(bootstrap.tenant_id,bootstrap.principal_id,bootstrap.region,bootstrap.instance_id,bootstrap.branch_id,bootstrap.observer_id,bootstrap.configuration_source_id)=(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,$8,x.source_id))
 )lease`, args(s, c.ExpiresAt, ids, c.ActorCharacterID)...).Scan(&c.ExpiresAt)
		if e != nil {
			return e
		}
		// Persist the restricted evidence first. The deferred closure independently
		// compares actual context receipt/manifest/dispatch/options/disclosure rows.
		refs, e := json.Marshal(c.ErasureDependencies)
		if e != nil {
			return e
		}
		hash, e := wire.CanonicalHash(c.PublicJSON)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.actor_public_declassifications_v1(tenant_id,principal_id,region,instance_id,branch_id,certificate_id,observer_id,scene_id,public_source_id,public_ingress_id,turn_id,run_id,dispatch_id,private_context_hash,private_manifest_hash,release_hash,role_consent_hash,disclosure_policy_hash,world_revision,fence,authority_generation,public_json,public_hash,expires_at,erasure_sources)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22::jsonb,$23,$24,$25::jsonb)`, args(s, c.CertificateID, c.ActorCharacterID, c.SceneID, c.PublicSourceID, c.PublicIngress.SourceID, c.TurnID, c.RunID, c.DispatchID, c.PrivateContextHash, c.PrivateManifestHash, c.ReleaseHash, c.RoleConsentHash, c.DisclosurePolicyHash, c.WorldRevision, c.Fence, c.AuthorityGeneration, c.PublicJSON, hash, c.ExpiresAt, refs)...)
		if e != nil {
			return storageError(e)
		}
		if _, e = r.CreateInputSource(ctx, s, domain.InputSource{SourceID: c.PublicSourceID, Kind: "event", BodyHash: hash, Text: string(c.PublicJSON)}); e != nil {
			return e
		}
		// The only read dependency is independently public Content ingress. Private
		// ancestors are retained in a different graph, unavailable to model input.
		if e = r.AddDependency(ctx, s, c.PublicIngress.SourceID, c.PublicSourceID); e != nil {
			return e
		}
		for _, ref := range c.ErasureDependencies {
			_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.actor_private_erasure_dependencies_v1(tenant_id,principal_id,region,instance_id,branch_id,certificate_id,observer_id,parent_source_id,parent_revision,parent_hash,child_source_id)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, args(s, c.CertificateID, c.ActorCharacterID, ref.SourceID, ref.SourceRevision, ref.ContentHash, c.PublicSourceID)...)
			if e != nil {
				return storageError(e)
			}
		}
		out, e = r.ReadSource(ctx, s, c.PublicSourceID)
		return e
	})
	return out, e
}
func (r *Repository) ReadActorPublicDeclassification(ctx context.Context, s domain.Scope, id string) (domain.SourceContent, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.SourceContent{}, e
	}
	var source string
	// No private provenance is projected from this read. Current source RLS plus
	// original public ingress still gates every access, including cached replay.
	e = tx.QueryRow(ctx, `SELECT public_source_id FROM dreamecho_memory.actor_public_declassification_public_v1 WHERE `+whereScope+` AND certificate_id=$6 AND expires_at>clock_timestamp()AND state='ACTIVE'`, args(s, id)...).Scan(&source)
	if e != nil {
		return domain.SourceContent{}, storageError(e)
	}
	return r.ReadSourceBody(ctx, s, source)
}
