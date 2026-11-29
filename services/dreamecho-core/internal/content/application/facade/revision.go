package facade

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
)

type RevisionMetadata = domain.RevisionMetadata
type RevisionSnapshot = domain.RevisionSnapshot
type DraftHead = domain.DraftHead
type UpdateReceipt = domain.UpdateReceipt
type Update = domain.Update
type UpdateCommand = domain.UpdateCommand
type RevisionErasureCommand = domain.RevisionErasureCommand

const MaxRevision = domain.MaxRevision

var ErrPreconditionRequired = domain.ErrPreconditionRequired
var ErrETagConflict = domain.ErrETagConflict
var ErrRevisionLimit = domain.ErrRevisionLimit
var ErrUpdateTargetMismatch = domain.ErrUpdateTargetMismatch

func (s *Service) revisionStore() (ports.RevisionStore, error) {
	if s == nil {
		return nil, ErrInvalid
	}
	v, ok := s.store.(ports.RevisionStore)
	if !ok {
		return nil, ErrInvalid
	}
	return v, nil
}
func (s *Service) DecodeUpdate(id, tag string, raw []byte) (DecodedCreate, error) {
	if s == nil {
		return DecodedCreate{}, ErrInvalid
	}
	d, ok := s.decoder.(ports.RevisionDecoder)
	if !ok {
		return DecodedCreate{}, ErrInvalid
	}
	return d.DecodeUpdate(id, tag, raw)
}
func (s *Service) LockUpdateKey(ctx context.Context, scope Scope, key string) error {
	st, e := s.revisionStore()
	if e != nil {
		return e
	}
	if scope.Validate() != nil {
		return ErrInvalid
	}
	if key == "" {
		return ErrPreconditionRequired
	}
	if !domain.ValidKey(key) {
		return ErrInvalid
	}
	return st.LockUpdateKey(ctx, scope, key)
}
func (s *Service) InspectUpdate(ctx context.Context, scope Scope, id, key, fp string) (Update, error) {
	st, e := s.revisionStore()
	if e != nil {
		return Update{}, e
	}
	if scope.Validate() != nil || !domain.TypedID(id, "package") || !domain.ValidKey(key) || !domain.ValidHash(fp) {
		return Update{}, ErrInvalid
	}
	return st.InspectUpdate(ctx, scope, id, key, fp)
}
func (s *Service) Update(ctx context.Context, scope Scope, c UpdateCommand) (Update, error) {
	st, e := s.revisionStore()
	if e != nil {
		return Update{}, e
	}
	if scope.Validate() != nil {
		return Update{}, ErrInvalid
	}
	if e = c.Validate(); e != nil {
		return Update{}, e
	}
	d, e := s.DecodeUpdate(c.PackageID, c.IfMatch, c.RequestJSON)
	if e != nil {
		return Update{}, e
	}
	return st.UpdateDraft(ctx, scope, domain.PersistUpdate{Command: c, Decoded: d})
}
func (s *Service) GetHead(ctx context.Context, scope Scope, id string) (DraftHead, error) {
	st, e := s.revisionStore()
	if e != nil {
		return DraftHead{}, e
	}
	if scope.Validate() != nil || !domain.TypedID(id, "package") {
		return DraftHead{}, ErrInvalid
	}
	return st.GetHead(ctx, scope, id)
}
func (s *Service) ReadRevision(ctx context.Context, scope Scope, id string, revision uint64) (RevisionSnapshot, error) {
	st, e := s.revisionStore()
	if e != nil {
		return RevisionSnapshot{}, e
	}
	if scope.Validate() != nil || !domain.TypedID(id, "package") || revision < 1 || revision > domain.MaxRevision {
		return RevisionSnapshot{}, ErrInvalid
	}
	return st.ReadRevision(ctx, scope, id, revision)
}
func (s *Service) EraseRevision(ctx context.Context, scope Scope, c RevisionErasureCommand) (ErasureResult, error) {
	st, e := s.revisionStore()
	if e != nil {
		return ErasureResult{}, e
	}
	if scope.Validate() != nil || !domain.TypedID(c.PackageID, "package") || !domain.TypedID(c.ErasureID, "erasure") || c.Revision < 1 || c.Revision > domain.MaxRevision {
		return ErasureResult{}, ErrInvalid
	}
	return st.EraseRevision(ctx, scope, c)
}
