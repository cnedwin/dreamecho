package domain

import (
	"errors"
	"time"
)

const MaxPerformanceAccountCounter uint64 = 9007199254740991

var (
	ErrPerformanceAccountInvalid       = errors.New("invalid performance account value")
	ErrPerformanceAccountNotFound      = errors.New("performance account record not found")
	ErrPerformanceAccountConflict      = errors.New("performance account original identity conflict")
	ErrPerformancePreferenceConflict   = errors.New("performance preference predecessor conflict")
	ErrPerformanceCatalogConflict      = errors.New("performance public catalog conflict")
	ErrPerformanceEntitlementConflict  = errors.New("performance entitlement revision conflict")
	ErrPerformanceSelectionUnavailable = errors.New("performance selection unavailable")
	ErrPerformanceAccountExhausted     = errors.New("performance account revision exhausted")
	ErrPerformanceEntitlementCapacity  = errors.New("performance entitlement retained capacity exceeded")
	ErrPerformanceEntitlementRevoked   = errors.New("performance entitlement already revoked")
	ErrPerformanceOriginUnavailable    = errors.New("performance fixture origin unavailable")
	ErrPerformanceAccountUnavailable   = errors.New("performance account proof unavailable")
)

type AccountLockMode string

const (
	AccountReadLock  AccountLockMode = "read"
	AccountWriteLock AccountLockMode = "write"
)

// Actor remains the authenticated issuer even when an operator targets another
// principal. RequiredRole comes from protected Core orchestration, never JSON.
type PerformanceActor struct {
	TenantID, PrincipalID, Region, RequiredRole string
	SessionEpoch, AuthorizationVersion          uint64
}
type PerformanceOwnerScope struct{ TenantID, PrincipalID, Region, OwnerScopeHash string }
type PerformanceOriginPolicy struct{ AllowDevelopmentFixtureBenefits bool }
type PerformancePolicyReference struct {
	PolicyID    string `json:"policyId"`
	Revision    uint64 `json:"revision"`
	ContentHash string `json:"contentHash"`
}
type PerformanceLabel struct {
	EN string `json:"en"`
	ZH string `json:"zh"`
}
type PerformanceSubscriptionPrice struct {
	Currency        string `json:"currency"`
	MinorUnits      string `json:"minorUnits"`
	BillingInterval string `json:"billingInterval"`
}
type PerformanceSubscriptionSnapshot struct {
	Key             string                       `json:"key"`
	Label           PerformanceLabel             `json:"label"`
	Enabled         bool                         `json:"enabled"`
	GrantedModeKeys []string                     `json:"grantedModeKeys"`
	QuotaPolicyKeys []string                     `json:"quotaPolicyKeys"`
	Price           PerformanceSubscriptionPrice `json:"price"`
}
type PerformanceQuotaSnapshot struct {
	Key              string  `json:"key"`
	Capability       string  `json:"capability"`
	Scope            string  `json:"scope"`
	ModeKey          *string `json:"modeKey"`
	OfferKey         *string `json:"offerKey"`
	DailyHardLimit   *uint64 `json:"dailyHardLimit"`
	MonthlyHardLimit *uint64 `json:"monthlyHardLimit"`
	DailyFreeLimit   *uint64 `json:"dailyFreeLimit"`
	MonthlyFreeLimit *uint64 `json:"monthlyFreeLimit"`
}
type PerformanceBenefitSnapshot struct {
	SchemaVersion string                          `json:"schemaVersion"`
	SourcePolicy  PerformancePolicyReference      `json:"sourcePolicy"`
	Subscription  PerformanceSubscriptionSnapshot `json:"subscription"`
	QuotaPolicies []PerformanceQuotaSnapshot      `json:"quotaPolicies"`
}
type PerformanceOfferSelection struct {
	Capability string  `json:"capability"`
	ModeKey    *string `json:"modeKey"`
	OfferKey   string  `json:"offerKey"`
}
type PerformancePreferenceDefinition struct {
	SchemaVersion   string                      `json:"schemaVersion"`
	SelectedModeKey *string                     `json:"selectedModeKey"`
	OfferSelections []PerformanceOfferSelection `json:"offerSelections"`
}
type PerformancePreferenceMetadata struct {
	PrincipalID    string  `json:"principalId"`
	Revision       uint64  `json:"revision"`
	ContentHash    string  `json:"contentHash"`
	ETag           string  `json:"etag"`
	UpdatedAt      *string `json:"updatedAt"`
	OwnerScopeHash string  `json:"ownerScopeHash"`
}
type PerformancePreferenceSnapshot struct {
	Metadata   PerformancePreferenceMetadata   `json:"metadata"`
	Definition PerformancePreferenceDefinition `json:"definition"`
}
type ReplacePerformancePreferencesRequest struct {
	CatalogTag          string                          `json:"catalogTag"`
	EntitlementRevision uint64                          `json:"entitlementRevision"`
	Definition          PerformancePreferenceDefinition `json:"definition"`
	OwnerScopeHash      string                          `json:"ownerScopeHash"`
}
type GrantAccountEntitlementRequest struct {
	TargetPrincipalID    string `json:"targetPrincipalId"`
	SubscriptionOfferKey string `json:"subscriptionOfferKey"`
	ValidFrom            string `json:"validFrom"`
	ValidUntil           string `json:"validUntil"`
	Origin               string `json:"origin"`
	IssuerScopeHash      string `json:"issuerScopeHash"`
}
type RevokeAccountEntitlementRequest struct {
	TargetPrincipalID string `json:"targetPrincipalId"`
	Reason            string `json:"reason"`
	IssuerScopeHash   string `json:"issuerScopeHash"`
}
type PerformancePreferenceReceipt struct {
	OperationID                 string                        `json:"operationId"`
	OperationType               string                        `json:"operationType"`
	TargetID                    string                        `json:"targetId"`
	IdempotencyKey              string                        `json:"idempotencyKey"`
	RequestFingerprint          string                        `json:"requestFingerprint"`
	PreviousMetadata            PerformancePreferenceMetadata `json:"previousMetadata"`
	Metadata                    PerformancePreferenceMetadata `json:"metadata"`
	AcceptedCatalogTag          string                        `json:"acceptedCatalogTag"`
	AcceptedEntitlementRevision uint64                        `json:"acceptedEntitlementRevision"`
	OwnerScopeHash              string                        `json:"ownerScopeHash"`
}
type PerformancePreferenceWrite struct {
	Kind                  string                        `json:"kind"`
	Receipt               PerformancePreferenceReceipt  `json:"receipt"`
	Snapshot              PerformancePreferenceSnapshot `json:"snapshot"`
	CanonicalResponseJSON []byte                        `json:"-"`
	ResponseHash          string                        `json:"-"`
}

