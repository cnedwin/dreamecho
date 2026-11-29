package domain

import (
	"encoding/json"
	"errors"
	"time"
)

const PerformanceQuoteCommandFamily = "performance_retail_quote"
const MaxPerformanceQuoteKeys = 256
const MaxPerformanceQuoteVariants = 4112

var (
	ErrPerformanceQuoteInvalid        = errors.New("invalid performance quote")
	ErrPerformanceQuoteConflict       = errors.New("performance quote original differs")
	ErrPerformanceQuoteReviewRequired = errors.New("performance quote requires explicit new review")
	ErrPerformanceQuotaExhausted      = errors.New("performance hard quota exhausted")
	ErrPerformanceQuotaUnsupported    = errors.New("performance quota configuration exceeds supported capacity")
	ErrPerformanceQuoteUnavailable    = errors.New("performance quote execution not configured")
)

// Inspection/account views are distinct intents; they do not manufacture a
// generation purpose or change the authenticated role/world context.
type PerformanceChargeActor struct {
	TenantID             string `json:"tenantId"`
	PrincipalID          string `json:"principalId"`
	Region               string `json:"region"`
	RequiredRole         string `json:"requiredRole"`
	SessionEpoch         uint64 `json:"sessionEpoch"`
	AuthorizationVersion uint64 `json:"authorizationVersion"`
	Intent               string `json:"intent"`
	PurposeKind          string `json:"purposeKind"`
	InstanceID           string `json:"instanceId"`
	BranchID             string `json:"branchId"`
}

// Purpose and Parameters contain only the exact closed, bounded discriminated
// wire metadata. Application validation rejects extensions before domain use.
// No raw input/prompt is part of this task or any quote record.
type PerformanceQuoteTask struct {
	Purpose             json.RawMessage           `json:"purpose"`
	Selection           PerformanceOfferSelection `json:"selection"`
	Quantity            uint64                    `json:"quantity"`
	InputHash           string                    `json:"inputHash"`
	InputCanonicalBytes uint64                    `json:"inputCanonicalBytes"`
	Parameters          json.RawMessage           `json:"parameters"`
}
type PerformanceQuoteRequest struct {
	OwnerScopeHash      string               `json:"ownerScopeHash"`
	CatalogTag          string               `json:"catalogTag"`
	PreferenceTag       string               `json:"preferenceTag"`
	EntitlementRevision uint64               `json:"entitlementRevision"`
	Task                PerformanceQuoteTask `json:"task"`
}
type PerformanceQuoteOriginalQuery struct {
	OperationType      string `json:"operationType"`
	TargetID           string `json:"targetId"`
	IdempotencyKey     string `json:"idempotencyKey"`
	RequestFingerprint string `json:"requestFingerprint"`
	OwnerScopeHash     string `json:"ownerScopeHash"`
}
type PerformanceQuoteCommand struct {
	OperationType, TargetID, IdempotencyKey, RequestFingerprint string
	Request                                                     PerformanceQuoteRequest
	CanonicalRequestJSON                                        []byte
}
type PerformanceQuotaWindowKey struct {
	LogicalKey string    `json:"logicalKey"`
	Kind       string    `json:"kind"`
	StartsAt   time.Time `json:"startsAt"`
	EndsAt     time.Time `json:"endsAt"`
}
type PerformanceQuotaUsage struct {
	Window       PerformanceQuotaWindowKey `json:"window"`
	HardUsed     uint64                    `json:"hardUsed"`
	HardReserved uint64                    `json:"hardReserved"`
	FreeUsed     uint64                    `json:"freeUsed"`
	FreeReserved uint64                    `json:"freeReserved"`
}
type PerformanceQuoteFreeBasis struct {
	PeriodID         string                   `json:"periodId"`
	GrantOperationID string                   `json:"grantOperationId"`
	Rule             PerformanceQuotaSnapshot `json:"rule"`
}
type PerformanceCompiledQuotaPlan struct {
	Rules        []PerformanceQuotaSnapshot   `json:"rules"`
	Sources      []PerformanceQuotaRuleSource `json:"sources"`
	Windows      []PerformanceQuotaWindowKey  `json:"windows"`
	FreeBasis    *PerformanceQuoteFreeBasis   `json:"freeBasis"`
	ValidUntil   *time.Time                   `json:"validUntil"`
	VariantCount int                          `json:"variantCount"`
}
type PerformanceQuotaRuleSource struct {
	RuleIndex        int                         `json:"ruleIndex"`
	Kind             string                      `json:"kind"`
	PeriodID         string                      `json:"periodId"`
	GrantOperationID string                      `json:"grantOperationId"`
	SourcePolicy     *PerformancePolicyReference `json:"sourcePolicy"`
}
type PerformanceQuotaDecision struct {
	ChargeKind                   string
	ChargeUnits                  CreditUnits
	HardRemaining, FreeRemaining [2]*uint64
}
type PerformanceQuoteFundingInputs struct {
	Rows    PerformanceAccountRows   `json:"rows"`
	Account PerformanceAccountInputs `json:"account"`
}

