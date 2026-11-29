package facade

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"encoding/json"
)

type ApprovedWorldReleaseCommandV2 = domain.ApprovedWorldReleaseCommandV2
type approvedWorldReleaseStoreV2 interface {
	ChangeApprovedWorldReleaseV2(context.Context, domain.Scope, domain.ApprovedWorldReleaseCommandV2) (json.RawMessage, error)
	ReadApprovedWorldReleaseOriginalV2(context.Context, domain.Scope, string, string, string) (json.RawMessage, error)
	ReadApprovedWorldReleaseStateV2(context.Context, domain.Scope, string) (json.RawMessage, error)
}

func (s *PublicationUGCService) worldReleaseStoreV2(scope Scope) (approvedWorldReleaseStoreV2, error) {
	if s == nil || scope.Validate() != nil {
		return nil, ErrInvalid
	}
	st, ok := s.store.(approvedWorldReleaseStoreV2)
	if !ok {
		return nil, ErrPublicationUGCUnavailable
	}
	return st, nil
}
func (s *PublicationUGCService) ChangeApprovedWorldReleaseV2(ctx context.Context, scope Scope, c ApprovedWorldReleaseCommandV2) (json.RawMessage, error) {
	st, e := s.worldReleaseStoreV2(scope)
	if e != nil {
		return nil, e
	}
	if !domain.TypedID(c.OperationID, "operation") || !domain.ValidHash(c.RequestFingerprint) || len(c.RequestJSON) > 16384 || !json.Valid(c.RequestJSON) {
		return nil, ErrInvalid
	}
	return st.ChangeApprovedWorldReleaseV2(ctx, scope, c)
}
func (s *PublicationUGCService) ReadApprovedWorldReleaseOriginalV2(ctx context.Context, scope Scope, pub, key, fp string) (json.RawMessage, error) {
	st, e := s.worldReleaseStoreV2(scope)
	if e != nil {
		return nil, e
	}
	if !domain.TypedID(pub, "publication") || !domain.ValidHash(fp) {
		return nil, ErrInvalid
	}
	return st.ReadApprovedWorldReleaseOriginalV2(ctx, scope, pub, key, fp)
}
func (s *PublicationUGCService) ReadApprovedWorldReleaseStateV2(ctx context.Context, scope Scope, pub string) (json.RawMessage, error) {
	st, e := s.worldReleaseStoreV2(scope)
	if e != nil {
		return nil, e
	}
	if !domain.TypedID(pub, "publication") {
		return nil, ErrInvalid
	}
	return st.ReadApprovedWorldReleaseStateV2(ctx, scope, pub)
}
