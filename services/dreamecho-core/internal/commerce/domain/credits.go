package domain

import (
	"encoding/json"
	"errors"
	"math/big"
	"regexp"
	"strconv"
)

const MaxCreditUnits CreditUnits = 999999999999999999

var (
	ErrInvalid             = errors.New("invalid commerce value")
	ErrOverflow            = errors.New("credit amount overflow")
	ErrInsufficientCredits = errors.New("insufficient available or held credits")
	ErrUnbalanced          = errors.New("ledger is not balanced")
	ErrCurrencyMismatch    = errors.New("ledger currency mismatch")
	ErrDuplicateEntry      = errors.New("duplicate ledger entry")
)
var creditPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,17})$`)
var idSuffixPattern = regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{26}$`)
var currencyPattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,15}$`)

func validID(value, kind string) bool {
	p := "de_" + kind + "_"
	return len(value) == len(p)+26 && value[:len(p)] == p && idSuffixPattern.MatchString(value[len(p):])
}

// CreditUnits never uses floating point. Wire encoding is a decimal string.
type CreditUnits uint64

func ParseCreditUnits(v string) (CreditUnits, error) {
	if !creditPattern.MatchString(v) {
		return 0, ErrInvalid
	}
	n, e := strconv.ParseUint(v, 10, 64)
	if e != nil {
		return 0, ErrInvalid
	}
	return CreditUnits(n), nil
}
func (v CreditUnits) String() string { return strconv.FormatUint(uint64(v), 10) }
func (v CreditUnits) Validate() error {
	if v > MaxCreditUnits {
		return ErrInvalid
	}
	return nil
}
func (v CreditUnits) Add(other CreditUnits) (CreditUnits, error) {
	if v.Validate() != nil || other.Validate() != nil {
		return 0, ErrInvalid
	}
	if other > MaxCreditUnits-v {
		return 0, ErrOverflow
	}
	return v + other, nil
}
func (v CreditUnits) Sub(other CreditUnits) (CreditUnits, error) {
	if v.Validate() != nil || other.Validate() != nil {
		return 0, ErrInvalid
	}
	if other > v {
		return 0, ErrInsufficientCredits
	}
	return v - other, nil
}
func (v CreditUnits) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(v.String())
}
func (v *CreditUnits) UnmarshalJSON(raw []byte) error {
	if v == nil || len(raw) < 2 || raw[0] != '"' {
		return ErrInvalid
	}
	var text string
	if e := json.Unmarshal(raw, &text); e != nil {
		return ErrInvalid
	}
	parsed, e := ParseCreditUnits(text)
	if e != nil {
		return e
	}
	*v = parsed
	return nil
}

type Direction string

const (
	Debit  Direction = "debit"
	Credit Direction = "credit"
)

type LedgerEntry struct {
	EntryID, AccountID, Currency string
	Direction                    Direction
	Units                        CreditUnits
}
type Ledger struct {
	transactionID, currency string
	entries                 []LedgerEntry
}

func NewLedger(transactionID, currency string, entries []LedgerEntry) (Ledger, error) {
	if !validID(transactionID, "ledger") || !currencyPattern.MatchString(currency) || len(entries) < 2 {
		return Ledger{}, ErrInvalid
	}
	// Aggregate exact amounts may exceed uint64 even though every posting has an
	// 18-digit bound; arbitrary precision prevents wrapping into a false balance.
	var sum big.Int
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if !validID(entry.EntryID, "ledgerentry") || !validID(entry.AccountID, "wallet") || entry.Units == 0 || entry.Units.Validate() != nil || (entry.Direction != Debit && entry.Direction != Credit) {
			return Ledger{}, ErrInvalid
		}
		if entry.Currency != currency {
			return Ledger{}, ErrCurrencyMismatch
		}
		if _, ok := seen[entry.EntryID]; ok {
			return Ledger{}, ErrDuplicateEntry
		}
		seen[entry.EntryID] = struct{}{}
		amount := new(big.Int).SetUint64(uint64(entry.Units))
		if entry.Direction == Debit {
			sum.Sub(&sum, amount)
		} else {
			sum.Add(&sum, amount)
		}
	}
	if sum.Sign() != 0 {
		return Ledger{}, ErrUnbalanced
	}
	return Ledger{transactionID: transactionID, currency: currency, entries: append([]LedgerEntry(nil), entries...)}, nil
}
func (l Ledger) TransactionID() string  { return l.transactionID }
func (l Ledger) Currency() string       { return l.currency }
func (l Ledger) Entries() []LedgerEntry { return append([]LedgerEntry(nil), l.entries...) }

// Account is a bounded value snapshot. Adapters lock the authoritative account
// before applying/persisting transitions; a value object cannot provide a lock.
type Account struct {
	id, currency string
	balance      int64
	held         CreditUnits
	clearing     bool
}

func NewAccount(id, currency string, balance int64, held CreditUnits, clearing bool) (Account, error) {
	if !validID(id, "wallet") || !currencyPattern.MatchString(currency) || held.Validate() != nil || balance > int64(MaxCreditUnits) || balance < -int64(MaxCreditUnits) || (!clearing && (balance < 0 || uint64(balance) < uint64(held))) || (clearing && held != 0) {
		return Account{}, ErrInvalid
	}
	return Account{id: id, currency: currency, balance: balance, held: held, clearing: clearing}, nil
}
func (a Account) Balance() int64    { return a.balance }
func (a Account) Held() CreditUnits { return a.held }
func (a Account) Available() CreditUnits {
	if a.balance < 0 || uint64(a.balance) < uint64(a.held) {
		return 0
	}
	return CreditUnits(a.balance) - a.held
}
func (a Account) Reserve(units CreditUnits) (Account, error) {
	if _, err := NewAccount(a.id, a.currency, a.balance, a.held, a.clearing); err != nil {
		return Account{}, err
	}
	if units.Validate() != nil || a.clearing {
		return Account{}, ErrInvalid
	}
	if units > a.Available() {
		return Account{}, ErrInsufficientCredits
	}
	a.held += units
	return a, nil
}
func (a Account) Capture(units CreditUnits) (Account, error) {
	if _, err := NewAccount(a.id, a.currency, a.balance, a.held, a.clearing); err != nil {
		return Account{}, err
	}
	if units.Validate() != nil || a.clearing {
		return Account{}, ErrInvalid
	}
	if units > a.held || uint64(a.balance) < uint64(units) {
		return Account{}, ErrInsufficientCredits
	}
	a.held -= units
	a.balance -= int64(units)
	return a, nil
}
func (a Account) Release(units CreditUnits) (Account, error) {
	if _, err := NewAccount(a.id, a.currency, a.balance, a.held, a.clearing); err != nil {
		return Account{}, err
	}
	if units.Validate() != nil || a.clearing {
		return Account{}, ErrInvalid
	}
	if units > a.held {
		return Account{}, ErrInsufficientCredits
	}
	a.held -= units
	return a, nil
}
