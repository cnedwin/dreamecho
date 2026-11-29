package postgres

import (
	"context"
	"errors"

	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
	pg "dreamecho.local/core/platform/postgres"
)

var _ ports.ReceiptStore = (*Store)(nil)

func (s *Store) InspectOriginalQuote(ctx context.Context, scope ports.Scope, key, fingerprint string) (ports.QuoteReceipt, error) {
	tx, e := pg.Session(ctx)
	if e != nil {
		return ports.QuoteReceipt{}, e
	}
	var instance, branch, id, actual string
	e = tx.QueryRow(ctx, "SELECT instance_id,branch_id,quote_id,request_fingerprint FROM dreamecho_commerce.quote_creation_receipts WHERE "+ownerWhere+" AND operation_type='quote.create' AND idempotency_key=$4", append(ownerArgs(scope), key)...).Scan(&instance, &branch, &id, &actual)
	if e != nil {
		return ports.QuoteReceipt{}, missing(e)
	}
	if instance != scope.InstanceID || branch != scope.BranchID || actual != fingerprint {
		return ports.QuoteReceipt{}, ports.ErrConflict
	}
	quote, e := loadQuote(ctx, tx, scope, id, false)
	if e != nil {
		return ports.QuoteReceipt{}, e
	}
	quote.AcceptedTurnID = ""
	quote.AcceptedRunID = "" // The admission receipt always represents the original unaccepted quote.
	quote.IssuedAt = quote.IssuedAt.UTC()
	quote.ExpiresAt = quote.ExpiresAt.UTC()
	return ports.QuoteReceipt{Quote: quote, Replayed: true}, nil
}
func (s *Store) InsertOriginalQuote(ctx context.Context, q ports.Quote, key, fingerprint string) (ports.QuoteReceipt, error) {
	tx, e := pg.Session(ctx)
	if e != nil {
		return ports.QuoteReceipt{}, e
	}
	tag, e := tx.Exec(ctx, `INSERT INTO dreamecho_commerce.quote_creation_receipts(tenant_id,principal_id,region,instance_id,branch_id,idempotency_key,request_fingerprint,quote_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(tenant_id,principal_id,operation_type,idempotency_key) DO NOTHING`, append(scopeArgs(q.Scope), key, fingerprint, q.ID)...)
	if e != nil {
		return ports.QuoteReceipt{}, e
	}
	if tag.RowsAffected() == 0 {
		old, e := s.InspectOriginalQuote(ctx, q.Scope, key, fingerprint)
		if errors.Is(e, ports.ErrNotFound) {
			return ports.QuoteReceipt{}, ports.ErrConflict
		}
		return old, e
	}
	if e = s.CreateQuote(ctx, q); e != nil {
		return ports.QuoteReceipt{}, e
	}
	return ports.QuoteReceipt{Quote: q}, nil
}

func (s *Store) ReadWallet(ctx context.Context, owner ports.OwnerScope, curr string) (ports.WalletSnapshot, error) {
	tx, e := pg.Session(ctx)
	if e != nil {
		return ports.WalletSnapshot{}, e
	}
	scope := ports.Scope{TenantID: owner.TenantID, PrincipalID: owner.PrincipalID, Region: owner.Region}
	user, _ := accountIDs(scope, curr)
	var balance, held string
	var revision uint64
	e = tx.QueryRow(ctx, `SELECT coalesce((SELECT sum(l.units) FROM dreamecho_commerce.ledger_entries l WHERE l.tenant_id=a.tenant_id AND l.principal_id=a.principal_id AND l.region=a.region AND l.account_id=a.account_id),0)::text,coalesce((SELECT sum(h.held_units) FROM dreamecho_commerce.account_holds h WHERE h.tenant_id=a.tenant_id AND h.principal_id=a.principal_id AND h.region=a.region AND h.account_id=a.account_id),0)::text,coalesce((SELECT c.revision FROM dreamecho_commerce.wallet_clocks c WHERE c.tenant_id=a.tenant_id AND c.principal_id=a.principal_id AND c.region=a.region AND c.account_id=a.account_id),0) FROM dreamecho_commerce.accounts a WHERE a.tenant_id=$1 AND a.principal_id=$2 AND a.region=$3 AND a.account_id=$4 AND a.currency=$5 AND NOT a.allow_negative`, append(ownerArgs(scope), user, curr)...).Scan(&balance, &held, &revision)
	if e != nil {
		return ports.WalletSnapshot{}, missing(e)
	}
	b, e := domain.ParseCreditUnits(balance)
	if e != nil {
		return ports.WalletSnapshot{}, e
	}
	h, e := domain.ParseCreditUnits(held)
	if e != nil {
		return ports.WalletSnapshot{}, e
	}
	if h > b {
		return ports.WalletSnapshot{}, ports.ErrConflict
	}
	return ports.WalletSnapshot{Wallet: ports.Wallet{AccountID: user, Currency: curr, Balance: b, Held: h, Available: b - h}, Revision: revision}, nil
}
