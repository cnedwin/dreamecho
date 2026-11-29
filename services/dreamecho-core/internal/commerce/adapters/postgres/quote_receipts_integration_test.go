//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"dreamecho.local/core/internal/commerce/application/facade"
	pg "dreamecho.local/core/platform/postgres"
)

func issueCommand(t *testing.T, f *fixture) facade.QuoteIssue {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"action": map[string]any{"branchId": f.scope.BranchID, "intent": map[string]any{"kind": "say", "text": "hello"}, "expectedWorldRevision": 0}})
	fingerprint, err := facade.QuoteRequestFingerprint(raw)
	if err != nil {
		t.Fatal(err)
	}
	action, err := facade.QuoteActionFingerprint(raw)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	return facade.QuoteIssue{IdempotencyKey: "quote_original_key_0001", RequestFingerprint: fingerprint, RequestJSON: raw, Binding: facade.ActionBinding{ActionType: "TURN", TargetID: f.scope.BranchID, ActionFingerprint: action}, Price: facade.PinnedPrice{Currency: "CREDIT", Version: "sha256:" + strings.Repeat("b", 64), Units: 1, ExpiresAt: now.Add(time.Hour)}, Now: now}
}

func TestQuoteOriginalConcurrentAndRegionBoundaries(t *testing.T) {
	f := newFixture(t, "quote-concurrent")
	c := issueCommand(t, f)
	type result struct {
		receipt facade.QuoteReceipt
		err     error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	var ready sync.WaitGroup
	ready.Add(2)
	for n := 0; n < 2; n++ {
		go func() {
			ready.Done()
			<-start
			var got facade.QuoteReceipt
			_, e := f.manager.Within(context.Background(), f.scopePG(), func(ctx context.Context) error {
				var err error
				got, err = f.api.IssueOriginalQuote(ctx, f.scope, c)
				return err
			})
			results <- result{got, e}
		}()
	}
	ready.Wait()
	close(start)
	first, second := <-results, <-results
	if first.err != nil || second.err != nil {
		t.Fatalf("concurrentoriginalquotes: %v %v", first.err, second.err)
	}
	if first.receipt.Replayed == second.receipt.Replayed || first.receipt.Quote != second.receipt.Quote {
		t.Fatalf("duplicatequote admission: %+v %+v", first.receipt, second.receipt)
	}
	otherScope := f.scope
	otherScope.Region = "another-quote-region"
	pgscope := f.scopePG()
	pgscope.Region = otherScope.Region
	_, err := f.manager.Within(context.Background(), pgscope, func(ctx context.Context) error { _, e := f.api.IssueOriginalQuote(ctx, otherScope, c); return e })
	if !errors.Is(err, facade.ErrConflict) {
		t.Fatalf("keyduplicatedinregion: %v", err)
	}
	for _, dimension := range []string{"tenant", "principal", "region", "branch"} {
		t.Run(dimension, func(t *testing.T) {
			scope := f.scopePG()
			switch dimension {
			case "tenant":
				scope.TenantID = StableID("tenant", "stranger")
			case "principal":
				scope.PrincipalID = StableID("principal", "stranger")
			case "region":
				scope.Region = "stranger"
			case "branch":
				scope.BranchID = StableID("branch", "stranger")
			}
			_, e := f.manager.Within(context.Background(), scope, func(ctx context.Context) error {
				if _, e := f.api.InspectOriginalQuote(ctx, f.scope, c.IdempotencyKey, c.RequestFingerprint); !errors.Is(e, facade.ErrNotFound) {
					t.Fatalf("%s borrowedquote: %v", dimension, e)
				}
				return nil
			})
			if e != nil {
				t.Fatal(e)
			}
		})
	}
}

func TestQuoteOriginalRecoveryIsReadOnlyAndClaimRollbackIsAtomic(t *testing.T) {
	f := newFixture(t, "quote-readonly")
	c := issueCommand(t, f)
	var original facade.QuoteReceipt
	f.within(t, func(ctx context.Context) error {
		var e error
		original, e = f.api.IssueOriginalQuote(ctx, f.scope, c)
		return e
	})
	f.within(t, func(ctx context.Context) error {
		tx, _ := pg.Session(ctx)
		if _, e := tx.Exec(ctx, "SET TRANSACTION READ ONLY"); e != nil {
			return e
		}
		got, e := f.api.InspectOriginalQuote(ctx, f.scope, c.IdempotencyKey, c.RequestFingerprint)
		if e != nil {
			return e
		}
		if !got.Replayed || got.Quote != original.Quote {
			t.Fatal("read-onlyoriginalchanged")
		}
		return nil
	})
	c.IdempotencyKey = "rollback_quote_key_0001"
	sentinel := errors.New("rollbackclaim")
	_, e := f.manager.Within(context.Background(), f.scopePG(), func(ctx context.Context) error {
		if _, e := f.api.IssueOriginalQuote(ctx, f.scope, c); e != nil {
			return e
		}
		return sentinel
	})
	if !errors.Is(e, sentinel) {
		t.Fatal(e)
	}
	f.within(t, func(ctx context.Context) error {
		if _, e := f.api.InspectOriginalQuote(ctx, f.scope, c.IdempotencyKey, c.RequestFingerprint); !errors.Is(e, facade.ErrNotFound) {
			t.Fatalf("quoteclaimleakedfromrollback: %v", e)
		}
		return nil
	})
}
func TestOriginalQuoteReplayIsExactEvenAfterExpiryAndRepricing(t *testing.T) {
	f := newFixture(t, "quote-original")
	c := issueCommand(t, f)
	var original facade.QuoteReceipt
	f.within(t, func(ctx context.Context) error {
		var e error
		original, e = f.api.IssueOriginalQuote(ctx, f.scope, c)
		return e
	})
	if original.Replayed {
		t.Fatal("new quote replayed")
	}
	c.Now = c.Price.ExpiresAt.Add(time.Hour)
	c.Price.Units = 10
	c.Price.ExpiresAt = c.Now.Add(time.Hour)
	f.within(t, func(ctx context.Context) error {
		replay, e := f.api.IssueOriginalQuote(ctx, f.scope, c)
		if e != nil {
			return e
		}
		if !replay.Replayed || replay.Quote != original.Quote {
			t.Fatal("expiredoriginal refreshed or repriced")
		}
		if _, e = f.api.ValidateQuote(ctx, f.scope, replay.Quote.ID, c.Binding, "CREDIT", original.Quote.PriceVersion, c.Now); !errors.Is(e, facade.ErrQuoteInvalid) {
			t.Fatalf("expired replay became spendable: %v", e)
		}
		return nil
	})
	c.RequestJSON = []byte(strings.Replace(string(c.RequestJSON), "hello", "changed", 1))
	c.RequestFingerprint, _ = facade.QuoteRequestFingerprint(c.RequestJSON)
	c.Binding.ActionFingerprint, _ = facade.QuoteActionFingerprint(c.RequestJSON)
	_, e := f.manager.Within(context.Background(), f.scopePG(), func(ctx context.Context) error { _, e := f.api.IssueOriginalQuote(ctx, f.scope, c); return e })
	if !errors.Is(e, facade.ErrConflict) {
		t.Fatalf("samekey changedbody: %v", e)
	}
}
func TestOwnerWalletIsActualCoherentReadOnlyProjection(t *testing.T) {
	f := newFixture(t, "wallet-owner-read")
	owner := facade.OwnerScope{TenantID: f.scope.TenantID, PrincipalID: f.scope.PrincipalID, Region: f.scope.Region}
	scope := f.scopePG()
	scope.InstanceID = ""
	scope.BranchID = ""
	_, err := f.manager.Within(context.Background(), scope, func(ctx context.Context) error {
		tx, _ := pg.Session(ctx)
		if _, e := tx.Exec(ctx, "SET TRANSACTION READ ONLY"); e != nil {
			return e
		}
		if _, e := f.api.ReadWallet(ctx, owner, "CREDIT"); !errors.Is(e, facade.ErrNotFound) {
			t.Fatalf("nonexistentaccount got invented wallet: %v", e)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f.within(t, func(ctx context.Context) error {
		_, e := f.api.SeedDevelopmentCredits(ctx, f.scope, "CREDIT", "owner-seed", 10)
		return e
	})
	var seeded facade.WalletSnapshot
	_, err = f.manager.Within(context.Background(), scope, func(ctx context.Context) error {
		tx, _ := pg.Session(ctx)
		if _, e := tx.Exec(ctx, "SET TRANSACTION READ ONLY"); e != nil {
			return e
		}
		var e error
		seeded, e = f.api.ReadWallet(ctx, owner, "CREDIT")
		if e != nil {
			return e
		}
		if seeded.Wallet.Balance != 10 || seeded.Wallet.Held != 0 || seeded.Wallet.Available != 10 || seeded.Revision == 0 || !strings.HasPrefix(seeded.Wallet.AccountID, "de_wallet_") {
			t.Fatal("invalid actualwalletprojection")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	quote := f.quote(t, 3, time.Now().Add(time.Hour))
	f.within(t, func(ctx context.Context) error {
		_, e := f.api.Reserve(ctx, f.scope, f.turn, f.run, []string{quote.ID}, 3)
		return e
	})
	_, err = f.manager.Within(context.Background(), scope, func(ctx context.Context) error {
		held, e := f.api.ReadWallet(ctx, owner, "CREDIT")
		if e != nil {
			return e
		}
		if held.Wallet.Held != 3 || held.Wallet.Available != 7 || held.Wallet.Balance != 10 || held.Revision <= seeded.Revision {
			t.Fatal("hold/revision notsameprojection")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	other := owner
	other.PrincipalID = StableID("principal", "anotherwallet")
	_, err = f.manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if _, e := f.api.ReadWallet(ctx, other, "CREDIT"); !errors.Is(e, facade.ErrNotFound) {
			t.Fatalf("borrowedforeignwallet: %v", e)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
