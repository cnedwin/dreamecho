package facade

import (
	"context"
	"encoding/json"

	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

type ImageVideoOriginalRecoveryQuery = domain.ImageVideoOriginalRecoveryQuery

func (s *ImageVideoExecutionService) DiscoverOriginals(ctx context.Context, sub identity.Subject, role string, q domain.ImageVideoOriginalRecoveryQuery) (domain.ImageVideoOriginalRecoveryPage, error) {
	out := domain.ImageVideoOriginalRecoveryPage{SchemaVersion: "2", Originals: []domain.ImageVideoReceipt{}}
	if e := s.ready(); e != nil {
		return out, e
	}
	if role != "PLAYER" {
		return out, identity.ErrForbidden
	}
	if e := domain.ValidateImageVideoOriginalRecoveryQuery(q); e != nil {
		return out, e
	}
	reader, ok := s.config.Store.(ports.ImageVideoOriginalRecoveryReader)
	if !ok {
		return out, domain.ErrImageVideoUnavailable
	}
	_, e := s.transaction(ctx, s.config.AdmissionUnitOfWork, ownerScope(sub), func(tx context.Context) error {
		if _, e := s.config.Identity.AuthorizedUntilInTransaction(tx, sub, "PLAYER", s.config.Now()); e != nil {
			return e
		}
		var e error
		out, e = reader.ReadOriginalRecoveryPage(tx, ownerScope(sub), q)
		if e != nil {
			return e
		}
		if len(out.Originals) > int(q.PageSize) {
			return domain.ErrImageVideoConflict
		}
		previous := q.BeforeOperationID
		for _, receipt := range out.Originals {
			if domain.ValidateImageVideoSelector(receipt.Source, "PLAYER") != nil || previous != nil && receipt.OperationID >= *previous {
				return domain.ErrImageVideoConflict
			}
			id := receipt.OperationID
			previous = &id
		}
		if out.NextBeforeOperationID != nil && (len(out.Originals) == 0 || *out.NextBeforeOperationID != out.Originals[len(out.Originals)-1].OperationID) {
			return domain.ErrImageVideoConflict
		}
		raw, e := json.Marshal(out)
		if e != nil || len(raw) > 65536 || s.config.Validator.Validate("#/$defs/ImageVideoPlayerRecoveryPageV2", raw) != nil {
			return domain.ErrImageVideoConflict
		}
		return nil
	})
	return out, e
}
