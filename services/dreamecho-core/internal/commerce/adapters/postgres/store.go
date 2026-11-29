// Package postgres implements commerce persistence using the caller's shared
// scoped transaction. It has no connection pool and cannot open transactions.
package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
	pg "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
)

type Store struct{}

func New() *Store { return &Store{} }

var _ ports.Store = (*Store)(nil)

const objectWhere = "tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5"
const ownerWhere = "tenant_id=$1 AND principal_id=$2 AND region=$3"

func scopeArgs(s ports.Scope) []any {
	return []any{s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID}
}
func ownerArgs(s ports.Scope) []any { return []any{s.TenantID, s.PrincipalID, s.Region} }
func missing(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.ErrNotFound
	}
	return err
}

// StableID is deterministic for an original operation, never for a retry/fence.
// The length-delimited digest input prevents ambiguous concatenation.
func StableID(kind string, parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%d:%s", len(p), p)
	}
	encoding := base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding)
	return "de_" + kind + "_" + encoding.EncodeToString(h.Sum(nil)[:16])
}
func originalID(kind string, s ports.Scope, turn, run string) string {
	return StableID(kind, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, turn, run)
}
func accountIDs(s ports.Scope, curr string) (string, string) {
	return StableID("wallet", s.TenantID, s.PrincipalID, s.Region, curr, "user"), StableID("wallet", s.TenantID, s.PrincipalID, s.Region, curr, "clearing")
}
func bindingHash(q ports.Quote) string {
	raw := strings.Join([]string{q.Scope.TenantID, q.Scope.PrincipalID, q.Scope.Region, q.Scope.InstanceID, q.Scope.BranchID, q.Binding.ActionType, q.Binding.TargetID, q.Binding.ActionFingerprint, q.Currency, q.PriceVersion, q.Units.String()}, "\n")
	h := sha256.Sum256([]byte(raw))
	return "sha256:" + hex.EncodeToString(h[:])
}
func (s *Store) CreateQuote(ctx context.Context, q ports.Quote) error {
	tx, err := pg.Session(ctx)
	if err != nil {
		return err
	}
	args := append(scopeArgs(q.Scope), q.ID, q.Binding.ActionType, q.Binding.TargetID, q.Binding.ActionFingerprint, q.Currency, q.PriceVersion, q.Units.String(), q.IssuedAt, q.ExpiresAt, bindingHash(q))
	_, err = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.action_quotes(tenant_id,principal_id,region,instance_id,branch_id,quote_id,action_type,target_id,action_fingerprint,currency,price_version,credit_units,issued_at,expires_at,binding_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::numeric,$13,$14,$15)`, args...)
	return err
}

const quoteColumns = "quote_id,action_type,target_id,action_fingerprint,currency,price_version,credit_units::text,issued_at,expires_at,coalesce(accepted_turn_id::text,''),coalesce(accepted_run_id::text,''),binding_hash"

func loadQuote(ctx context.Context, tx pg.Executor, scope ports.Scope, id string, lock bool) (ports.Quote, error) {
	q := ports.Quote{Scope: scope}
	var units, hash string
	sql := "SELECT " + quoteColumns + " FROM dreamecho_commerce.action_quotes WHERE " + objectWhere + " AND quote_id=$6"
	if lock {
		sql += " FOR UPDATE"
	}
	err := tx.QueryRow(ctx, sql, append(scopeArgs(scope), id)...).Scan(&q.ID, &q.Binding.ActionType, &q.Binding.TargetID, &q.Binding.ActionFingerprint, &q.Currency, &q.PriceVersion, &units, &q.IssuedAt, &q.ExpiresAt, &q.AcceptedTurnID, &q.AcceptedRunID, &hash)
	if err != nil {
		return ports.Quote{}, missing(err)
	}
	q.Units, err = domain.ParseCreditUnits(units)
	if err != nil {
		return ports.Quote{}, err
	}
	if hash != bindingHash(q) {
		return ports.Quote{}, ports.ErrQuoteInvalid
	}
	return q, nil
}
func (s *Store) LoadQuote(ctx context.Context, scope ports.Scope, id string) (ports.Quote, error) {
	tx, err := pg.Session(ctx)
	if err != nil {
		return ports.Quote{}, err
	}
	// Validation pins the canonical price metadata at rank 5 for the shared UoW.
	return loadQuote(ctx, tx, scope, id, true)
}

func ensureAccounts(ctx context.Context, tx pg.Executor, scope ports.Scope, curr string) error {
	user, clearing := accountIDs(scope, curr)
	ids := []string{user, clearing}
	sort.Strings(ids)
	for _, id := range ids {
		_, err := tx.Exec(ctx, `INSERT INTO dreamecho_commerce.accounts(tenant_id,principal_id,region,account_id,currency,allow_negative) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, append(ownerArgs(scope), id, curr, id == clearing)...)
		if err != nil {
			return err
		}
	}
	return lockAccounts(ctx, tx, scope, curr, ids)
}

