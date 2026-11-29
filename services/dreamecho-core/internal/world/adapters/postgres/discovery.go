package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"dreamecho.local/core/internal/world/application/facade"
	"dreamecho.local/core/internal/world/domain"
	"dreamecho.local/core/internal/world/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"github.com/jackc/pgx/v5"
)

var _ ports.DiscoveryRepository = (*Repository)(nil)

// CreationFingerprint binds the entire already schema-validated request. The
// operation and collection target prevent identity reuse for another command.
func CreationFingerprint(request []byte) (string, error) {
	return facade.CreationFingerprint(request)
}
func ownerArgs(s ports.OwnerScope, extra ...any) []any {
	return append([]any{s.TenantID, s.PrincipalID, s.Region}, extra...)
}

const ownerWhere = "tenant_id=$1 AND principal_id=$2 AND region=$3"
const creationColumns = "operation_type,instance_id,content_version,branch_id,initial_revision,created_at,created_at,compatibility_json,request_fingerprint"

func scanCreation(row pgx.Row, fingerprint string) (ports.CreationReceipt, error) {
	var v ports.CreationReceipt
	var actual, kind string
	err := row.Scan(&kind, &v.Instance.InstanceID, &v.Instance.ContentVersion, &v.Instance.RootBranchID, &v.Instance.Revision, &v.Instance.CreatedAt, &v.Instance.UpdatedAt, &v.CompatibilityJSON, &actual)
	if err != nil {
		return ports.CreationReceipt{}, storageError(err)
	}
	if kind != "world.create" || actual != fingerprint {
		return ports.CreationReceipt{}, ports.ErrConflict
	}
	return v, nil
}
func (r *Repository) InspectCreation(ctx context.Context, s ports.OwnerScope, key, fingerprint string) (ports.CreationReceipt, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return ports.CreationReceipt{}, err
	}
	got, err := scanCreation(tx.QueryRow(ctx, "SELECT "+creationColumns+" FROM dreamecho_world.creation_receipts WHERE "+ownerWhere+" AND idempotency_key=$4", ownerArgs(s, key)...), fingerprint)
	got.Replayed = err == nil
	return got, err
}
func (r *Repository) CreateWorld(ctx context.Context, s ports.Scope, c ports.CreationRecord) (ports.CreationReceipt, error) {
	fingerprint, err := CreationFingerprint(c.RequestJSON)
	if err != nil || fingerprint != c.RequestFingerprint {
		return ports.CreationReceipt{}, domain.ErrInvalid
	}
	var body struct {
		Content      string          `json:"publishedContentVersion"`
		Locale       string          `json:"locale"`
		Capabilities json.RawMessage `json:"clientCapabilities"`
	}
	decoder := json.NewDecoder(bytes.NewReader(c.RequestJSON))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&body); err != nil || body.Content != c.PublishedContentVersion || body.Locale != c.Locale || len(body.Capabilities) < 2 || body.Capabilities[0] != '{' {
		return ports.CreationReceipt{}, domain.ErrInvalid
	}
	if _, err = wire.CanonicalHash(c.CompatibilityJSON); err != nil {
		return ports.CreationReceipt{}, domain.ErrInvalid
	}
	var compatibility map[string]json.RawMessage
	if json.Unmarshal(c.CompatibilityJSON, &compatibility) != nil || compatibility == nil {
		return ports.CreationReceipt{}, domain.ErrInvalid
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return ports.CreationReceipt{}, err
	}
	var claimed ports.CreationReceipt
	claimed, err = scanCreation(tx.QueryRow(ctx, `INSERT INTO dreamecho_world.creation_receipts(tenant_id,principal_id,region,instance_id,branch_id,idempotency_key,request_fingerprint,content_version,locale,compatibility_json) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT(tenant_id,principal_id,operation_type,idempotency_key) DO NOTHING RETURNING `+creationColumns, args(s, c.IdempotencyKey, c.RequestFingerprint, c.PublishedContentVersion, c.Locale, c.CompatibilityJSON)...), c.RequestFingerprint)
	if errors.Is(err, ports.ErrNotFound) {
		existing, e := r.InspectCreation(ctx, ports.OwnerScope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}, c.IdempotencyKey, c.RequestFingerprint)
		// The same principal's original key in another region is deliberately not
		// visible, while global uniqueness still prevents a second admission.
		if errors.Is(e, ports.ErrNotFound) {
			return ports.CreationReceipt{}, ports.ErrConflict
		}
		return existing, e
	}
	if err != nil {
		return ports.CreationReceipt{}, err
	}
	if err = r.CreateInstance(ctx, s, "", c.State, c.Rules); err != nil {
		return ports.CreationReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_world.instance_catalog(tenant_id,principal_id,region,instance_id,branch_id,content_version,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$7)`, args(s, c.PublishedContentVersion, claimed.Instance.CreatedAt)...); err != nil {
		return ports.CreationReceipt{}, storageError(err)
	}
	if _, err = tx.Exec(ctx, "INSERT INTO dreamecho_world.branch_locators(tenant_id,principal_id,region,instance_id,branch_id) VALUES($1,$2,$3,$4,$5)", scopeArgs(s)...); err != nil {
		return ports.CreationReceipt{}, storageError(err)
	}
	return claimed, nil
}
func (r *Repository) FindWorld(ctx context.Context, s ports.OwnerScope, instanceID string) (ports.InstanceRecord, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return ports.InstanceRecord{}, err
	}
	var v ports.InstanceRecord
	err = tx.QueryRow(ctx, "SELECT instance_id,content_version,branch_id,current_revision,created_at,updated_at FROM dreamecho_world.instance_catalog WHERE "+ownerWhere+" AND instance_id=$4", ownerArgs(s, instanceID)...).Scan(&v.InstanceID, &v.ContentVersion, &v.RootBranchID, &v.Revision, &v.CreatedAt, &v.UpdatedAt)
	return v, storageError(err)
}
func (r *Repository) LocateBranch(ctx context.Context, s ports.OwnerScope, branchID string) (ports.Scope, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return ports.Scope{}, err
	}
	var v ports.Scope
	err = tx.QueryRow(ctx, "SELECT tenant_id,principal_id,region,instance_id,branch_id FROM dreamecho_world.branch_locators WHERE "+ownerWhere+" AND branch_id=$4", ownerArgs(s, branchID)...).Scan(&v.TenantID, &v.PrincipalID, &v.Region, &v.InstanceID, &v.BranchID)
	if errors.Is(err,pgx.ErrNoRows) {
		var installed bool
		if e:=tx.QueryRow(ctx,`SELECT to_regclass('dreamecho_world.branch_fork_commands')IS NOT NULL`).Scan(&installed);e!=nil{return v,e}
		if installed {err=tx.QueryRow(ctx,"SELECT tenant_id,principal_id,region,instance_id,branch_id FROM dreamecho_world.branch_fork_commands WHERE "+ownerWhere+" AND branch_id=$4",ownerArgs(s,branchID)...).Scan(&v.TenantID,&v.PrincipalID,&v.Region,&v.InstanceID,&v.BranchID)}
	}
	return v, storageError(err)
}