// Event has a closed grant/revoke discriminator. Validation forbids all fields
// from the opposite branch; omitempty only serializes the admitted branch.
type AccountEntitlementEvent struct {
	Payment               *RetailPaymentOrigin        `json:"payment,omitempty"`
	RecordedByPrincipalID string                      `json:"recordedByPrincipalId,omitempty"`
	RecordedByScopeHash   string                      `json:"recordedByScopeHash,omitempty"`
	Kind                  string                      `json:"kind"`
	PeriodID              string                      `json:"periodId"`
	TargetPrincipalID     string                      `json:"targetPrincipalId"`
	Origin                string                      `json:"origin,omitempty"`
	ValidFrom             string                      `json:"validFrom,omitempty"`
	ValidUntil            string                      `json:"validUntil,omitempty"`
	Benefits              *PerformanceBenefitSnapshot `json:"benefits,omitempty"`
	BenefitsHash          string                      `json:"benefitsHash,omitempty"`
	EffectiveAt           string                      `json:"effectiveAt,omitempty"`
	Reason                string                      `json:"reason,omitempty"`
	IssuerPrincipalID     string                      `json:"issuerPrincipalId,omitempty"`
	RecordedAt            string                      `json:"recordedAt"`
	IssuerScopeHash       string                      `json:"issuerScopeHash,omitempty"`
	OwnerScopeHash        string                      `json:"ownerScopeHash"`
}
type AccountEntitlementEventMetadata struct {
	OperationID         string `json:"operationId"`
	EntitlementRevision uint64 `json:"entitlementRevision"`
	EventHash           string `json:"eventHash"`
	ETag                string `json:"etag"`
}
type AccountEntitlementReceipt struct {
	OperationID                 string                          `json:"operationId"`
	OperationType               string                          `json:"operationType"`
	TargetID                    string                          `json:"targetId"`
	IdempotencyKey              string                          `json:"idempotencyKey"`
	RequestFingerprint          string                          `json:"requestFingerprint"`
	IssuerPrincipalID           string                          `json:"issuerPrincipalId"`
	TargetPrincipalID           string                          `json:"targetPrincipalId"`
	PreviousEntitlementRevision uint64                          `json:"previousEntitlementRevision"`
	Metadata                    AccountEntitlementEventMetadata `json:"metadata"`
	IssuerScopeHash             string                          `json:"issuerScopeHash"`
	OwnerScopeHash              string                          `json:"ownerScopeHash"`
}
type AccountEntitlementWrite struct {
	Kind                  string                    `json:"kind"`
	Receipt               AccountEntitlementReceipt `json:"receipt"`
	Event                 AccountEntitlementEvent   `json:"event"`
	CanonicalResponseJSON []byte                    `json:"-"`
	ResponseHash          string                    `json:"-"`
}
type PerformanceAccountOriginalQuery struct {
	OperationType      string
	TargetID           string
	IdempotencyKey     string
	RequestFingerprint string
	OwnerScopeHash     string
	IssuerScopeHash    string
}
type PerformanceAccountOriginal struct {
	Located                                                     bool
	OperationType, TargetID, IdempotencyKey, RequestFingerprint string
	TargetPrincipalID, OwnerScopeHash, IssuerScopeHash          string
	IfMatch                                                     *string
	CanonicalRequestJSON, CanonicalResponseJSON                 []byte
	ResponseHash                                                string
}
type PerformanceAccountControl struct {
	Exists                                        bool
	OwnerScopeHash                                string
	EntitlementRevision, PreferenceRevision       uint64
	EntitlementOperationID, PreferenceOperationID *string
	RetainedPeriodOperationIDs                    []string
}
type PerformanceEntitlementPeriod struct {
	GrantOperationID                    string
	Grant                               AccountEntitlementEvent
	Revocation                          *AccountEntitlementEvent
	GrantEventJSON, RevocationEventJSON []byte
}
type PerformanceAccountRows struct {
	TargetPrincipalID, OwnerScopeHash string
	Control                           PerformanceAccountControl
	Periods                           []PerformanceEntitlementPeriod
	Preferences                       *PerformancePreferenceSnapshot
	PreferenceDefinitionJSON          []byte
}
type CurrentPerformanceEntitlementPeriod struct {
	PeriodID             string           `json:"periodId"`
	SubscriptionOfferKey string           `json:"subscriptionOfferKey"`
	Label                PerformanceLabel `json:"label"`
	Origin               string           `json:"origin"`
	ValidFrom            string           `json:"validFrom"`
	ValidUntil           string           `json:"validUntil"`
	State                string           `json:"state"`
	GrantedModeKeys      []string         `json:"grantedModeKeys"`
	BenefitsAvailable    bool             `json:"benefitsAvailable"`
}
type PerformanceAccountInputs struct {
	TargetPrincipalID, OwnerScopeHash          string
	EntitlementRevision                        uint64
	EvaluatedAt                                time.Time
	NextTransitionAt                           *time.Time
	Periods                                    []CurrentPerformanceEntitlementPeriod
	GrantedModeKeys, OriginUnavailableModeKeys []string
	Preferences                                PerformancePreferenceSnapshot
}
type ReplacePerformancePreferencesCommand struct {
	IdempotencyKey, IfMatch, RequestFingerprint string
	Request                                     ReplacePerformancePreferencesRequest
	CanonicalRequestJSON                        []byte
}
type GrantAccountEntitlementCommand struct {
	IdempotencyKey, IfMatch, RequestFingerprint string
	Request                                     GrantAccountEntitlementRequest
	CanonicalRequestJSON                        []byte
}
type RevokeAccountEntitlementCommand struct {
	PeriodID, IdempotencyKey, RequestFingerprint string
	Request                                      RevokeAccountEntitlementRequest
	CanonicalRequestJSON                         []byte
}
type ApprovedSubscriptionSnapshot struct {
	SourcePolicy          PerformancePolicyReference
	PolicyETag            string
	Benefits              PerformanceBenefitSnapshot
	CanonicalBenefitsJSON []byte
	BenefitsHash          string
}
type PreferenceAdmissionSnapshot struct {
	PublicCatalogTag, OwnerScopeHash string
	ExpectedEntitlementRevision      uint64
	SourcePolicy                     *PerformancePolicyReference
	AcceptedDefinition               PerformancePreferenceDefinition
	CanonicalCatalogJSON             []byte
	AdmissionValidUntil              *time.Time
}