// Call only after all quote/content metadata locks. Every account is locked in
// (currency, account_id) order before any reservation is locked or changed.
func lockAccounts(ctx context.Context, tx pg.Executor, scope ports.Scope, curr string, ids []string) error {
	rows, err := tx.Query(ctx, `SELECT account_id,currency,allow_negative FROM dreamecho_commerce.accounts WHERE `+ownerWhere+` AND account_id::text=ANY($4::text[]) ORDER BY currency,account_id FOR UPDATE`, append(ownerArgs(scope), ids)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	user, clearing := accountIDs(scope, curr)
	n := 0
	for rows.Next() {
		var id, c string
		var negative bool
		if err = rows.Scan(&id, &c, &negative); err != nil {
			return err
		}
		if c != curr || (id != user && id != clearing) || negative != (id == clearing) {
			return ports.ErrConflict
		}
		n++
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if n != len(ids) {
		return ports.ErrNotFound
	}
	return nil
}
func wallet(ctx context.Context, tx pg.Executor, scope ports.Scope, curr string) (ports.Wallet, error) {
	user, _ := accountIDs(scope, curr)
	var balance, held string
	err := tx.QueryRow(ctx, `SELECT (SELECT coalesce(sum(units),0)::text FROM dreamecho_commerce.ledger_entries WHERE `+ownerWhere+` AND account_id=$4),(SELECT coalesce(sum(held_units),0)::text FROM dreamecho_commerce.account_holds WHERE `+ownerWhere+` AND account_id=$4)`, append(ownerArgs(scope), user)...).Scan(&balance, &held)
	if err != nil {
		return ports.Wallet{}, err
	}
	b, err := strconv.ParseInt(balance, 10, 64)
	if err != nil {
		return ports.Wallet{}, domain.ErrOverflow
	}
	h, err := domain.ParseCreditUnits(held)
	if err != nil {
		return ports.Wallet{}, err
	}
	a, err := domain.NewAccount(user, curr, b, h, false)
	if err != nil {
		return ports.Wallet{}, err
	}
	return ports.Wallet{AccountID: user, Currency: curr, Balance: domain.CreditUnits(a.Balance()), Held: a.Held(), Available: a.Available()}, nil
}
func (s *Store) Wallet(ctx context.Context, scope ports.Scope, curr string) (ports.Wallet, error) {
	tx, err := pg.Session(ctx)
	if err != nil {
		return ports.Wallet{}, err
	}
	user, _ := accountIDs(scope, curr)
	err = lockAccounts(ctx, tx, scope, curr, []string{user})
	if err != nil && !errors.Is(err, ports.ErrNotFound) {
		return ports.Wallet{}, err
	}
	return wallet(ctx, tx, scope, curr)
}

const reservationColumns = "reservation_id,turn_id,run_id,coalesce(quote_id::text,retail_quote_id::text),account_id,currency,reserved_units::text,held_units::text,captured_units::text,released_units::text,coalesce(capture_transaction_id::text,'')"

func reservation(ctx context.Context, tx pg.Executor, scope ports.Scope, turn, run string, lock bool) (ports.Reservation, error) {
	sql := "SELECT " + reservationColumns + " FROM dreamecho_commerce.reservations WHERE " + objectWhere + " AND turn_id=$6 AND run_id=$7"
	if lock {
		sql += " FOR UPDATE"
	}
	var r ports.Reservation
	var v [4]string
	err := tx.QueryRow(ctx, sql, append(scopeArgs(scope), turn, run)...).Scan(&r.ID, &r.TurnID, &r.RunID, &r.QuoteID, &r.AccountID, &r.Currency, &v[0], &v[1], &v[2], &v[3], &r.CaptureTransactionID)
	if err != nil {
		return r, missing(err)
	}
	dest := []*domain.CreditUnits{&r.Reserved, &r.Held, &r.Captured, &r.Released}
	for i, text := range v {
		*dest[i], err = domain.ParseCreditUnits(text)
		if err != nil {
			return ports.Reservation{}, err
		}
	}
	return r, nil
}
func (s *Store) Reserve(ctx context.Context, scope ports.Scope, turn, run string, quoteIDs []string, amount domain.CreditUnits) (ports.Reservation, error) {
	tx, err := pg.Session(ctx)
	if err != nil {
		return ports.Reservation{}, err
	}
	// Immutable original reservation wins even when the quote expired since its
	// first acceptance. This lookup does not acquire a lower-ranked row lock.
	existing, err := reservation(ctx, tx, scope, turn, run, false)
	if err == nil {
		if len(quoteIDs) != 1 || existing.QuoteID != quoteIDs[0] || existing.Reserved != amount {
			return ports.Reservation{}, ports.ErrConflict
		}
		return existing, nil
	}
	if !errors.Is(err, ports.ErrNotFound) {
		return ports.Reservation{}, err
	}
	if len(quoteIDs) == 0 && amount == 0 {
		return ports.Reservation{TurnID: turn, RunID: run}, nil
	}
	if len(quoteIDs) != 1 {
		return ports.Reservation{}, ports.ErrQuoteInvalid
	}
	q, err := loadQuote(ctx, tx, scope, quoteIDs[0], true)
	if err != nil {
		return ports.Reservation{}, err
	}
	var now time.Time
	if err = tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
		return ports.Reservation{}, err
	}
	if q.Units != amount || !q.ExpiresAt.After(now) || now.Before(q.IssuedAt) || (q.AcceptedTurnID != "" && (q.AcceptedTurnID != turn || q.AcceptedRunID != run)) {
		return ports.Reservation{}, ports.ErrQuoteInvalid
	}
	if err = ensureAccounts(ctx, tx, scope, q.Currency); err != nil {
		return ports.Reservation{}, err
	}
	w, err := wallet(ctx, tx, scope, q.Currency)
	if err != nil {
		return ports.Reservation{}, err
	}
	account, err := domain.NewAccount(w.AccountID, w.Currency, int64(w.Balance), w.Held, false)
	if err != nil {
		return ports.Reservation{}, err
	}
	if _, err = account.Reserve(amount); err != nil {
		return ports.Reservation{}, err
	}
	// Re-read under the final reservation lock after waiting for accounts.
	existing, err = reservation(ctx, tx, scope, turn, run, true)
	if err == nil {
		if existing.QuoteID != q.ID || existing.Reserved != amount {
			return ports.Reservation{}, ports.ErrConflict
		}
		return existing, nil
	}
	if !errors.Is(err, ports.ErrNotFound) {
		return ports.Reservation{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE dreamecho_commerce.action_quotes SET accepted_turn_id=$7,accepted_run_id=$8 WHERE `+objectWhere+` AND quote_id=$6`, append(scopeArgs(scope), q.ID, turn, run)...); err != nil {
		return ports.Reservation{}, err
	}
	r := ports.Reservation{ID: originalID("reservation", scope, turn, run), TurnID: turn, RunID: run, QuoteID: q.ID, AccountID: w.AccountID, Currency: q.Currency, Reserved: amount, Held: amount}
	_, err = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.reservations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,reservation_id,account_id,currency,reserved_units,held_units,quote_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::numeric,$11::numeric,$12)`, append(scopeArgs(scope), turn, run, r.ID, r.AccountID, r.Currency, amount.String(), q.ID)...)
	return r, err
}

func settlement(ctx context.Context, tx pg.Executor, scope ports.Scope, turn, run string) (ports.Settlement, error) {
	var st ports.Settlement
	var captured, released string
	err := tx.QueryRow(ctx, `SELECT settlement_id,coalesce(transaction_id::text,''),captured_units::text,released_units::text FROM dreamecho_commerce.user_settlements WHERE `+objectWhere+` AND turn_id=$6 AND run_id=$7`, append(scopeArgs(scope), turn, run)...).Scan(&st.ID, &st.LedgerTransactionID, &captured, &released)
	if err != nil {
		return st, missing(err)
	}
	st.Captured, err = domain.ParseCreditUnits(captured)
	if err != nil {
		return st, err
	}
	st.Released, err = domain.ParseCreditUnits(released)
	return st, err
}

// InspectReservation follows the common metadata -> sorted accounts ->
// reservation rank. The preliminary read discovers immutable keys only; it
// acquires no reservation lock. Branch and original turn must already be locked
// by the coordinator. Every returned value is copied from the scoped rows.
func (s *Store) InspectReservation(ctx context.Context, scope ports.Scope, turn, run string) (ports.Reservation, error) {
	tx, err := pg.Session(ctx)
	if err != nil {
		return ports.Reservation{}, err
	}
	retail, err := lockPlayerTurnIfAny(ctx, tx, scope, turn, run)
	if err != nil {
		return ports.Reservation{}, err
	}
	r, err := reservation(ctx, tx, scope, turn, run, false)
	if err != nil {
		return ports.Reservation{}, err
	}
	var q ports.Quote
	if retail {
		q = ports.Quote{ID: r.QuoteID, Currency: r.Currency, Units: r.Reserved, AcceptedTurnID: turn, AcceptedRunID: run}
		if err = validatePlayerTurnReservation(ctx, tx, scope, r); err != nil {
			return ports.Reservation{}, err
		}
	} else {
		q, err = loadQuote(ctx, tx, scope, r.QuoteID, true)
		if err != nil {
			return ports.Reservation{}, err
		}
		if q.AcceptedTurnID != turn || q.AcceptedRunID != run || q.Currency != r.Currency || q.Units != r.Reserved {
			return ports.Reservation{}, ports.ErrConflict
		}
	}
	user, clearing := accountIDs(scope, r.Currency)
	if r.AccountID != user {
		return ports.Reservation{}, ports.ErrConflict
	}
	if err = lockAccounts(ctx, tx, scope, r.Currency, []string{user, clearing}); err != nil {
		return ports.Reservation{}, err
	}
	locked, err := reservation(ctx, tx, scope, turn, run, true)
	if err != nil {
		return ports.Reservation{}, err
	}
	if locked.ID != r.ID || locked.QuoteID != q.ID || locked.Currency != q.Currency || locked.Reserved != q.Units || locked.AccountID != user {
		return ports.Reservation{}, ports.ErrConflict
	}
	st, err := settlement(ctx, tx, scope, turn, run)
	if err == nil {
		if st.Captured != locked.Captured || st.Released != locked.Released || st.LedgerTransactionID != locked.CaptureTransactionID {
			return ports.Reservation{}, ports.ErrConflict
		}
		locked.SettlementID = st.ID
	} else if !errors.Is(err, ports.ErrNotFound) {
		return ports.Reservation{}, err
	} else if locked.Captured != 0 || locked.CaptureTransactionID != "" {
		return ports.Reservation{}, ports.ErrConflict
	}
	return locked, nil
}
func postLedger(ctx context.Context, tx pg.Executor, scope ports.Scope, ledger domain.Ledger, key string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO dreamecho_commerce.ledger_transactions(tenant_id,principal_id,region,transaction_id,currency,operation_key) VALUES($1,$2,$3,$4,$5,$6)`, append(ownerArgs(scope), ledger.TransactionID(), ledger.Currency(), key)...); err != nil {
		return err
	}
	for _, entry := range ledger.Entries() {
		units := entry.Units.String()
		if entry.Direction == domain.Debit {
			units = "-" + units
		}
		if _, err := tx.Exec(ctx, `INSERT INTO dreamecho_commerce.ledger_entries(tenant_id,principal_id,region,transaction_id,entry_id,account_id,currency,units) VALUES($1,$2,$3,$4,$5,$6,$7,$8::numeric)`, append(ownerArgs(scope), ledger.TransactionID(), entry.EntryID, entry.AccountID, entry.Currency, units)...); err != nil {
			return err
		}
	}
	return nil
}
func transfer(scope ports.Scope, curr, id, from, to string, units domain.CreditUnits) (domain.Ledger, error) {
	return domain.NewLedger(id, curr, []domain.LedgerEntry{{EntryID: StableID("ledgerentry", id, "debit"), AccountID: from, Currency: curr, Direction: domain.Debit, Units: units}, {EntryID: StableID("ledgerentry", id, "credit"), AccountID: to, Currency: curr, Direction: domain.Credit, Units: units}})
}
func (s *Store) Settle(ctx context.Context, scope ports.Scope, turn, run string, captured domain.CreditUnits) (ports.Settlement, error) {
	tx, err := pg.Session(ctx)
	if err != nil {
		return ports.Settlement{}, err
	}
	st, err := settlement(ctx, tx, scope, turn, run)
	if err == nil {
		if st.Captured != captured {
			return ports.Settlement{}, ports.ErrConflict
		}
		return st, nil
	}
	if !errors.Is(err, ports.ErrNotFound) {
		return ports.Settlement{}, err
	}
	st = ports.Settlement{ID: originalID("settlement", scope, turn, run), Captured: captured}
	if _, err = lockPlayerTurnIfAny(ctx, tx, scope, turn, run); err != nil {
		return ports.Settlement{}, err
	}
	r, err := reservation(ctx, tx, scope, turn, run, false)
	if errors.Is(err, ports.ErrNotFound) {
		if captured != 0 {
			return ports.Settlement{}, domain.ErrInsufficientCredits
		}
	} else if err != nil {
		return ports.Settlement{}, err
	} else {
		if err = ensureAccounts(ctx, tx, scope, r.Currency); err != nil {
			return ports.Settlement{}, err
		}
		r, err = reservation(ctx, tx, scope, turn, run, true)
		if err != nil {
			return ports.Settlement{}, err
		}
		if r.Held != r.Reserved || r.Captured != 0 || r.Released != 0 {
			return ports.Settlement{}, ports.ErrConflict
		}
		st.Released, err = r.Held.Sub(captured)
		if err != nil {
			return ports.Settlement{}, err
		}
		if captured > 0 {
			w, err := wallet(ctx, tx, scope, r.Currency)
			if err != nil {
				return ports.Settlement{}, err
			}
			a, err := domain.NewAccount(w.AccountID, w.Currency, int64(w.Balance), w.Held, false)
			if err != nil {
				return ports.Settlement{}, err
			}
			if _, err = a.Capture(captured); err != nil {
				return ports.Settlement{}, err
			}
			_, clearing := accountIDs(scope, r.Currency)
			st.LedgerTransactionID = originalID("ledger", scope, turn, run)
			ledger, err := transfer(scope, r.Currency, st.LedgerTransactionID, r.AccountID, clearing, captured)
			if err != nil {
				return ports.Settlement{}, err
			}
			if err = postLedger(ctx, tx, scope, ledger, "capture:"+turn+":"+run); err != nil {
				return ports.Settlement{}, err
			}
		}
		var transaction any
		if st.LedgerTransactionID != "" {
			transaction = st.LedgerTransactionID
		}
		if _, err = tx.Exec(ctx, `UPDATE dreamecho_commerce.reservations SET held_units=0,captured_units=$8::numeric,released_units=$9::numeric,capture_transaction_id=$10 WHERE `+objectWhere+` AND turn_id=$6 AND run_id=$7`, append(scopeArgs(scope), turn, run, captured.String(), st.Released.String(), transaction)...); err != nil {
			return ports.Settlement{}, err
		}
		if captured > 0 {
			if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,receipt_id,reservation_id,transaction_id,capture_operation,captured_units) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'TURN_CAPTURE',$11::numeric)`, append(scopeArgs(scope), turn, run, st.ID, r.ID, st.LedgerTransactionID, captured.String())...); err != nil {
				return ports.Settlement{}, err
			}
		}
	}
	var transaction any
	if st.LedgerTransactionID != "" {
		transaction = st.LedgerTransactionID
	}
	_, err = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.user_settlements(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,settlement_id,captured_units,released_units,transaction_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9::numeric,$10::numeric,$11)`, append(scopeArgs(scope), turn, run, st.ID, captured.String(), st.Released.String(), transaction)...)
	return st, err
}
func (s *Store) AbortRelease(ctx context.Context, scope ports.Scope, turn, run string) (ports.ReleaseProof, error) {
	tx, err := pg.Session(ctx)
	if err != nil {
		return ports.ReleaseProof{}, err
	}
	// A stable original settlement, if present, wins before any current lease.
	if _, err = settlement(ctx, tx, scope, turn, run); err == nil {
		return ports.ReleaseProof{}, ports.ErrConflict
	} else if !errors.Is(err, ports.ErrNotFound) {
		return ports.ReleaseProof{}, err
	}
	proof := ports.ReleaseProof{OperationID: originalID("operation", scope, turn, run)}
	if _, err = lockPlayerTurnIfAny(ctx, tx, scope, turn, run); err != nil {
		return ports.ReleaseProof{}, err
	}
	r, err := reservation(ctx, tx, scope, turn, run, false)
	if errors.Is(err, ports.ErrNotFound) {
		return proof, nil
	}
	if err != nil {
		return ports.ReleaseProof{}, err
	}
	if err = lockAccounts(ctx, tx, scope, r.Currency, []string{r.AccountID}); err != nil {
		return ports.ReleaseProof{}, err
	}
	r, err = reservation(ctx, tx, scope, turn, run, true)
	if err != nil {
		return ports.ReleaseProof{}, err
	}
	if r.Captured != 0 {
		return ports.ReleaseProof{}, ports.ErrConflict
	}
	proof.ReservationID = r.ID
	proof.Reserved = r.Reserved
	proof.Released = r.Reserved
	if r.Held == 0 && r.Released == r.Reserved {
		return proof, nil
	}
	if r.Held != r.Reserved || r.Released != 0 {
		return ports.ReleaseProof{}, ports.ErrConflict
	}
	w, err := wallet(ctx, tx, scope, r.Currency)
	if err != nil {
		return ports.ReleaseProof{}, err
	}
	a, err := domain.NewAccount(w.AccountID, w.Currency, int64(w.Balance), w.Held, false)
	if err != nil {
		return ports.ReleaseProof{}, err
	}
	if _, err = a.Release(r.Held); err != nil {
		return ports.ReleaseProof{}, err
	}
	_, err = tx.Exec(ctx, `UPDATE dreamecho_commerce.reservations SET held_units=0,released_units=reserved_units WHERE `+objectWhere+` AND turn_id=$6 AND run_id=$7`, append(scopeArgs(scope), turn, run)...)
	return proof, err
}

func (s *Store) SeedDevelopmentCredits(ctx context.Context, scope ports.Scope, curr, key string, units domain.CreditUnits) (ports.Wallet, error) {
	tx, err := pg.Session(ctx)
	if err != nil {
		return ports.Wallet{}, err
	}
	if err = ensureAccounts(ctx, tx, scope, curr); err != nil {
		return ports.Wallet{}, err
	}
	id := StableID("ledger", scope.TenantID, scope.PrincipalID, scope.Region, curr, "development-fixture", key)
	var recorded string
	err = tx.QueryRow(ctx, `SELECT coalesce(sum(e.units),0)::text FROM dreamecho_commerce.ledger_transactions t JOIN dreamecho_commerce.ledger_entries e USING(tenant_id,principal_id,region,transaction_id) WHERE t.tenant_id=$1 AND t.principal_id=$2 AND t.region=$3 AND t.transaction_id=$4 AND e.units>0 GROUP BY t.transaction_id`, append(ownerArgs(scope), id)...).Scan(&recorded)
	if err == nil {
		if recorded != units.String() {
			return ports.Wallet{}, ports.ErrConflict
		}
		return wallet(ctx, tx, scope, curr)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return ports.Wallet{}, err
	}
	w, err := wallet(ctx, tx, scope, curr)
	if err != nil {
		return ports.Wallet{}, err
	}
	if _, err = w.Balance.Add(units); err != nil {
		return ports.Wallet{}, err
	}
	user, clearing := accountIDs(scope, curr)
	ledger, err := transfer(scope, curr, id, clearing, user, units)
	if err != nil {
		return ports.Wallet{}, err
	}
	if err = postLedger(ctx, tx, scope, ledger, "fixture:"+id); err != nil {
		return ports.Wallet{}, err
	}
	return wallet(ctx, tx, scope, curr)
}
