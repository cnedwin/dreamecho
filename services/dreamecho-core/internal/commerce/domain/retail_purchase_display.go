package domain

import "time"

// Display authority is a separate short-lived response envelope. It never
// changes an immutable order, invoice, payment event or provider URL lifetime.
type RetailCheckoutDeadline struct {
	OrderID   string     `json:"orderId"`
	ExpiresAt *time.Time `json:"expiresAt"`
	Available bool       `json:"available"`
}
type RetailDisplayLease struct {
	SchemaVersion    string                   `json:"schemaVersion"`
	TenantID         string                   `json:"tenantId"`
	OwnerPrincipalID string                   `json:"ownerPrincipalId"`
	Region           string                   `json:"region"`
	OwnerScopeHash   string                   `json:"ownerScopeHash"`
	IssuedAt         time.Time                `json:"issuedAt"`
	ExpiresAt        time.Time                `json:"expiresAt"`
	MaxAgeMs         int64                    `json:"maxAgeMs"`
	Checkouts        []RetailCheckoutDeadline `json:"checkouts"`
}