// These are prepared effects, not authority. Store must recheck actual actor,
// exact old control, scope hashes, source policy and real clock at commit tail.
type PerformanceAccountWriteRecord struct {
	OperationID, OperationType, TargetID, TargetPrincipalID             string
	IdempotencyKey, RequestFingerprint, OwnerScopeHash, IssuerScopeHash string
	IfMatch                                                             *string
	CanonicalRequestJSON, CanonicalResponseJSON                         []byte
	ResponseHash                                                        string
	RecordedAt                                                          time.Time
	ExpectedControl, NextControl                                        PerformanceAccountControl
	AllowDevelopmentFixtureBenefits                                     bool
}
type PersistEntitlementGrant struct {
	Record                  PerformanceAccountWriteRecord
	SourcePolicy            PerformancePolicyReference
	BenefitsJSON, EventJSON []byte
	Result                  AccountEntitlementWrite
}
type PersistEntitlementRevocation struct {
	Record                  PerformanceAccountWriteRecord
	RevokedGrantOperationID string
	EventJSON               []byte
	Result                  AccountEntitlementWrite
}
type PersistPerformancePreferences struct {
	Record                               PerformanceAccountWriteRecord
	AcceptedPolicy                       *PerformancePolicyReference
	CanonicalCatalogJSON, DefinitionJSON []byte
	AdmissionValidUntil                  *time.Time
	Result                               PerformancePreferenceWrite
}
