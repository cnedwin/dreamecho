package domain

import (
	"fmt"
	"math/big"
	"regexp"
	"time"
)

const FinanceReportPurpose = "financial_reporting"

// Aggregate units remain decimal strings. The bounded 25,000-row snapshot can
// exceed the per-entry CreditUnits limit; it must never become a JS float.
var financeAggregateUnits = regexp.MustCompile(`^(0|[1-9][0-9]{0,22})$`)
var financeCurrency = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,15}$`)

type FinanceReportQuery struct {
	SchemaVersion string `json:"schemaVersion"`
}

type FinanceWalletAggregate struct {
	Currency       string `json:"currency"`
	Accounts       uint64 `json:"accounts"`
	BalanceUnits   string `json:"balanceUnits"`
	HeldUnits      string `json:"heldUnits"`
	AvailableUnits string `json:"availableUnits"`
}

type FinanceProviderAggregate struct {
	AmountBasis    string  `json:"amountBasis"`
	MinorExponent  *uint32 `json:"minorExponent"`
	Currency       string  `json:"currency"`
	KnownReceipts  uint64  `json:"knownReceipts"`
	Unknown        uint64  `json:"unknown"`
	Reconciling    uint64  `json:"reconciling"`
	Disputed       uint64  `json:"disputed"`
	KnownCostUnits string  `json:"knownCostUnits"`
}

type FinanceSourceCoverage struct {
	Family string `json:"family"`
	State  string `json:"state"`
}

type FinanceReport struct {
	SchemaVersion string                     `json:"schemaVersion"`
	Purpose       string                     `json:"purpose"`
	Basis         string                     `json:"basis"`
	IssuedAt      time.Time                  `json:"issuedAt"`
	ExpiresAt     time.Time                  `json:"expiresAt"`
	Wallets       []FinanceWalletAggregate   `json:"wallets"`
	ProviderCosts []FinanceProviderAggregate `json:"providerCosts"`
	Coverage      []FinanceSourceCoverage    `json:"coverage"`
}

// CheckFinanceReport rejects partial aggregates and cross-currency arithmetic.
// A known zero is valid only for an actually enumerated currency/source group.
func CheckFinanceReport(r FinanceReport, now time.Time) error {
	if r.SchemaVersion != "1" || r.Purpose != FinanceReportPurpose || r.Basis != "current_bounded_authoritative_snapshot" || r.IssuedAt.IsZero() || !r.IssuedAt.Before(r.ExpiresAt) || !now.Before(r.ExpiresAt) || r.ExpiresAt.Sub(r.IssuedAt) > 30*time.Second || r.IssuedAt.After(now.Add(time.Second)) || r.Wallets == nil || r.ProviderCosts == nil || len(r.Wallets) > 16 || len(r.ProviderCosts) > 64 {
		return ErrInconsistent
	}
	seen := map[string]bool{}
	var accounts, receipts uint64
	for _, w := range r.Wallets {
		if !financeCurrency.MatchString(w.Currency) || seen[w.Currency] || w.Accounts == 0 || w.Accounts > 25000 || !financeAggregateUnits.MatchString(w.BalanceUnits) || !financeAggregateUnits.MatchString(w.HeldUnits) || !financeAggregateUnits.MatchString(w.AvailableUnits) {
			return ErrInconsistent
		}
		seen[w.Currency] = true
		balance, _ := new(big.Int).SetString(w.BalanceUnits, 10)
		held, _ := new(big.Int).SetString(w.HeldUnits, 10)
		available, _ := new(big.Int).SetString(w.AvailableUnits, 10)
		if new(big.Int).Add(held, available).Cmp(balance) != 0 {
			return ErrInconsistent
		}
		accounts += w.Accounts
	}
	seen = map[string]bool{}
	providerCurrencies := map[string]bool{}
	for _, p := range r.ProviderCosts {
		scale := "unavailable"
		if p.MinorExponent != nil {
			scale = fmt.Sprint(*p.MinorExponent)
		}
		groupKey := p.Currency + "/" + p.AmountBasis + "/" + scale
		if (p.AmountBasis != "legacy_units" && p.AmountBasis != "currency_minor") || (p.AmountBasis == "legacy_units" && p.MinorExponent != nil) || (p.MinorExponent != nil && *p.MinorExponent > 9) || (p.AmountBasis == "currency_minor" && p.KnownReceipts > 0 && p.MinorExponent == nil) {
			return ErrInconsistent
		}
		if !financeCurrency.MatchString(p.Currency) || seen[groupKey] || !financeAggregateUnits.MatchString(p.KnownCostUnits) || p.KnownReceipts > 25000 || p.Unknown > 25000 || p.Reconciling > 25000 || p.Disputed > 25000 || (p.KnownReceipts == 0 && p.KnownCostUnits != "0") {
			return ErrInconsistent
		}
		seen[groupKey] = true
		providerCurrencies[p.Currency] = true
		receipts += p.KnownReceipts + p.Unknown + p.Reconciling + p.Disputed
	}
	if accounts > 25000 || receipts > 25000 || len(providerCurrencies) > 16 || len(r.Coverage) != 3 {
		return ErrInconsistent
	}
	for i, expected := range []FinanceSourceCoverage{{"world_provider_receipts", "known_receipts_and_pending_calls"}, {"author_generation_cost", "known_receipts_and_pending_calls"}, {"player_media_cost", "known_receipts_and_pending_calls"}} {
		if r.Coverage[i] != expected {
			return ErrInconsistent
		}
	}
	return nil
}
