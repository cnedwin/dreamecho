package postgres

import (
	"context"
	"dreamecho.local/core/internal/commerce/domain"
	platform "dreamecho.local/core/platform/postgres"
	"time"
)

func (*RetailPurchaseStore) DisplayLease(ctx context.Context, a domain.RetailActor, until time.Time, orders []string) (domain.RetailDisplayLease, error) {
	var out domain.RetailDisplayLease
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_commerce.retail_display_lease_v1($1,$2,$3,$4,$5::text[])`, retailArgs(a, until, orders)...).Scan(&raw)
	if e != nil {
		return out, retailStorageError(e)
	}
	if domain.BillingClosedJSON(raw, &out) != nil || out.SchemaVersion != "1" || out.TenantID != a.TenantID || out.OwnerPrincipalID != a.OwnerPrincipalID || out.Region != a.Region || out.MaxAgeMs < 1 || out.MaxAgeMs > 15000 || !out.ExpiresAt.After(out.IssuedAt) || out.ExpiresAt.After(until) || len(out.Checkouts) != len(orders) {
		return out, domain.ErrRetailUnavailable
	}
	return out, nil
}
