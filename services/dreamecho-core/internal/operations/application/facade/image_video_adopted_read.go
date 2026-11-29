package facade

import (
	"context"
	"encoding/json"

	asset "dreamecho.local/core/internal/asset/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

type ImageVideoAdoptedView struct {
	SchemaVersion  string                `json:"schemaVersion"`
	Kind           string                `json:"kind"`
	BindingVersion uint64                `json:"bindingVersion"`
	Result         *ImageVideoResultView `json:"result,omitempty"`
}

func (s *ImageVideoExecutionService) ReadAdopted(ctx context.Context, sub identity.Subject, q domain.ImageVideoAdoptionHeadQuery) (ImageVideoAdoptedView, error) {
	var out ImageVideoAdoptedView
	if e := s.ready(); e != nil {
		return out, e
	}
	var target asset.AuthoringTarget
	if q.SchemaVersion != "2" || json.Unmarshal(q.Target, &target) != nil || (q.Slot != "portrait" && q.Slot != "background" && q.Slot != "motion") || s.config.Source.CreatorTargets == nil {
		return out, domain.ErrImageVideoInvalid
	}
	var receipt *domain.ImageVideoAdoptionReceipt
	_, e := s.transaction(ctx, s.config.AdmissionUnitOfWork, ownerScope(sub), func(tx context.Context) error {
		if _, e := s.config.Identity.AuthorizedUntilInTransaction(tx, sub, "AUTHOR", s.config.Now()); e != nil {
			return e
		}
		if e := s.config.Source.CreatorTargets(tx, sub, target); e != nil {
			return e
		}
		var e error
		receipt, e = s.config.Store.ReadAdoptedReceipt(tx, ownerScope(sub), q)
		if e != nil || receipt == nil {
			return e
		}
		t, a, e := s.config.Store.ReadProducedOperation(tx, ownerScope(sub), receipt.Request.OperationID)
		if e != nil {
			return e
		}
		var creator ImageVideoCreatorSelector
		if t.Plan.RequiredRole != "AUTHOR" || t.Receipt.OperationID != receipt.Request.OperationID || a.Reference != receipt.Request.Asset || !jsonEqual(a.ResultSourceJSON, receipt.ResultSource) || json.Unmarshal(t.Source.Selector.Creator, &creator) != nil || !jsonEqual(mustPolicyJSON(creator.Target), q.Target) || creator.Slot != q.Slot {
			return domain.ErrImageVideoConflict
		}
		return nil
	})
	if e != nil {
		return out, e
	}
	if receipt == nil {
		return ImageVideoAdoptedView{SchemaVersion: "2", Kind: "unbound"}, nil
	}
	result, e := s.ReadProduced(ctx, sub, "AUTHOR", ImageVideoResultQuery{SchemaVersion: "2", OperationID: receipt.Request.OperationID})
	if e != nil {
		return out, e
	}
	_, e = s.transaction(ctx, s.config.AdmissionUnitOfWork, ownerScope(sub), func(tx context.Context) error {
		if _, e := s.config.Identity.AuthorizedUntilInTransaction(tx, sub, "AUTHOR", s.config.Now()); e != nil {
			return e
		}
		if e := s.config.Source.CreatorTargets(tx, sub, target); e != nil {
			return e
		}
		current, e := s.config.Store.ReadAdoptedReceipt(tx, ownerScope(sub), q)
		if e != nil {
			return e
		}
		if current == nil || current.BindingID != receipt.BindingID || current.BindingVersion != receipt.BindingVersion {
			return domain.ErrImageVideoConflict
		}
		return nil
	})
	if e != nil {
		return out, e
	}
	return ImageVideoAdoptedView{SchemaVersion: "2", Kind: "bound", BindingVersion: receipt.BindingVersion, Result: &result}, nil
}
