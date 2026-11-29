// Package facade is the only cross-module commerce application API.
package facade

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"regexp"
	"strings"
	"time"

	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
)

type Scope = ports.Scope
type ActionBinding = ports.ActionBinding
type PinnedPrice = ports.PinnedPrice
type Quote = ports.Quote
type Wallet = ports.Wallet
type Reservation = ports.Reservation
type Settlement = ports.Settlement
type ReleaseProof = ports.ReleaseProof
type CreditUnits = domain.CreditUnits

var (
	ErrQuoteInvalid        = ports.ErrQuoteInvalid
	ErrNotFound            = ports.ErrNotFound
	ErrConflict            = ports.ErrConflict
	ErrInvalid             = ports.ErrInvalid
	ErrInsufficientCredits = domain.ErrInsufficientCredits
	ErrOverflow            = domain.ErrOverflow
)
var typedID = regexp.MustCompile(`^de_[a-z][a-z0-9]*_[0-9a-hjkmnp-tv-z]{26}$`)
var digest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
var currency = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,15}$`)
var actionType = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

type Service struct{ store ports.Store }

func New(store ports.Store) *Service { return &Service{store: store} }
func validScope(s Scope) bool {
	return strings.HasPrefix(s.TenantID, "de_tenant_") && typedID.MatchString(s.TenantID) && strings.HasPrefix(s.PrincipalID, "de_principal_") && typedID.MatchString(s.PrincipalID) && len(s.Region) > 0 && len(s.Region) <= 64 && strings.HasPrefix(s.InstanceID, "de_instance_") && typedID.MatchString(s.InstanceID) && strings.HasPrefix(s.BranchID, "de_branch_") && typedID.MatchString(s.BranchID)
}
func validBinding(b ActionBinding) bool {
	return actionType.MatchString(b.ActionType) && typedID.MatchString(b.TargetID) && digest.MatchString(b.ActionFingerprint)
}
func validTurn(turn, run string) bool {
	return strings.HasPrefix(turn, "de_turn_") && typedID.MatchString(turn) && strings.HasPrefix(run, "de_run_") && typedID.MatchString(run)
}
func (s *Service) QuoteAction(ctx context.Context, scope Scope, binding ActionBinding, price PinnedPrice, now time.Time) (Quote, error) {
	if !validScope(scope) || !validBinding(binding) || !currency.MatchString(price.Currency) || !digest.MatchString(price.Version) || price.Units.Validate() != nil || now.IsZero() || !price.ExpiresAt.After(now) {
		return Quote{}, ErrInvalid
	}
	var entropy [16]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return Quote{}, err
	}
	encoding := base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding)
	q := Quote{ID: "de_quote_" + encoding.EncodeToString(entropy[:]), Scope: scope, Binding: binding, Currency: price.Currency, PriceVersion: price.Version, Units: price.Units, IssuedAt: now.UTC(), ExpiresAt: price.ExpiresAt.UTC()}
	if err := s.store.CreateQuote(ctx, q); err != nil {
		return Quote{}, err
	}
	return q, nil
}
func (s *Service) ValidateQuote(ctx context.Context, scope Scope, id string, binding ActionBinding, curr, version string, now time.Time) (Quote, error) {
	if !validScope(scope) || !validBinding(binding) || !strings.HasPrefix(id, "de_quote_") || !typedID.MatchString(id) || !currency.MatchString(curr) || !digest.MatchString(version) || now.IsZero() {
		return Quote{}, ErrQuoteInvalid
	}
	q, err := s.store.LoadQuote(ctx, scope, id)
	if err != nil {
		return Quote{}, err
	}
	if q.Scope != scope || q.Binding != binding || q.Currency != curr || q.PriceVersion != version || !q.ExpiresAt.After(now) || now.Before(q.IssuedAt) {
		return Quote{}, ErrQuoteInvalid
	}
	return q, nil
}
func (s *Service) Wallet(ctx context.Context, scope Scope, curr string) (Wallet, error) {
	if !validScope(scope) || !currency.MatchString(curr) {
		return Wallet{}, ErrInvalid
	}
	return s.store.Wallet(ctx, scope, curr)
}

// An empty quote list is an explicit free-action authorization by the caller's
// frozen rules, and can reserve only zero. Paid actions require one acceptance.
func (s *Service) Reserve(ctx context.Context, scope Scope, turn, run string, quotes []string, amount CreditUnits) (Reservation, error) {
	if len(quotes) > 1 || len(quotes) == 0 && amount != 0 {
		return Reservation{}, ErrQuoteInvalid
	}
	if !validScope(scope) || !validTurn(turn, run) || amount.Validate() != nil {
		return Reservation{}, ErrInvalid
	}
	if len(quotes) == 1 && (!strings.HasPrefix(quotes[0], "de_quote_") || !typedID.MatchString(quotes[0])) {
		return Reservation{}, ErrQuoteInvalid
	}
	return s.store.Reserve(ctx, scope, turn, run, quotes, amount)
}
func (s *Service) Settle(ctx context.Context, scope Scope, turn, run string, captured CreditUnits) (Settlement, error) {
	if !validScope(scope) || !validTurn(turn, run) || captured.Validate() != nil {
		return Settlement{}, ErrInvalid
	}
	return s.store.Settle(ctx, scope, turn, run, captured)
}

// InspectReservation locks the original price acceptance, accounts and
// reservation without settling or releasing it. ErrNotFound is absence, never
// evidence of a free admission; only the coordinator's Admission proves that.
func (s *Service) InspectReservation(ctx context.Context, scope Scope, turn, run string) (Reservation, error) {
	if !validScope(scope) || !validTurn(turn, run) {
		return Reservation{}, ErrInvalid
	}
	return s.store.InspectReservation(ctx, scope, turn, run)
}
func (s *Service) AbortRelease(ctx context.Context, scope Scope, turn, run string) (ReleaseProof, error) {
	if !validScope(scope) || !validTurn(turn, run) {
		return ReleaseProof{}, ErrInvalid
	}
	return s.store.AbortRelease(ctx, scope, turn, run)
}

// SeedDevelopmentCredits is an explicit fixture operation; transports must
// never expose it as a player API. A stable fixture key makes retries harmless.
func (s *Service) SeedDevelopmentCredits(ctx context.Context, scope Scope, curr, fixtureKey string, units CreditUnits) (Wallet, error) {
	if !validScope(scope) || !currency.MatchString(curr) || len(fixtureKey) == 0 || len(fixtureKey) > 80 || units == 0 || units.Validate() != nil {
		return Wallet{}, ErrInvalid
	}
	return s.store.SeedDevelopmentCredits(ctx, scope, curr, fixtureKey, units)
}
