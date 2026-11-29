package facade

import "dreamecho.local/core/internal/commerce/domain"

type ChargeActor = domain.PerformanceChargeActor
type PerformanceQuoteTask = domain.PerformanceQuoteTask
type PerformanceQuoteRequest = domain.PerformanceQuoteRequest
type PerformanceQuoteCommand = domain.PerformanceQuoteCommand
type PerformanceQuoteOriginalQuery = domain.PerformanceQuoteOriginalQuery
type PerformanceQuoteFundingInputs = domain.PerformanceQuoteFundingInputs
type ApprovedPerformanceQuote = domain.ApprovedPerformanceQuote
type PerformanceQuoteWrite = domain.PerformanceQuoteWrite
type PerformanceQuoteOriginal = domain.PerformanceQuoteOriginal
type PersistPerformanceQuote = domain.PersistPerformanceQuote
type PerformanceQuotaWindowKey = domain.PerformanceQuotaWindowKey
type PerformanceQuotaUsage = domain.PerformanceQuotaUsage

var (
	ErrPerformanceQuoteInvalid        = domain.ErrPerformanceQuoteInvalid
	ErrPerformanceQuoteConflict       = domain.ErrPerformanceQuoteConflict
	ErrPerformanceQuoteReviewRequired = domain.ErrPerformanceQuoteReviewRequired
	ErrPerformanceQuotaExhausted      = domain.ErrPerformanceQuotaExhausted
	ErrPerformanceQuotaUnsupported    = domain.ErrPerformanceQuotaUnsupported
	ErrPerformanceQuoteUnavailable    = domain.ErrPerformanceQuoteUnavailable
)

// Typed mirrors keep procurement terms inside the Commerce quote boundary.
type PerformanceQuoteProcurement = domain.PerformanceQuoteProcurement
type CapabilityProcurementTerms = domain.CapabilityProcurementTerms
type ActorCastProcurementTerms = domain.ActorPrivateCastProcurementTerms
