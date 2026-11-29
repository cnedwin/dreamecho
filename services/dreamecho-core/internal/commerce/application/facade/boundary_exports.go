package facade

import (
	"dreamecho.local/core/internal/commerce/application/evidencecodec"
	"dreamecho.local/core/internal/commerce/domain"
)

type RetailActor = domain.RetailActor
type RetailCreateRequest = domain.RetailCreateRequest
type RetailOrder = domain.RetailOrder
type RetailDisplayLease = domain.RetailDisplayLease

var ErrRetailInvalid = domain.ErrRetailInvalid
var ErrRetailConflict = domain.ErrRetailConflict
var ErrRetailUnknown = domain.ErrRetailUnknown
var ErrRetailUnavailable = domain.ErrRetailUnavailable
var RetailOriginalKey = domain.RetailOriginalKey

func BillingCanonical(b []byte) ([]byte, error) {
	return domain.BillingCanonical(evidencecodec.New(), b)
}
func BillingClosedJSON(raw []byte, value any) error { return domain.BillingClosedJSON(raw, value) }
func RetailCanonical(v any) ([]byte, error)         { return domain.RetailCanonical(evidencecodec.New(), v) }
func ValidRetailActor(a RetailActor) bool           { return domain.ValidRetailActor(a) }
func ValidRetailOrderID(id string) bool             { return domain.ValidRetailOrderID(id) }
