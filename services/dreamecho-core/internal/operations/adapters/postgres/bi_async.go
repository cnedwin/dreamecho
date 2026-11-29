package postgres

import (
	"context"
	"errors"

	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
)

type BIAsyncStore struct{}

func NewBIAsyncStore() *BIAsyncStore { return &BIAsyncStore{} }

func (s *BIAsyncStore) Read(ctx context.Context, r ports.BIAsyncRequest) ([]byte, error) {
	if s == nil {
		return nil, errors.New("BI async store unavailable")
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return nil, err
	}
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT dreamecho_bi_async.report_v1($1,$2,$3,$4,$5,$6,$7,$8::date,$9::date)`, r.TenantID, r.PrincipalID, r.Region, r.SessionEpoch, r.AuthorizationVersion, r.ExpiresAt, r.Purpose, r.From, r.To).Scan(&raw)
	return raw, err
}
func (s *BIAsyncStore) Process(ctx context.Context, r ports.BIAsyncRequest) ([]byte, error) {
	if s == nil {
		return nil, errors.New("BI async store unavailable")
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return nil, err
	}
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT dreamecho_bi_async.process_v1($1,$2,$3,$4,$5,$6)`, r.TenantID, r.PrincipalID, r.Region, r.SessionEpoch, r.AuthorizationVersion, r.Budget).Scan(&raw)
	return raw, err
}
func (s *BIAsyncStore) Erase(ctx context.Context, r ports.BIAsyncRequest) ([]byte, error) {
	if s == nil {
		return nil, errors.New("BI async store unavailable")
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return nil, err
	}
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT dreamecho_bi_async.erase_owner_v1($1,$2,$3,$4,$5)`, r.TenantID, r.PrincipalID, r.Region, r.SessionEpoch, r.AuthorizationVersion).Scan(&raw)
	return raw, err
}

var _ ports.BIAsyncStore = (*BIAsyncStore)(nil)