// Approved data is mapped by Operations from locked real source/current
// purpose rights. It is never accepted directly from an HTTP request.
type ApprovedPerformanceQuote struct {
	Procurement                     *PerformanceQuoteProcurement          `json:"procurement,omitempty"`
	OwnerScopeHash                  string                                `json:"ownerScopeHash"`
	CatalogTag                      string                                `json:"catalogTag"`
	PreferenceTag                   string                                `json:"preferenceTag"`
	EntitlementRevision             uint64                                `json:"entitlementRevision"`
	SourcePolicy                    PerformancePolicyReference            `json:"sourcePolicy"`
	PreferenceRevision              uint64                                `json:"preferenceRevision"`
	PolicyETag                      string                                `json:"policyETag"`
	Selection                       PerformanceOfferSelection             `json:"selection"`
	RetailBaseUnits                 CreditUnits                           `json:"retailBaseUnits"`
	OfferQuotaPolicyKeys            []string                              `json:"offerQuotaPolicyKeys"`
	CurrentQuotaPolicies            []PerformanceQuotaSnapshot            `json:"currentQuotaPolicies"`
	Funding                         PerformanceQuoteFundingInputs         `json:"-"`
	RequiredModeKeys                []string                              `json:"requiredModeKeys"`
	SupportingPeriods               []CurrentPerformanceEntitlementPeriod `json:"supportingPeriods"`
	AdmissionValidUntil             *time.Time                            `json:"admissionValidUntil"`
	CanonicalCatalogJSON            json.RawMessage                       `json:"-"`
	AllowDevelopmentFixtureBenefits bool                                  `json:"allowDevelopmentFixtureBenefits"`
	AuthorityGeneration             uint64                                `json:"authorityGeneration"`
	AuthorityEvidenceHash           string                                `json:"authorityEvidenceHash"`
}

