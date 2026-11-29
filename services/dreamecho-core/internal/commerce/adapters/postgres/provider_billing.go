package postgres

import (
	"context"
	"encoding/json"
	"time"

	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
	platform "dreamecho.local/core/platform/postgres"
)

type ProviderBillingUnitOfWork struct{ manager *platform.Manager }

func NewProviderBillingUnitOfWork(m *platform.Manager) *ProviderBillingUnitOfWork {
	return &ProviderBillingUnitOfWork{m}
}
func (u *ProviderBillingUnitOfWork) WithinBilling(ctx context.Context, s domain.ProviderBillingScope, fn func(context.Context) error) (ports.ProviderBillingKnowledge, error) {
	if u == nil || u.manager == nil {
		return ports.ProviderBillingNotCommitted, domain.ErrProviderBillingUnavailable
	}
	k, e := u.manager.Within(ctx, platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}, fn)
	return ports.ProviderBillingKnowledge(k), e
}

type ProviderBillingStore struct{}

func NewProviderBillingStore() *ProviderBillingStore { return &ProviderBillingStore{} }

var _ ports.ProviderBillingStore = (*ProviderBillingStore)(nil)

func billingArgs(s domain.ProviderBillingScope, extra ...any) []any {
	return append([]any{s.TenantID, s.PrincipalID, s.Region}, extra...)
}
func billingCommand(raw []byte) (ports.ProviderBillingCommand, error) {
	var v struct {
		CommandID    string                             `json:"commandId"`
		Call         domain.ProviderBillingCall         `json:"call"`
		Authority    domain.ProviderBillingAuthority    `json:"authority"`
		Phase        string                             `json:"phase"`
		Envelope     *string                            `json:"envelope"`
		EvidenceHash *string                            `json:"evidenceHash"`
		Result       *domain.ProviderBillingWriteResult `json:"result"`
		CreatedAt    time.Time                          `json:"createdAt"`
	}
	if domain.BillingClosedJSON(raw, &v) != nil || !domain.ValidProviderBillingCall(v.Call) || v.CommandID == "" || v.CreatedAt.IsZero() {
		return ports.ProviderBillingCommand{}, domain.ErrProviderBillingInvalid
	}
	v.Call.ConsumedAt = v.Call.ConsumedAt.UTC()
	out := ports.ProviderBillingCommand{CommandID: v.CommandID, Call: v.Call, Authority: v.Authority, Phase: v.Phase, Result: v.Result, CreatedAt: v.CreatedAt}
	if v.Envelope != nil {
		out.Envelope = []byte(*v.Envelope)
	}
	if v.EvidenceHash != nil {
		out.EvidenceHash = *v.EvidenceHash
	}
	return out, nil
}
func (*ProviderBillingStore) ListBillingWork(ctx context.Context, s domain.ProviderBillingScope, id string, limit int) ([]domain.ProviderBillingWork, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT principal_id,provider_call_id FROM dreamecho_commerce.list_provider_billing_work($1,$2,$3,$4)`, s.TenantID, s.Region, id, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.ProviderBillingWork{}
	for rows.Next() {
		w := domain.ProviderBillingWork{Scope: s}
		if e = rows.Scan(&w.Scope.PrincipalID, &w.ProviderCallID); e != nil {
			return nil, e
		}
		out = append(out, w)
	}
	return out, rows.Err()
}
func (*ProviderBillingStore) BeginBillingCommand(ctx context.Context, s domain.ProviderBillingScope, id, call, key string) (ports.ProviderBillingCommand, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return ports.ProviderBillingCommand{}, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_commerce.begin_provider_billing($1,$2,$3,$4,$5,$6)`, billingArgs(s, id, call, key)...).Scan(&raw)
	if e != nil {
		return ports.ProviderBillingCommand{}, e
	}
	return billingCommand(raw)
}
func (*ProviderBillingStore) ReadBillingCommand(ctx context.Context, s domain.ProviderBillingScope, id, key string) (ports.ProviderBillingCommand, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return ports.ProviderBillingCommand{}, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_commerce.read_provider_billing($1,$2,$3,$4,$5)`, billingArgs(s, id, key)...).Scan(&raw)
	if e != nil {
		return ports.ProviderBillingCommand{}, e
	}
	return billingCommand(raw)
}
func (*ProviderBillingStore) StageBillingEvidence(ctx context.Context, s domain.ProviderBillingScope, key string, v domain.VerifiedProviderBillingEvidence) error {
	if v.Hash() == "" || len(v.Envelope()) == 0 {
		return domain.ErrProviderBillingInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_commerce.stage_provider_billing($1,$2,$3,$4,$5,$6)`, billingArgs(s, key, string(v.Envelope()), v.Hash())...)
	return e
}
func (*ProviderBillingStore) ArmBillingApply(ctx context.Context, s domain.ProviderBillingScope, key string) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_commerce.arm_provider_billing($1,$2,$3,$4)`, billingArgs(s, key)...)
	return e
}
func (*ProviderBillingStore) AppendBillingEvidence(ctx context.Context, s domain.ProviderBillingScope, key string, v domain.VerifiedProviderBillingEvidence) (domain.ProviderBillingWriteResult, error) {
	var out domain.ProviderBillingWriteResult
	if v.Hash() == "" {
		return out, domain.ErrProviderBillingInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_commerce.append_provider_billing($1,$2,$3,$4,$5)`, billingArgs(s, key, v.Hash())...).Scan(&raw)
	if e == nil {
		e = json.Unmarshal(raw, &out)
	}
	return out, e
}
func (*ProviderBillingStore) FailBillingFetch(ctx context.Context, s domain.ProviderBillingScope, key string) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_commerce.fail_provider_billing($1,$2,$3,$4)`, billingArgs(s, key)...)
	return e
}
