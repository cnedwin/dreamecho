package postgres

import (
	"context"
	"dreamecho.local/core/internal/commerce/application/evidencecodec"
	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
)

type RetailPurchaseUnitOfWork struct{ manager *platform.Manager }

func NewRetailPurchaseUnitOfWork(m *platform.Manager) *RetailPurchaseUnitOfWork {
	return &RetailPurchaseUnitOfWork{m}
}
func (u *RetailPurchaseUnitOfWork) WithinRetail(ctx context.Context, a domain.RetailActor, fn func(context.Context) error) (ports.RetailKnowledge, error) {
	if u == nil || u.manager == nil || !domain.ValidRetailActor(a) {
		return ports.RetailNotCommitted, domain.ErrRetailUnavailable
	}
	k, e := u.manager.Within(ctx, platform.Scope{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region}, fn)
	return ports.RetailKnowledge(k), e
}

type RetailPurchaseStore struct{}

func NewRetailPurchaseStore() *RetailPurchaseStore { return &RetailPurchaseStore{} }

var _ ports.RetailStore = (*RetailPurchaseStore)(nil)

func retailArgs(a domain.RetailActor, v ...any) []any {
	return append([]any{a.TenantID, a.OwnerPrincipalID, a.Region}, v...)
}
func retailDecodeOrder(raw []byte) (domain.RetailOrder, error) {
	var o domain.RetailOrder
	if len(raw) == 0 || string(raw) == "null" || domain.BillingClosedJSON(raw, &o) != nil || o.SchemaVersion != "1" || o.Kind != "retail_order" || !domain.ValidRetailBinding(evidencecodec.New(), o.Binding) || o.Revision < 1 || o.CreatedAt.IsZero() {
		return o, domain.ErrRetailUnavailable
	}
	return o, nil
}
func (*RetailPurchaseStore) Catalog(ctx context.Context, a domain.RetailActor, id string) ([]domain.RetailProduct, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, retailStorageError(e)
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_commerce.retail_catalog_v1($1,$2,$3,$4)`, retailArgs(a, id)...).Scan(&raw)
	if e != nil {
		return nil, retailStorageError(e)
	}
	var out []domain.RetailProduct
	if json.Unmarshal(raw, &out) != nil || len(out) > 64 {
		return nil, domain.ErrRetailInvalid
	}
	for _, p := range out {
		if !domain.ValidRetailProduct(evidencecodec.New(), p) {
			return nil, domain.ErrRetailInvalid
		}
	}
	return out, nil
}
func (*RetailPurchaseStore) Begin(ctx context.Context, a domain.RetailActor, aid, key string, q domain.RetailCreateRequest) (domain.RetailOrder, bool, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.RetailOrder{}, false, retailStorageError(e)
	}
	body, e := domain.RetailCanonical(evidencecodec.New(), q)
	if e != nil {
		return domain.RetailOrder{}, false, retailStorageError(e)
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_commerce.retail_begin_v1($1,$2,$3,$4,$5,$6::jsonb)`, retailArgs(a, aid, key, body)...).Scan(&raw)
	if e != nil {
		return domain.RetailOrder{}, false, retailStorageError(e)
	}
	var response struct {
		Fresh bool            `json:"fresh"`
		Order json.RawMessage `json:"order"`
	}
	if domain.BillingClosedJSON(raw, &response) != nil {
		return domain.RetailOrder{}, false, domain.ErrRetailInvalid
	}
	out, e := retailDecodeOrder(response.Order)
	return out, response.Fresh, e
}

func (*RetailPurchaseStore) Read(ctx context.Context, a domain.RetailActor, id string) (domain.RetailOrder, error) {
	return retailRead(ctx, a, id, false)
}
func (*RetailPurchaseStore) Original(ctx context.Context, a domain.RetailActor, key string) (domain.RetailOrder, error) {
	return retailRead(ctx, a, key, true)
}
func retailRead(ctx context.Context, a domain.RetailActor, id string, original bool) (domain.RetailOrder, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.RetailOrder{}, retailStorageError(e)
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_commerce.retail_read_v1($1,$2,$3,$4,$5)`, retailArgs(a, id, original)...).Scan(&raw)
	if e != nil {
		return domain.RetailOrder{}, retailStorageError(e)
	}
	return retailDecodeOrder(raw)
}
func (*RetailPurchaseStore) Consume(ctx context.Context, a domain.RetailActor, id string, d domain.RetailDispatch) (domain.RetailDispatch, bool, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.RetailDispatch{}, false, retailStorageError(e)
	}
	raw, e := domain.RetailCanonical(evidencecodec.New(), d)
	if e != nil {
		return domain.RetailDispatch{}, false, retailStorageError(e)
	}
	var response []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_commerce.retail_consume_v1($1,$2,$3,$4,$5::jsonb)`, retailArgs(a, id, raw)...).Scan(&response)
	if e != nil {
		return domain.RetailDispatch{}, false, retailStorageError(e)
	}
	var out struct {
		Fresh    bool                  `json:"fresh"`
		Dispatch domain.RetailDispatch `json:"dispatch"`
	}
	if domain.BillingClosedJSON(response, &out) != nil || !domain.ValidRetailBinding(evidencecodec.New(), out.Dispatch.Binding) || out.Dispatch.Kind != d.Kind || out.Dispatch.OriginalKey != d.OriginalKey {
		return domain.RetailDispatch{}, false, domain.ErrRetailInvalid
	}
	return out.Dispatch, out.Fresh, nil
}
func (*RetailPurchaseStore) Observe(ctx context.Context, a domain.RetailActor, id string, v domain.VerifiedRetailEvidence) (domain.RetailOrder, error) {
	if domain.BillingHash(v.CanonicalEnvelope) != v.EvidenceHash {
		return domain.RetailOrder{}, domain.ErrRetailInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.RetailOrder{}, retailStorageError(e)
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_commerce.retail_observe_v1($1,$2,$3,$4,$5,$6)`, retailArgs(a, id, string(v.CanonicalEnvelope), v.EvidenceHash)...).Scan(&raw)
	if e != nil {
		return domain.RetailOrder{}, retailStorageError(e)
	}
	return retailDecodeOrder(raw)
}
func (*RetailPurchaseStore) MarkUnknown(ctx context.Context, a domain.RetailActor, id, command string) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_commerce.retail_mark_unknown_v1($1,$2,$3,$4,$5)`, retailArgs(a, id, command)...)
	return retailStorageError(e)
}

func (*RetailPurchaseStore) List(ctx context.Context, a domain.RetailActor) ([]domain.RetailOrder, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, retailStorageError(e)
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_commerce.retail_list_v1($1,$2,$3)`, retailArgs(a)...).Scan(&raw)
	if e != nil {
		return nil, retailStorageError(e)
	}
	var entries []json.RawMessage
	if json.Unmarshal(raw, &entries) != nil || len(entries) > 64 {
		return nil, domain.ErrRetailInvalid
	}
	out := []domain.RetailOrder{}
	for _, entry := range entries {
		o, e := retailDecodeOrder(entry)
		if e != nil {
			return nil, retailStorageError(e)
		}
		out = append(out, o)
	}
	return out, nil
}