// This exact private envelope is persisted, never returned publicly. Adapter
// original reads reconstruct these four fields from its canonical bytes.
type PerformanceQuotePrivateSnapshot struct {
	SchemaVersion string                       `json:"schemaVersion"`
	Actor         PerformanceChargeActor       `json:"actor"`
	Approval      ApprovedPerformanceQuote     `json:"approval"`
	Plan          PerformanceCompiledQuotaPlan `json:"plan"`
	Usage         []PerformanceQuotaUsage      `json:"usage"`
}
type PerformanceQuotePrice struct {
	CreditUnit                string      `json:"creditUnit"`
	DisplayUnit               string      `json:"displayUnit"`
	CreditUnitsPerDisplayUnit string      `json:"creditUnitsPerDisplayUnit"`
	RetailBaseUnits           CreditUnits `json:"retailBaseUnits"`
	ChargeUnits               CreditUnits `json:"chargeUnits"`
	ChargeKind                string      `json:"chargeKind"`
	PriceVersion              string      `json:"priceVersion"`
}
type PerformanceQuoteQuotaWindow struct {
	Kind          string  `json:"kind"`
	StartsAt      string  `json:"startsAt"`
	EndsAt        string  `json:"endsAt"`
	HardRemaining *uint64 `json:"hardRemaining"`
	FreeRemaining *uint64 `json:"freeRemaining"`
}
type PerformanceQuoteQuotaSnapshot struct {
	EvaluatedAt      string                        `json:"evaluatedAt"`
	Windows          []PerformanceQuoteQuotaWindow `json:"windows"`
	FreeBasisVersion *string                       `json:"freeBasisVersion"`
	QuotaVersion     string                        `json:"quotaVersion"`
}
type PerformanceQuoteEntitlement struct {
	EntitlementRevision uint64                                `json:"entitlementRevision"`
	RequiredModeKeys    []string                              `json:"requiredModeKeys"`
	SupportingPeriods   []CurrentPerformanceEntitlementPeriod `json:"supportingPeriods"`
	SupportHash         string                                `json:"supportHash"`
	ValidUntil          *string                               `json:"validUntil"`
}
type PerformanceQuoteTerms struct {
	SchemaVersion  string                        `json:"schemaVersion,omitempty"`
	Procurement    *PerformanceQuoteProcurement  `json:"procurement,omitempty"`
	OwnerScopeHash string                        `json:"ownerScopeHash"`
	CatalogTag     string                        `json:"catalogTag"`
	PreferenceTag  string                        `json:"preferenceTag"`
	Task           PerformanceQuoteTask          `json:"task"`
	Entitlement    PerformanceQuoteEntitlement   `json:"entitlement"`
	Price          PerformanceQuotePrice         `json:"price"`
	Quota          PerformanceQuoteQuotaSnapshot `json:"quota"`
}
type PerformanceQuoteMetadata struct {
	QuoteID     string `json:"quoteId"`
	IssuedAt    string `json:"issuedAt"`
	ExpiresAt   string `json:"expiresAt"`
	ContentHash string `json:"contentHash"`
	ETag        string `json:"etag"`
}
type PerformanceRetailQuote struct {
	Metadata            PerformanceQuoteMetadata `json:"metadata"`
	Terms               PerformanceQuoteTerms    `json:"terms"`
	ReservesFunds       bool                     `json:"reservesFunds"`
	ReservesQuota       bool                     `json:"reservesQuota"`
	AuthorizesExecution bool                     `json:"authorizesExecution"`
}
type PerformanceQuoteReceipt struct {
	OperationType      string `json:"operationType"`
	TargetID           string `json:"targetId"`
	OperationID        string `json:"operationId"`
	IdempotencyKey     string `json:"idempotencyKey"`
	RequestFingerprint string `json:"requestFingerprint"`
	OwnerScopeHash     string `json:"ownerScopeHash"`
	QuoteID            string `json:"quoteId"`
	QuoteContentHash   string `json:"quoteContentHash"`
}
type PerformanceQuoteWrite struct {
	Kind                  string                  `json:"kind"`
	Receipt               PerformanceQuoteReceipt `json:"receipt"`
	Quote                 PerformanceRetailQuote  `json:"quote"`
	CanonicalResponseJSON []byte                  `json:"-"`
	ResponseHash          string                  `json:"-"`
}
type PersistPerformanceQuote struct {
	Actor                                                           PerformanceChargeActor
	Command                                                         PerformanceQuoteCommand
	Approval                                                        ApprovedPerformanceQuote
	Plan                                                            PerformanceCompiledQuotaPlan
	Usage                                                           []PerformanceQuotaUsage
	Result                                                          PerformanceQuoteWrite
	IssuedAt, ExpiresAt                                             time.Time
	CanonicalTermsJSON, CanonicalPrivateJSON, CanonicalResponseJSON []byte
	TermsHash, PrivateHash, ResponseHash                            string
}
type PerformanceQuoteOriginal struct {
	Located bool
	Record  PersistPerformanceQuote
}
