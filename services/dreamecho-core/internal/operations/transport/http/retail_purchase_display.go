package httptransport

import (
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"encoding/base64"
	"net/http"
	"time"
)

const RetailDisplayLeaseHeader = "X-DreamEcho-Retail-Display-Lease"

func retailResponseOrderIDs(value any) []string {
	ids := []string{}
	switch v := value.(type) {
	case commerce.RetailOrder:
		ids = append(ids, v.Binding.OrderID)
	case map[string]any:
		if orders, ok := v["orders"].([]commerce.RetailOrder); ok {
			for _, order := range orders {
				ids = append(ids, order.Binding.OrderID)
			}
		}
	}
	return ids
}
func retailDisplayHeader(w http.ResponseWriter, lease commerce.RetailDisplayLease) error {
	if !lease.ExpiresAt.After(time.Now()) || lease.MaxAgeMs < 1 || lease.MaxAgeMs > 15000 {
		return commerce.ErrRetailUnavailable
	}
	raw, e := commerce.RetailCanonical(lease)
	if e != nil || len(raw) > 12288 {
		return commerce.ErrRetailUnavailable
	}
	w.Header().Set(RetailDisplayLeaseHeader, base64.RawURLEncoding.EncodeToString(raw))
	return nil
}
