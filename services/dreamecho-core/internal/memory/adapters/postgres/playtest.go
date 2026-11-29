package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"sort"
	"time"
)

var _ ports.PlaytestRepository = (*Repository)(nil)

func ingressID(kind, seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return "de_" + kind + "_" + base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(sum[:16])
}

type ingressOrigin struct {
	Kind, GrantID       string
	IssuedGrantRevision uint64
	ContentOwner        struct{ TenantID, PrincipalID, Region string }
	Version             struct{ WorldVersionID, ProjectionHash, ContentVersion, CompilerPolicy string }
}
type ingressProjection struct {
	SchemaVersion, CompilerPolicy string
	NextScene                     struct{ SceneID string }
	Scene                         struct{ SceneID string }
	Characters                    []struct{ CharacterID string }
}

func (r *Repository) CreatePlaytestIngress(ctx context.Context, s domain.Scope, c domain.PlaytestIngressCommand) (domain.PlaytestIngress, error) {
	if r.validator == nil || r.validator.Validate("#/$defs/PrivatePlaytestContentOrigin", c.OriginJSON) != nil || r.validator.Validate("#/$defs/SupportedPublicPlaytestProjection", c.ProjectionJSON) != nil {
		return domain.PlaytestIngress{}, domain.ErrInvalid
	}
	canonical, e := jsoncanonicalizer.Transform(c.ProjectionJSON)
	if e != nil || !bytes.Equal(canonical, c.ProjectionJSON) {
		return domain.PlaytestIngress{}, domain.ErrInvalid
	}
	var origin ingressOrigin
	var projection ingressProjection
	if json.Unmarshal(c.OriginJSON, &origin) != nil || json.Unmarshal(c.ProjectionJSON, &projection) != nil || origin.ContentOwner.TenantID != s.TenantID || origin.ContentOwner.Region != s.Region || origin.ContentOwner.PrincipalID == s.PrincipalID {
		return domain.PlaytestIngress{}, domain.ErrInvalid
	}
	if projection.SchemaVersion == "5" && projection.CompilerPolicy == "dreamecho.private_playtest.public_projection.v5" {
		return r.createPlaytestIngressV5(ctx, s, c, origin, canonical)
	}
	if len(projection.Characters) != 2 || projection.Characters[0].CharacterID >= projection.Characters[1].CharacterID {
		return domain.PlaytestIngress{}, domain.ErrInvalid
	}
	sum := sha256.Sum256(canonical)
	if "sha256:"+hex.EncodeToString(sum[:]) != origin.Version.ProjectionHash {
		return domain.PlaytestIngress{}, domain.ErrConflict
	}
	if e = r.InitializeGovernance(ctx, s); e != nil {
		return domain.PlaytestIngress{}, e
	}
	if _, e = r.LockGovernance(ctx, s); e != nil {
		return domain.PlaytestIngress{}, e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.PlaytestIngress{}, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_kind,content_hash)VALUES($1,$2,$3,$4,$5,$6,'content_playtest_projection',$7)`, args(s, c.SourceID, origin.Version.ProjectionHash)...); e != nil {
		return domain.PlaytestIngress{}, storageError(e)
	}
	if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.source_bodies(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision,body)VALUES($1,$2,$3,$4,$5,$6,1,$7)`, args(s, c.SourceID, string(canonical))...); e != nil {
		return domain.PlaytestIngress{}, storageError(e)
	}
	var imported time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&imported); e != nil {
		return domain.PlaytestIngress{}, e
	}
	imported = imported.UTC()
	first, second := projection.Characters[0].CharacterID, projection.Characters[1].CharacterID
	firstObservation, secondObservation := ingressID("observation", c.SourceID+":"+first), ingressID("observation", c.SourceID+":"+second)
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.content_ingress_origins(tenant_id,principal_id,region,instance_id,branch_id,source_id,grant_author_principal_id,grant_id,world_version_id,projection_hash,content_version,creation_operation_id,origin_json,scene_id,first_character_id,second_character_id,first_observation_id,second_observation_id,imported_at,expires_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)`, args(s, c.SourceID, origin.ContentOwner.PrincipalID, origin.GrantID, origin.Version.WorldVersionID, origin.Version.ProjectionHash, origin.Version.ContentVersion, c.OperationID, c.OriginJSON, projection.Scene.SceneID, first, second, firstObservation, secondObservation, imported, c.ExpiresAt)...)
	if e != nil {
		return domain.PlaytestIngress{}, storageError(e)
	}
	for _, actor := range []string{first, second} {
		observation := firstObservation
		if actor == second {
			observation = secondObservation
		}
		for _, purpose := range []string{"story_generation", "character_response"} {
			seed := c.SourceID + ":" + actor + ":" + purpose
			if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.acquisitions(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,acquisition_kind,event_sequence,acquired_at,observation_id)VALUES($1,$2,$3,$4,$5,$6,$7,1,$8,$9,'INITIAL',0,$10,$11)`, args(s, ingressID("acquisition", seed), c.SourceID, actor, purpose, imported, observation)...); e != nil {
				return domain.PlaytestIngress{}, storageError(e)
			}
			for _, permission := range []string{"metadata.read", "generation.use"} {
				g, e := r.LockGovernance(ctx, s)
				if e != nil {
					return domain.PlaytestIngress{}, e
				}
				if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.source_grants(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,permission,valid_until,permission_epoch)VALUES($1,$2,$3,$4,$5,$6,$7,1,$8,$9,$10,$11,$12)`, args(s, ingressID("record", seed+":"+permission), c.SourceID, actor, purpose, permission, c.ExpiresAt, g.Revision.PermissionRevision)...); e != nil {
					return domain.PlaytestIngress{}, storageError(e)
				}
			}
			if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.disclosure_grants(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,audience_kind,valid_until)VALUES($1,$2,$3,$4,$5,$6,$7,1,$8,$9,'PUBLIC',$10)`, args(s, ingressID("record", seed+":disclosure"), c.SourceID, actor, purpose, c.ExpiresAt)...); e != nil {
				return domain.PlaytestIngress{}, storageError(e)
			}
		}
	}
	return r.ReadPlaytestIngress(ctx, s)
}

