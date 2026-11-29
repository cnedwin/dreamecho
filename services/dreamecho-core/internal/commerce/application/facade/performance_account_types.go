package facade

import (
	"dreamecho.local/core/internal/commerce/domain"
)

type CanonicalValidator interface{ Validate(string, []byte) error }
type PerformanceActor = domain.PerformanceActor
type PerformanceOwnerScope = domain.PerformanceOwnerScope
type PerformancePolicyReference = domain.PerformancePolicyReference
type PerformanceLabel = domain.PerformanceLabel
type PerformanceSubscriptionPrice = domain.PerformanceSubscriptionPrice
type PerformanceSubscriptionSnapshot = domain.PerformanceSubscriptionSnapshot
type PerformanceQuotaSnapshot = domain.PerformanceQuotaSnapshot
type PerformanceBenefitSnapshot = domain.PerformanceBenefitSnapshot
type PerformanceOfferSelection = domain.PerformanceOfferSelection
type PerformancePreferenceDefinition = domain.PerformancePreferenceDefinition
type PerformancePreferenceMetadata = domain.PerformancePreferenceMetadata
type PerformancePreferenceSnapshot = domain.PerformancePreferenceSnapshot
type PerformancePreferenceReceipt = domain.PerformancePreferenceReceipt
type PerformancePreferenceWrite = domain.PerformancePreferenceWrite
type AccountEntitlementEvent = domain.AccountEntitlementEvent
type AccountEntitlementEventMetadata = domain.AccountEntitlementEventMetadata
type AccountEntitlementReceipt = domain.AccountEntitlementReceipt
type AccountEntitlementWrite = domain.AccountEntitlementWrite
type PerformanceAccountOriginalQuery = domain.PerformanceAccountOriginalQuery
type PerformanceAccountOriginal = domain.PerformanceAccountOriginal
type PerformanceAccountInputs = domain.PerformanceAccountInputs
type CurrentPerformanceEntitlementPeriod = domain.CurrentPerformanceEntitlementPeriod
type ReplacePerformancePreferencesCommand = domain.ReplacePerformancePreferencesCommand
type GrantAccountEntitlementCommand = domain.GrantAccountEntitlementCommand
type RevokeAccountEntitlementCommand = domain.RevokeAccountEntitlementCommand
type ReplacePerformancePreferencesRequest = domain.ReplacePerformancePreferencesRequest
type GrantAccountEntitlementRequest = domain.GrantAccountEntitlementRequest
type RevokeAccountEntitlementRequest = domain.RevokeAccountEntitlementRequest
type ApprovedSubscriptionSnapshot = domain.ApprovedSubscriptionSnapshot
type PreferenceAdmissionSnapshot = domain.PreferenceAdmissionSnapshot
type AccountLockMode = domain.AccountLockMode

const AccountReadLock = domain.AccountReadLock
const AccountWriteLock = domain.AccountWriteLock

var (
	ErrPerformanceAccountInvalid       = domain.ErrPerformanceAccountInvalid
	ErrPerformanceAccountNotFound      = domain.ErrPerformanceAccountNotFound
	ErrPerformanceAccountConflict      = domain.ErrPerformanceAccountConflict
	ErrPerformancePreferenceConflict   = domain.ErrPerformancePreferenceConflict
	ErrPerformanceCatalogConflict      = domain.ErrPerformanceCatalogConflict
	ErrPerformanceEntitlementConflict  = domain.ErrPerformanceEntitlementConflict
	ErrPerformanceSelectionUnavailable = domain.ErrPerformanceSelectionUnavailable
	ErrPerformanceAccountExhausted     = domain.ErrPerformanceAccountExhausted
	ErrPerformanceEntitlementCapacity  = domain.ErrPerformanceEntitlementCapacity
	ErrPerformanceEntitlementRevoked   = domain.ErrPerformanceEntitlementRevoked
	ErrPerformanceOriginUnavailable    = domain.ErrPerformanceOriginUnavailable
	ErrPerformanceAccountUnavailable   = domain.ErrPerformanceAccountUnavailable
)
