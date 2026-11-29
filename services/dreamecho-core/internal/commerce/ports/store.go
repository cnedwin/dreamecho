package ports

import (
	"context"
	"errors"
	"time"

	"dreamecho.local/core/internal/commerce/domain"
)

var (
	ErrQuoteInvalid = errors.New("quote does not authorize this action")
	ErrNotFound     = errors.New("commerce record not found")
	ErrConflict     = errors.New("original commerce operation differs")
	ErrInvalid      = domain.ErrInvalid
)

type Scope struct{ TenantID, PrincipalID, Region, InstanceID, BranchID string }
type ActionBinding struct{ ActionType, TargetID, ActionFingerprint string }
type PinnedPrice struct {
	Currency, Version string
	Units             domain.CreditUnits
	ExpiresAt         time.Time
}
type Quote struct {
	ID                            string
	Scope                         Scope
	Binding                       ActionBinding
	Currency, PriceVersion        string
	Units                         domain.CreditUnits
	IssuedAt, ExpiresAt           time.Time
	AcceptedTurnID, AcceptedRunID string
}
type Wallet struct {
	AccountID, Currency      string
	Balance, Held, Available domain.CreditUnits
}
type Reservation struct {
	ID, TurnID, RunID, QuoteID, AccountID, Currency string
	Reserved, Held, Captured, Released              domain.CreditUnits
	CaptureTransactionID, SettlementID              string
}
type Settlement struct {
	ID, LedgerTransactionID string
	Captured, Released      domain.CreditUnits
}
type ReleaseProof struct {
	OperationID, ReservationID string
	Reserved, Released, Held   domain.CreditUnits
}

// Store participates only in the transaction already carried by ctx. The
// coordinator owns transaction lifetime and all cross-module terminal closure.
// Reserve locks quote metadata before accounts, then reservations; the
// coordinator must already have locked branch and original turn controls.
type Store interface {
	CreateQuote(context.Context, Quote) error
	// LoadQuote retains a metadata lock until the caller's shared UoW ends.
	LoadQuote(context.Context, Scope, string) (Quote, error)
	Wallet(context.Context, Scope, string) (Wallet, error)
	Reserve(context.Context, Scope, string, string, []string, domain.CreditUnits) (Reservation, error)
	InspectReservation(context.Context, Scope, string, string) (Reservation, error)
	Settle(context.Context, Scope, string, string, domain.CreditUnits) (Settlement, error)
	AbortRelease(context.Context, Scope, string, string) (ReleaseProof, error)
	SeedDevelopmentCredits(context.Context, Scope, string, string, domain.CreditUnits) (Wallet, error)
}