func (r *Repository) ReadPlaytestIngress(ctx context.Context, s domain.Scope) (domain.PlaytestIngress, error) {
	g, e := r.governance(ctx, s, false)
	if e != nil {
		return domain.PlaytestIngress{}, e
	}
	return r.readPlaytestIngress(ctx, s, g)
}
func (r *Repository) readPlaytestIngress(ctx context.Context, s domain.Scope, g domain.Governance) (domain.PlaytestIngress, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.PlaytestIngress{}, e
	}
	var out domain.PlaytestIngress
	var source, first, second string
	e = tx.QueryRow(ctx, `SELECT source_id,origin_json::text,scene_id,first_character_id,second_character_id FROM dreamecho_memory.content_ingress_origins WHERE `+whereScope, args(s)...).Scan(&source, &out.OriginJSON, &out.SceneID, &first, &second)
	if e != nil {
		if errors.Is(storageError(e),domain.ErrNotFound){return r.readForkPlaytestIngress(ctx,s,g)}
		return out, storageError(e)
	}
	out.CharacterIDs = []string{first, second}
	if e = r.lockSources(ctx, s, []string{source}, false); e != nil {
		return out, e
	}
	ref, e := r.readSource(ctx, s, source, g.Revision)
	if e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT body FROM dreamecho_memory.source_bodies WHERE `+whereScope+` AND source_id=$6 AND source_revision=1`, args(s, source)...).Scan(&out.ProjectionJSON)
	if e != nil {
		return out, storageError(e)
	}
	sum := sha256.Sum256(out.ProjectionJSON)
	if "sha256:"+hex.EncodeToString(sum[:]) != ref.ContentHash || r.validator == nil || r.validator.Validate("#/$defs/PrivatePlaytestContentOrigin", out.OriginJSON) != nil || r.validator.Validate("#/$defs/SupportedPublicPlaytestProjection", out.ProjectionJSON) != nil {
		return out, domain.ErrConflict
	}
	var projection ingressProjection
	if json.Unmarshal(out.ProjectionJSON, &projection) != nil {
		return out, domain.ErrConflict
	}
	if projection.SchemaVersion == "5" && projection.CompilerPolicy == "dreamecho.private_playtest.public_projection.v5" {
		out.CharacterIDs = make([]string, 0, len(projection.Characters))
		for _, actor := range projection.Characters {
			out.CharacterIDs = append(out.CharacterIDs, actor.CharacterID)
		}
		sort.Strings(out.CharacterIDs)
	}
	out.Source = ref
	out.Manifest, e = makeManifest([]domain.SourceRef{ref}, g.Revision)
	out.Watermark = watermark(g)
	return out, e
}
func sameCast(a, b []string) bool {
	if len(a) != 2 || len(b) != 2 {
		return false
	}
	x, y := append([]string(nil), a...), append([]string(nil), b...)
	sort.Strings(x)
	sort.Strings(y)
	return x[0] == y[0] && x[1] == y[1] && x[0] != x[1]
}

// mandatoryPlaytestProjection is discovered from immutable Memory provenance,
// never from an optional caller assertion. It cannot be dropped to fit a budget.
func (r *Repository) mandatoryPlaytestProjection(ctx context.Context, s domain.Scope, c domain.CompileCommand, g domain.Governance) (map[string]any, *domain.SourceRef, error) {
	ingress, e := r.readPlaytestIngress(ctx, s, g)
	if errors.Is(e, domain.ErrNotFound) {
		// A missing origin in an ordinary legacy branch is expected; an unreadable
		// existing ingress is a denial, not permission to compile without its body.
		tx, _ := platform.Session(ctx)
		var exists bool
		if q := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins WHERE `+whereScope+`)`, args(s)...).Scan(&exists); q != nil {
			return nil, nil, q
		}
		if !exists {
			return nil, nil, nil
		}
		return nil, nil, domain.ErrBlocked
	}
	if e != nil {
		return nil, nil, e
	}
	var currentVersion ingressProjection
	if json.Unmarshal(ingress.ProjectionJSON, &currentVersion) == nil && currentVersion.SchemaVersion == "5" && currentVersion.CompilerPolicy == "dreamecho.private_playtest.public_projection.v5" {
		return r.mandatoryCurrentPlaytestV5(ctx, s, c, ingress)
	}
	actualScene := c.SceneID == ingress.SceneID
	if !actualScene {
		var p ingressProjection
		actualScene = json.Unmarshal(ingress.ProjectionJSON, &p) == nil && p.SchemaVersion == "4" && p.CompilerPolicy == "dreamecho.private_playtest.public_projection.v4" && p.Scene.SceneID == ingress.SceneID && p.NextScene.SceneID == c.SceneID && p.NextScene.SceneID != ingress.SceneID
	}
	if c.Projection != "public" || !actualScene || !sameCast(c.ParticipantCharacterIDs, ingress.CharacterIDs) || !sameCast(c.World.VisibleCharacterIDs, ingress.CharacterIDs) {
		return nil, nil, domain.ErrInvalid
	}
	allowed, e := r.eligible(ctx, s, ingress.Source, c)
	if e != nil {
		return nil, nil, e
	}
	if !allowed {
		return nil, nil, domain.ErrBlocked
	}
	tx, _ := platform.Session(ctx)
	for _, actor := range c.ParticipantCharacterIDs {
		var read bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.source_grants WHERE `+whereScope+` AND source_id=$6 AND source_revision=1 AND observer_id=$7 AND purpose=$8 AND permission='metadata.read' AND valid_until>clock_timestamp())`, args(s, ingress.Source.SourceID, actor, c.Purpose)...).Scan(&read)
		if e != nil {
			return nil, nil, e
		}
		if !read {
			return nil, nil, domain.ErrBlocked
		}
	}
	projected := map[string]any{"origin": json.RawMessage(ingress.OriginJSON), "sourceKind": "content_playtest_projection", "ingressSource": ingress.Source, "projection": json.RawMessage(ingress.ProjectionJSON)}
	if r.validator.Validate("#/$defs/PlaytestContextProjection", mustJSON(projected)) != nil {
		return nil, nil, domain.ErrInvalid
	}
	ref := ingress.Source
	return projected, &ref, nil
}
