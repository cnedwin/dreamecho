package facade

import "dreamecho.local/core/internal/operations/domain"

type ImageVideoQuoteRequest = domain.ImageVideoQuoteRequest
type ImageVideoCreateRequest = domain.ImageVideoCreateRequest
type ImageVideoOriginalQuery = domain.ImageVideoOriginalQuery
type ImageVideoAdoptionRequest = domain.ImageVideoAdoptionRequest
type ImageVideoAdoptionHeadQuery = domain.ImageVideoAdoptionHeadQuery
type PlayerMediaVoiceReview = domain.PlayerMediaVoiceReview

const ImageVideoMaxRequestBytes = domain.ImageVideoMaxRequestBytes

var ErrRoutingInvalid = domain.ErrRoutingInvalid
var ErrRoutingOriginalConflict = domain.ErrRoutingOriginalConflict
var ErrCapabilityProcurementInvalid = domain.ErrCapabilityProcurementInvalid
var ErrImageVideoInvalid = domain.ErrImageVideoInvalid
var ErrImageVideoNotFound = domain.ErrImageVideoNotFound
var ErrImageVideoConflict = domain.ErrImageVideoConflict
var ErrImageVideoUnknown = domain.ErrImageVideoUnknown

func ValidPerformancePolicyID(id, kind string) bool { return domain.ValidPerformancePolicyID(id, kind) }
