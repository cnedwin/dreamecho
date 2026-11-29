package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func cid(kind string, n int) string { return "de_" + kind + "_" + fmt.Sprintf("%026d", n) }

func TestCreditsPreserveEighteenDigitExactness(t *testing.T) {
	a, e := ParseCreditUnits("999999999999999999")
	if e != nil {
		t.Fatal(e)
	}
	b, e := a.Sub(1)
	if e != nil || b.String() != "999999999999999998" {
		t.Fatalf("lost precision: %s %v", b, e)
	}
	encoded, e := json.Marshal(a)
	if e != nil || string(encoded) != `"999999999999999999"` {
		t.Fatalf("credits were not decimal-string JSON: %s %v", encoded, e)
	}
	var decoded CreditUnits
	if e := json.Unmarshal(encoded, &decoded); e != nil || decoded != a {
		t.Fatalf("exact JSON round trip failed: %v", e)
	}
	if _, e := a.Add(1); !errors.Is(e, ErrOverflow) {
		t.Fatalf("credit range overflow accepted: %v", e)
	}
	if _, e := CreditUnits(0).Sub(1); !errors.Is(e, ErrInsufficientCredits) {
		t.Fatalf("credit underflow accepted: %v", e)
	}
}

func TestCreditsRejectNumbersFractionsSignsAndNonCanonicalDecimal(t *testing.T) {
	for _, s := range []string{"", "00", "01", "-1", "+1", "1.0", "1e3", " 1", "1 ", "1000000000000000000", "１２", "0\n"} {
		t.Run(fmt.Sprintf("%q", s), func(t *testing.T) {
			if _, e := ParseCreditUnits(s); !errors.Is(e, ErrInvalid) {
				t.Fatalf("invalid credits accepted: %q %v", s, e)
			}
		})
	}
	for _, s := range []string{`1`, `null`, `true`, `"01"`, `"-1"`, `"1000000000000000000"`} {
		t.Run("json "+s, func(t *testing.T) {
			v := CreditUnits(17)
			if e := json.Unmarshal([]byte(s), &v); e == nil {
				t.Fatalf("invalid credit JSON accepted: %s", s)
			}
			if v != 17 {
				t.Fatal("invalid JSON mutated credits")
			}
		})
	}
	if _, e := json.Marshal(CreditUnits(1000000000000000000)); e == nil {
		t.Fatal("invalid cast escaped through wire encoding")
	}
}

func TestBalancedLedgerRejectsUnbalancedDuplicateAndMixedCurrency(t *testing.T) {
	entries := []LedgerEntry{{EntryID: cid("ledgerentry", 1), AccountID: cid("wallet", 1), Currency: "CREDIT", Direction: Debit, Units: 100}, {EntryID: cid("ledgerentry", 2), AccountID: cid("wallet", 2), Currency: "CREDIT", Direction: Credit, Units: 100}}
	l, e := NewLedger(cid("ledger", 1), "CREDIT", entries)
	if e != nil {
		t.Fatal(e)
	}
	entries[0].Units = 99
	if l.Entries()[0].Units != 100 {
		t.Fatal("ledger retained mutable input slice")
	}
	copy := l.Entries()
	copy[0].Units = 1
	if l.Entries()[0].Units != 100 {
		t.Fatal("ledger exposed mutable entries")
	}
	if _, e := NewLedger(cid("ledger", 1), "CREDIT", entries); !errors.Is(e, ErrUnbalanced) {
		t.Fatalf("unbalanced ledger accepted: %v", e)
	}
	entries[0].Units = 100
	entries[1].Currency = "USD"
	if _, e := NewLedger(cid("ledger", 1), "CREDIT", entries); !errors.Is(e, ErrCurrencyMismatch) {
		t.Fatalf("cross-currency ledger accepted: %v", e)
	}
	entries[1].Currency = "CREDIT"
	entries[1].EntryID = entries[0].EntryID
	if _, e := NewLedger(cid("ledger", 1), "CREDIT", entries); !errors.Is(e, ErrDuplicateEntry) {
		t.Fatalf("duplicate posting accepted: %v", e)
	}
}

func TestLedgerBalanceCannotWrapMachineInteger(t *testing.T) {
	// Each side totals 19,999,999,999,999,999,980, beyond uint64.
	entries := make([]LedgerEntry, 0, 40)
	for n := 0; n < 40; n++ {
		direction := Debit
		if n >= 20 {
			direction = Credit
		}
		entries = append(entries, LedgerEntry{EntryID: cid("ledgerentry", n), AccountID: cid("wallet", n), Currency: "CREDIT", Direction: direction, Units: 999999999999999999})
	}
	if _, e := NewLedger(cid("ledger", 1), "CREDIT", entries); e != nil {
		t.Fatalf("exact balanced large aggregate rejected: %v", e)
	}
	entries[39].Units--
	if _, e := NewLedger(cid("ledger", 1), "CREDIT", entries); !errors.Is(e, ErrUnbalanced) {
		t.Fatalf("one-unit large imbalance lost: %v", e)
	}
}

func TestCustomerAccountCannotSpendHeldCreditsOrOverdraft(t *testing.T) {
	a, e := NewAccount(cid("wallet", 1), "CREDIT", 100, 0, false)
	if e != nil {
		t.Fatal(e)
	}
	reserved, e := a.Reserve(80)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := reserved.Reserve(21); !errors.Is(e, ErrInsufficientCredits) {
		t.Fatalf("reserved funds spent twice: %v", e)
	}
	paid, e := reserved.Capture(70)
	if e != nil {
		t.Fatal(e)
	}
	if paid.Balance() != 30 || paid.Held() != 10 || a.Balance() != 100 || a.Held() != 0 {
		t.Fatal("capture did not preserve exact immutable account values")
	}
	released, e := paid.Release(10)
	if e != nil {
		t.Fatal(e)
	}
	if released.Available() != 30 || released.Held() != 0 {
		t.Fatal("release changed balance")
	}
	if _, e := released.Capture(1); !errors.Is(e, ErrInsufficientCredits) {
		t.Fatalf("unreserved amount captured: %v", e)
	}
	if _, e := NewAccount(cid("wallet", 1), "CREDIT", -1, 0, false); e == nil {
		t.Fatal("customer overdraft accepted")
	}
}

func TestLedgerRejectsEmptyZeroAndMalformedPosting(t *testing.T) {
	for _, entries := range [][]LedgerEntry{nil, {{EntryID: cid("ledgerentry", 1), AccountID: cid("wallet", 1), Currency: "CREDIT", Direction: Debit, Units: 0}, {EntryID: cid("ledgerentry", 2), AccountID: cid("wallet", 2), Currency: "CREDIT", Direction: Credit, Units: 0}}} {
		if _, e := NewLedger(cid("ledger", 1), "CREDIT", entries); e == nil {
			t.Fatal("empty/zero transaction accepted")
		}
	}
	if _, e := NewAccount("de_wallet_"+strings.Repeat("i", 26), "CREDIT", 1, 0, false); e == nil {
		t.Fatal("invalid Crockford account accepted")
	}
}

func TestZeroValueAccountCannotBeUsedAsAuthoritativeSnapshot(t *testing.T) {
	var a Account
	for _, operation := range []func(CreditUnits) (Account, error){a.Reserve, a.Capture, a.Release} {
		if _, err := operation(0); !errors.Is(err, ErrInvalid) {
			t.Fatalf("unvalidated zero account accepted a transition: %v", err)
		}
	}
}
