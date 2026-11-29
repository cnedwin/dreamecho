package postgres

import (
	"context"
	"errors"

	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
)

type CommunityAuthorityStore struct{}

func NewCommunityAuthorityStore() *CommunityAuthorityStore { return &CommunityAuthorityStore{} }

func (s *CommunityAuthorityStore) CheckOriginal(ctx context.Context, subject ports.CommunityAuthoritySubject, key string) (bool, error) {
	if s == nil {
		return false, errors.New("community authority store unavailable")
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return false, err
	}
	var allowed bool
	err = tx.QueryRow(ctx, `SELECT dreamecho_community.original_check_v1($1,$2,$3,$4,$5,$6)`, subject.TenantID, subject.PrincipalID, subject.Region, subject.SessionEpoch, subject.AuthorizationVersion, key).Scan(&allowed)
	return allowed, err
}

func (s *CommunityAuthorityStore) CheckPurpose(ctx context.Context, subject ports.CommunityAuthoritySubject, purpose string) (bool, error) {
	if s == nil {
		return false, errors.New("community authority store unavailable")
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return false, err
	}
	var allowed bool
	err = tx.QueryRow(ctx, `SELECT dreamecho_community.purpose_check_v1($1,$2,$3,$4,$5,$6)`, subject.TenantID, subject.PrincipalID, subject.Region, subject.SessionEpoch, subject.AuthorizationVersion, purpose).Scan(&allowed)
	return allowed, err
}

var _ ports.CommunityAuthorityStore = (*CommunityAuthorityStore)(nil)
