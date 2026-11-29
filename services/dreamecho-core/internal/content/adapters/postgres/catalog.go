package postgres

import (
	"context"
	"errors"
	"unicode/utf8"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
)

var _ ports.DraftCatalogStore = (*Store)(nil)

func (*Store) ListDraftCatalog(ctx context.Context, s domain.Scope, scan domain.DraftCatalogScan) (domain.DraftCatalogScanPage, error) {
	q := scan.Query
	if q.Limit < 1 || q.Limit > 32 {
		return domain.DraftCatalogScanPage{}, domain.ErrInvalid
	}
	if e := lockRead(ctx, s); e != nil {
		return domain.DraftCatalogScanPage{}, e
	}
	tx, _ := platform.Session(ctx)
	var current uint64
	e := tx.QueryRow(ctx, `SELECT sequence FROM dreamecho_content.private_draft_catalogs WHERE `+ownerWhere, args(s)...).Scan(&current)
	if errors.Is(e, pgx.ErrNoRows) {
		var exists bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_content.private_draft_snapshots WHERE `+ownerWhere+`)`, args(s)...).Scan(&exists); e != nil {
			return domain.DraftCatalogScanPage{}, e
		}
		if exists {
			return domain.DraftCatalogScanPage{}, domain.ErrDraftCatalogUnavailable
		}
	} else if e != nil {
		return domain.DraftCatalogScanPage{}, e
	}
	watermark := current
	if scan.Initialized {
		watermark = scan.Position.Watermark
		if watermark > current {
			return domain.DraftCatalogScanPage{}, domain.ErrDraftCatalogCursor
		}
	}
	page := domain.DraftCatalogScanPage{Items: []domain.DraftSummary{}, Watermark: watermark}
	if watermark == 0 {
		return page, nil
	}
	rows, e := tx.Query(ctx, `SELECT r.package_id,r.draft_id,r.revision,r.content_hash,r.etag,r.locale,b.definition_json::jsonb->>'title',r.created_at,e.creation_ordinal
FROM dreamecho_content.private_draft_catalog_entries e
JOIN dreamecho_content.draft_heads h USING(tenant_id,principal_id,region,package_id)
JOIN dreamecho_content.draft_revisions r ON r.tenant_id=h.tenant_id AND r.principal_id=h.principal_id AND r.region=h.region AND r.package_id=h.package_id AND r.revision=h.head_revision AND r.operation_id=h.head_operation_id
JOIN dreamecho_content.private_definition_bodies b ON b.tenant_id=r.tenant_id AND b.principal_id=r.principal_id AND b.region=r.region AND b.content_hash=r.content_hash
LEFT JOIN dreamecho_content.draft_suppressions g ON g.tenant_id=r.tenant_id AND g.principal_id=r.principal_id AND g.region=r.region AND g.content_hash=r.content_hash
LEFT JOIN dreamecho_content.draft_revision_suppressions z ON z.tenant_id=r.tenant_id AND z.principal_id=r.principal_id AND z.region=r.region AND z.package_id=r.package_id AND z.revision=r.revision
WHERE e.tenant_id=$1 AND e.principal_id=$2 AND e.region=$3 AND e.creation_ordinal<=$4 AND ($5=0 OR (e.creation_ordinal,e.package_id)>($5,$6)) AND b.body_state='ACTIVE' AND g.content_hash IS NULL AND z.package_id IS NULL AND dreamecho_content.generation_revision_erased_at(r.tenant_id,r.principal_id,r.region,'world_draft_revision',r.package_id,r.revision) IS NULL
ORDER BY e.creation_ordinal,e.package_id LIMIT $7`, args(s, watermark, scan.Position.LastOrdinal, scan.Position.LastPackageID, q.Limit+1)...)
	if e != nil {
		return domain.DraftCatalogScanPage{}, e
	}
	defer rows.Close()
	for rows.Next() {
		var item domain.DraftSummary
		var ordinal uint64
		if e = rows.Scan(&item.Metadata.PackageID, &item.Metadata.DraftID, &item.Metadata.Revision, &item.Metadata.ContentHash, &item.Metadata.ETag, &item.Metadata.Locale, &item.Title, &item.UpdatedAt, &ordinal); e != nil {
			return domain.DraftCatalogScanPage{}, e
		}
		if uint64(len(page.Items)) == q.Limit {
			page.HasMore = true
			break
		}
		if item.Metadata.Validate() != nil || !utf8.ValidString(item.Title) || utf8.RuneCountInString(item.Title) < 1 || utf8.RuneCountInString(item.Title) > 256 || item.UpdatedAt.IsZero() {
			return domain.DraftCatalogScanPage{}, domain.ErrInvalid
		}
		page.Items = append(page.Items, item)
		page.Last = domain.DraftCatalogPosition{Watermark: watermark, LastOrdinal: ordinal, LastPackageID: item.Metadata.PackageID}
	}
	return page, rows.Err()
}
