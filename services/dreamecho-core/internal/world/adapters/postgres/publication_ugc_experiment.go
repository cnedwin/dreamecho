package postgres

import (
	"bytes"
	"context"
	worldPublicationHash "dreamecho.local/core/internal/world/adapters/publicationhash"
	"dreamecho.local/core/internal/world/application/facade"
	"dreamecho.local/core/internal/world/domain"
	"dreamecho.local/core/internal/world/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"errors"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"github.com/jackc/pgx/v5"
	"time"
)

var _ ports.ApprovedExperimentRepository = (*Repository)(nil)

func (r *Repository) InspectApprovedExperimentWorld(ctx context.Context, s ports.OwnerScope, key, fp string) (domain.ApprovedExperimentWorldReceipt, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.ApprovedExperimentWorldReceipt{}, e
	}
	var raw []byte
	var actual string
	e = tx.QueryRow(ctx, `SELECT receipt_json,request_fingerprint FROM dreamecho_world.approved_experiment_entries WHERE `+ownerWhere+` AND idempotency_key=$4`, ownerArgs(s, key)...).Scan(&raw, &actual)
	if e != nil {
		return domain.ApprovedExperimentWorldReceipt{}, storageError(e)
	}
	if actual != fp {
		return domain.ApprovedExperimentWorldReceipt{}, ports.ErrConflict
	}
	var v struct {
		OperationID, IdempotencyKey, RequestFingerprint string
		Instance                                        domain.PlaytestInstance
		EntryBinding                                    json.RawMessage
		CreatedAt                                       time.Time
	}
	if json.Unmarshal(raw, &v) != nil || v.IdempotencyKey != key || v.RequestFingerprint != fp {
		return domain.ApprovedExperimentWorldReceipt{}, domain.ErrInvalid
	}
	return domain.ApprovedExperimentWorldReceipt{OperationID: v.OperationID, IdempotencyKey: key, RequestFingerprint: fp, Instance: v.Instance, EntryBindingJSON: v.EntryBinding, JSON: raw, CreatedAt: v.CreatedAt, Replayed: true}, nil
}
func (r *Repository) ReadApprovedExperimentEntry(ctx context.Context, s ports.Scope) (domain.EntryBinding, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.EntryBinding{}, e
	}
	var b domain.EntryBinding
	e = tx.QueryRow(ctx, `SELECT 'approved_experiment',content_version,binding_hash,origin_json::text,ingress_source_id,projection_hash,binding_json FROM dreamecho_world.approved_experiment_entries WHERE `+scopeWhere, args(s)...).Scan(&b.Kind, &b.ContentVersion, &b.BindingHash, &b.OriginJSON, &b.IngressSourceID, &b.IngressContentHash, &b.JSON)
	return b, storageError(e)
}
func (r *Repository) CreateApprovedExperimentWorld(ctx context.Context, s ports.Scope, c domain.ApprovedExperimentWorldCommand) (domain.ApprovedExperimentWorldReceipt, error) {
	owner := ports.OwnerScope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}
	if old, e := r.InspectApprovedExperimentWorld(ctx, owner, c.IdempotencyKey, c.RequestFingerprint); e == nil {
		return old, nil
	} else if !errors.Is(e, ports.ErrNotFound) {
		return domain.ApprovedExperimentWorldReceipt{}, e
	}
	var origin struct {
		Kind         string
		ContentOwner struct{ TenantID, PrincipalID, Region string }
		Grant        struct {
			GrantID, ViewerPrincipalID, AuthorPrincipalID, PublicationID, PublicationHash, WorldVersionID, CompilerPolicy, ProjectionHash, ContentVersion string
			ExpiresAt                                                                                                                                     time.Time
		}
	}
	var projection struct {
		SchemaVersion, CompilerPolicy, PublicationID, PublicationHash string
		Scene                                                         struct{ SceneID string }
		Characters                                                    []struct{ CharacterID string }
	}
	var request struct {
		Locale                                                    string
		ClientCapabilities                                        json.RawMessage
		AuthorPrincipalID, PublicationID, ExpectedPublicationHash string
	}
	if json.Unmarshal(c.OriginJSON, &origin) != nil || json.Unmarshal(c.ProjectionJSON, &projection) != nil || json.Unmarshal(c.RequestJSON, &request) != nil || origin.Kind != "approved_experiment_content" || origin.Grant.GrantID != c.GrantID || origin.Grant.ViewerPrincipalID != s.PrincipalID || origin.ContentOwner.TenantID != s.TenantID || origin.ContentOwner.Region != s.Region || origin.ContentOwner.PrincipalID != origin.Grant.AuthorPrincipalID || request.AuthorPrincipalID != origin.Grant.AuthorPrincipalID || request.PublicationID != origin.Grant.PublicationID || request.ExpectedPublicationHash != origin.Grant.PublicationHash || !approvedExperimentProjectionVersion(projection.SchemaVersion, projection.CompilerPolicy) || projection.CompilerPolicy != origin.Grant.CompilerPolicy || projection.PublicationID != request.PublicationID || projection.PublicationHash != request.ExpectedPublicationHash || len(projection.Characters) < 2 || len(projection.Characters) > 10 {
		return domain.ApprovedExperimentWorldReceipt{}, domain.ErrInvalid
	}
	canonical, e := jsoncanonicalizer.Transform(c.ProjectionJSON)
	h, he := wire.CanonicalHash(c.ProjectionJSON)
	fp, fe := facade.ApprovedExperimentWorldFingerprint(c.RequestJSON, worldPublicationHash.Hasher{})
	if e != nil || he != nil || fe != nil || !bytes.Equal(canonical, c.ProjectionJSON) || h != origin.Grant.ProjectionHash || fp != c.RequestFingerprint {
		return domain.ApprovedExperimentWorldReceipt{}, domain.ErrInvalid
	}
	for i, a := range projection.Characters {
		if i > 0 && projection.Characters[i-1].CharacterID >= a.CharacterID {
			return domain.ApprovedExperimentWorldReceipt{}, domain.ErrInvalid
		}
	}
	if projection.SchemaVersion == "1" && len(projection.Characters) != 2 {
		return domain.ApprovedExperimentWorldReceipt{}, domain.ErrInvalid
	}
	state := domain.WorldState{SceneID: projection.Scene.SceneID, PresentCharacterIDs: []string{projection.Characters[0].CharacterID, projection.Characters[1].CharacterID}}
	var rules []domain.RelationshipRule
	var all []string
	if projection.SchemaVersion == "2" {
		state, rules, all, e = prepareBoundStoryState(c.ProjectionJSON, h, "2", "dreamecho.approved_experiment.public_projection.v2")
		if e != nil {
			return domain.ApprovedExperimentWorldReceipt{}, e
		}
	}
	if _, e = domain.Evaluate(state, domain.SayIntent{Text: "validate actual approved initial state"}, domain.Proposal{}, rules); e != nil {
		return domain.ApprovedExperimentWorldReceipt{}, e
	}
	binding := map[string]any{"kind": "approved_experiment", "scope": map[string]any{"tenantId": s.TenantID, "instanceId": s.InstanceID, "branchId": s.BranchID}, "principalId": s.PrincipalID, "origin": json.RawMessage(c.OriginJSON), "contentVersion": origin.Grant.ContentVersion, "ingress": map[string]any{"sourceId": c.IngressSourceID, "sourceRevision": 1, "contentHash": h}}
	bindingRaw, _ := json.Marshal(binding)
	bindingHash, e := facade.ApprovedExperimentBindingHash(bindingRaw, worldPublicationHash.Hasher{})
	if e != nil {
		return domain.ApprovedExperimentWorldReceipt{}, e
	}
	binding["bindingHash"] = bindingHash
	bindingRaw, _ = json.Marshal(binding)
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.ApprovedExperimentWorldReceipt{}, e
	}
	var created time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&created); e != nil {
		return domain.ApprovedExperimentWorldReceipt{}, e
	}
	created = created.UTC()
	instance := domain.PlaytestInstance{InstanceID: s.InstanceID, RootBranchID: s.BranchID, ContentVersion: origin.Grant.ContentVersion, CreatedAt: created}
	receipt := map[string]any{"schemaVersion": "1", "operationId": c.OperationID, "operationType": "approved_experiment.world.create", "targetId": request.AuthorPrincipalID + ":" + request.PublicationID, "idempotencyKey": c.IdempotencyKey, "requestFingerprint": fp, "instance": instance, "entryBinding": binding, "createdAt": created}
	receiptRaw, _ := json.Marshal(receipt)
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.creation_receipts(tenant_id,principal_id,region,instance_id,branch_id,operation_type,idempotency_key,request_fingerprint,content_version,locale,compatibility_json,created_at,operation_id,client_capabilities_json)VALUES($1,$2,$3,$4,$5,'approved_experiment.world.create',$6,$7,$8,$9,$10,$11,$12,$13)`, args(s, c.IdempotencyKey, fp, origin.Grant.ContentVersion, request.Locale, c.CompatibilityJSON, created, c.OperationID, request.ClientCapabilities)...)
	if e != nil {
		return domain.ApprovedExperimentWorldReceipt{}, storageError(e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.approved_experiment_entries(tenant_id,principal_id,region,instance_id,branch_id,grant_id,grant_author_principal_id,publication_id,publication_hash,world_version_id,projection_hash,content_version,ingress_source_id,creation_operation_id,binding_hash,origin_json,binding_json,receipt_json,idempotency_key,request_fingerprint,created_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)`, args(s, c.GrantID, origin.Grant.AuthorPrincipalID, request.PublicationID, request.ExpectedPublicationHash, origin.Grant.WorldVersionID, h, origin.Grant.ContentVersion, c.IngressSourceID, c.OperationID, bindingHash, c.OriginJSON, bindingRaw, receiptRaw, c.IdempotencyKey, fp, created)...)
	if e != nil {
		return domain.ApprovedExperimentWorldReceipt{}, storageError(e)
	}
	if e = r.CreateInstance(ctx, s, origin.Grant.WorldVersionID, state, rules); e != nil {
		return domain.ApprovedExperimentWorldReceipt{}, e
	}
	if projection.SchemaVersion == "2" {
		if e = r.setupStoryStateV5(ctx, s, state, all); e != nil {
			return domain.ApprovedExperimentWorldReceipt{}, e
		}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.instance_catalog(tenant_id,principal_id,region,instance_id,branch_id,content_version,created_at,updated_at)VALUES($1,$2,$3,$4,$5,$6,$7,$7)`, args(s, origin.Grant.ContentVersion, created)...); e != nil {
		return domain.ApprovedExperimentWorldReceipt{}, storageError(e)
	}
	if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.branch_locators(tenant_id,principal_id,region,instance_id,branch_id)VALUES($1,$2,$3,$4,$5)`, args(s)...); e != nil {
		return domain.ApprovedExperimentWorldReceipt{}, storageError(e)
	}
	return domain.ApprovedExperimentWorldReceipt{OperationID: c.OperationID, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: fp, Instance: instance, EntryBindingJSON: bindingRaw, JSON: receiptRaw, CreatedAt: created}, nil
}

// Distinct fallback is consulted before the existing fork/private reader. It
// does not manufacture a private entry row or weaken the old private FK.
func (r *Repository) readApprovedExperimentOrForkEntry(ctx context.Context, s ports.Scope) (domain.EntryBinding, error) {
	b, e := r.ReadApprovedExperimentEntry(ctx, s)
	if errors.Is(e, pgx.ErrNoRows) || errors.Is(e, ports.ErrNotFound) {
		return r.ReadForkEntryBinding(ctx, s)
	}
	return b, e
}
