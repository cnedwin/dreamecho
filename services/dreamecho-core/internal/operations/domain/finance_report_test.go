package domain

import (
	"testing"
	"time"
)

func syntheticFinanceReport() FinanceReport {
	start := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	return FinanceReport{SchemaVersion: "1", Purpose: FinanceReportPurpose, Basis: "current_bounded_authoritative_snapshot", IssuedAt: start, ExpiresAt: start.Add(30 * time.Second), Wallets: []FinanceWalletAggregate{{"CREDIT", 1, "9007199254740993", "7", "9007199254740986"}}, ProviderCosts: []FinanceProviderAggregate{{AmountBasis: "legacy_units", MinorExponent: nil, Currency: "USD", KnownReceipts: 1, Unknown: 2, Reconciling: 1, Disputed: 1, KnownCostUnits: "120"}}, Coverage: []FinanceSourceCoverage{{"world_provider_receipts", "known_receipts_and_pending_calls"}, {"author_generation_cost", "known_receipts_and_pending_calls"}, {"player_media_cost", "known_receipts_and_pending_calls"}}}
}

func TestFinanceReportUsesExactDecimalArithmetic(t *testing.T) {
	r := syntheticFinanceReport()
	if err := CheckFinanceReport(r, r.IssuedAt.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	r.Wallets[0].AvailableUnits = "9007199254740985"
	if CheckFinanceReport(r, r.IssuedAt.Add(time.Second)) == nil {
		t.Fatal("a one-unit mismatch beyond float precision was accepted")
	}
}

func TestFinanceReportRejectsExpiredOrReboundAuthority(t *testing.T) {
	for _, mutate := range []func(*FinanceReport){func(r *FinanceReport) { r.ExpiresAt = r.IssuedAt }, func(r *FinanceReport) { r.ExpiresAt = r.IssuedAt.Add(31 * time.Second) }, func(r *FinanceReport) { r.Purpose = "operations_inspection" }, func(r *FinanceReport) { r.Coverage[1].State = "current_authoritative_rows" }} {
		r := syntheticFinanceReport()
		mutate(&r)
		if CheckFinanceReport(r, r.IssuedAt.Add(time.Second)) == nil {
			t.Fatal("invalid authority/coverage accepted")
		}
	}
	r := syntheticFinanceReport()
	if CheckFinanceReport(r, r.ExpiresAt) == nil {
		t.Fatal("expired report accepted")
	}
}

func TestFinanceReportCannotConvertUnknownOrMergeCurrencies(t *testing.T) {
	r := syntheticFinanceReport()
	r.ProviderCosts[0].KnownReceipts = 0
	if CheckFinanceReport(r, r.IssuedAt.Add(time.Second)) == nil {
		t.Fatal("unknown calls implied actual known cost")
	}
	r.ProviderCosts[0].KnownCostUnits = "0"
	if err := CheckFinanceReport(r, r.IssuedAt.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	r.ProviderCosts = append(r.ProviderCosts, r.ProviderCosts[0])
	if CheckFinanceReport(r, r.IssuedAt.Add(time.Second)) == nil {
		t.Fatal("duplicate currency accepted")
	}
}

func TestFinanceReportRequiresWholeBoundedSnapshot(t *testing.T) {
	r := syntheticFinanceReport()
	r.Wallets = nil
	if CheckFinanceReport(r, r.IssuedAt.Add(time.Second)) == nil {
		t.Fatal("uninitialized source was treated as empty")
	}
	r = syntheticFinanceReport()
	r.ProviderCosts[0].Unknown = 25000
	if CheckFinanceReport(r, r.IssuedAt.Add(time.Second)) == nil {
		t.Fatal("oversized aggregate accepted")
	}
}
