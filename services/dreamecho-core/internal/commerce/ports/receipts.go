package ports

import (
	"context"
)

type OwnerScope struct{ TenantID, PrincipalID, Region string }
type WalletSnapshot struct {
	Wallet   Wallet
	Revision uint64
}
type QuoteReceipt struct {
	Quote    Quote
	Replayed bool
}

// ReceiptStore participates in the caller's transaction. It never reserves
// funds on quotation, and original lookup never refreshes an expired quote.
type ReceiptStore interface {
	InspectOriginalQuote(context.Context, Scope, string, string) (QuoteReceipt, error)
	InsertOriginalQuote(context.Context, Quote, string, string) (QuoteReceipt, error)
	ReadWallet(context.Context, OwnerScope, string) (WalletSnapshot, error)
}
