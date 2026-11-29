package facade

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/commerce/ports"
)

// The port substitutes only persistence. The facade's binding/expiry decisions
// remain real code, so dropping any one comparison makes a subtest fail.
type quoteStore struct {
	ports.Store
	quote Quote
}

func (s *quoteStore) LoadQuote(context.Context, Scope, string) (Quote, error) { return s.quote, nil }
func TestValidateQuoteRejectsChangedBindingAndExpiredAcceptance(t *testing.T) {
	now := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	scope := Scope{TenantID: "de_tenant_00000000000000000000000001", PrincipalID: "de_principal_00000000000000000000000001", Region: "test", InstanceID: "de_instance_00000000000000000000000001", BranchID: "de_branch_00000000000000000000000001"}
	binding := ActionBinding{ActionType: "TURN", TargetID: scope.BranchID, ActionFingerprint: "sha256:" + strings.Repeat("a", 64)}
	quote := Quote{ID: "de_quote_00000000000000000000000001", Scope: scope, Binding: binding, Currency: "CREDIT", PriceVersion: "sha256:" + strings.Repeat("b", 64), Units: 17, IssuedAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Minute)}
	service := New(&quoteStore{quote: quote})
	if _, err := service.ValidateQuote(context.Background(), scope, quote.ID, binding, "CREDIT", quote.PriceVersion, now); err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{"target", "fingerprint", "action", "owner", "branch", "currency", "version", "expiry"} {
		t.Run(change, func(t *testing.T) {
			s, b, c, v, at := scope, binding, "CREDIT", quote.PriceVersion, now
			switch change {
			case "target":
				b.TargetID = "de_branch_00000000000000000000000002"
			case "fingerprint":
				b.ActionFingerprint = "sha256:" + strings.Repeat("c", 64)
			case "action":
				b.ActionType = "IMAGE"
			case "owner":
				s.PrincipalID = "de_principal_00000000000000000000000002"
			case "branch":
				s.BranchID = "de_branch_00000000000000000000000002"
			case "currency":
				c = "USD"
			case "version":
				v = "sha256:" + strings.Repeat("d", 64)
			case "expiry":
				at = quote.ExpiresAt
			}
			if _, err := service.ValidateQuote(context.Background(), s, quote.ID, b, c, v, at); !errors.Is(err, ErrQuoteInvalid) {
				t.Fatalf("accepted %s: %v", change, err)
			}
		})
	}
}

func TestReserveAcceptsOneCanonicalQuoteOnly(t *testing.T) {
	service := New(&quoteStore{})
	_, err := service.Reserve(context.Background(), Scope{}, "", "", []string{"first", "second"}, 10)
	if !errors.Is(err, ErrQuoteInvalid) {
		t.Fatalf("ambiguous acceptance: %v", err)
	}
}
