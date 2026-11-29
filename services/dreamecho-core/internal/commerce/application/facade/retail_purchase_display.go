package facade

import (
	"context"
	"dreamecho.local/core/internal/commerce/domain"
	"time"
)

func (s *RetailPurchaseService) DisplayLease(ctx context.Context, a domain.RetailActor, subjectUntil time.Time, orders []string) (domain.RetailDisplayLease, error) {
	var out domain.RetailDisplayLease
	if orders == nil {
		orders = []string{}
	}
	if subjectUntil.IsZero() || len(orders) > 64 {
		return out, domain.ErrRetailInvalid
	}
	_, e := s.transaction(ctx, a, "read", func(tx context.Context) error {
		var e error
		out, e = s.config.Store.DisplayLease(tx, a, subjectUntil, orders)
		return e
	})
	return out, e
}
