package postgres

import (
	"context"
	community "dreamecho.local/core/internal/community/application/facade"
	"dreamecho.local/core/internal/community/domain"
	"dreamecho.local/core/internal/community/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"time"
)

type UnitOfWork struct{ manager *platform.Manager }

func NewUnitOfWork(m *platform.Manager) *UnitOfWork { return &UnitOfWork{m} }
func (u *UnitOfWork) WithinCommunity(ctx context.Context, a domain.Actor, fn func(context.Context) error) (ports.Knowledge, error) {
	if u == nil || u.manager == nil || !a.Valid() {
		return ports.NotCommitted, domain.ErrUnavailable
	}
	k, e := u.manager.Within(ctx, platform.Scope{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region}, fn)
	return ports.Knowledge(k), e
}

type Store struct{}

func NewStore() *Store { return &Store{} }

var _ ports.Store = (*Store)(nil)

func args(a domain.Actor, more ...any) []any {
	return append([]any{a.TenantID, a.PrincipalID, a.Region, a.Role, a.SessionEpoch, a.AuthorizationVersion, a.SubjectUntil}, more...)
}
func storageError(e error) error {
	var pg *pgconn.PgError
	if errors.As(e, &pg) {
		switch pg.Code {
		case "23505":
			return errors.Join(domain.ErrConflict, e)
		case "23514", "22P02", "22007", "22003":
			return errors.Join(domain.ErrInvalid, e)
		case "P0002":
			return domain.ErrNotFound
		case "42501":
			return domain.ErrUnavailable
		}
	}
	return e
}
func decode(raw []byte, a domain.Actor) (domain.Result, error) {
	var out domain.Result
	if len(raw) > 786432 || community.ClosedJSON(raw, &out) != nil || out.SchemaVersion != "1" || out.Kind != "community_result" || out.Items == nil || out.Reports == nil || out.Relations == nil || len(out.Relations) > 256 || len(out.Items) > 64 || len(out.Reports) > 64 || out.Lease.TenantID != a.TenantID || out.Lease.ViewerPrincipalID != a.PrincipalID || out.Lease.Region != a.Region || out.Lease.Role != a.Role || out.Lease.SessionEpoch != a.SessionEpoch || out.Lease.AuthorizationVersion != a.AuthorizationVersion || out.Lease.MaxAgeMs < 1 || out.Lease.MaxAgeMs > 15000 || out.Lease.ExpiresAt.After(a.SubjectUntil) || !out.Lease.ExpiresAt.After(time.Now()) {
		return out, domain.ErrUnavailable
	}
	for _, i := range out.Items {
		body, _ := community.Canonical(i.Body)
		if !domain.ValidID(i.ItemID, "community") || !domain.ValidID(i.OwnerPrincipalID, "principal") || !i.Body.Valid(i.Kind) || domain.Hash(body) != i.BodyHash || i.Source.Kind != "community_account" || i.Source.SourceID != i.ItemID || i.Source.Revision != i.Revision || i.Source.ContentHash != i.BodyHash || i.Depth > 4 {
			return domain.Result{}, domain.ErrUnavailable
		}
	}
	return out, nil
}
func (*Store) Execute(ctx context.Context, a domain.Actor, key, fp, operation string, c domain.Command) (domain.Result, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.Result{}, e
	}
	body, e := community.Canonical(c)
	if e != nil {
		return domain.Result{}, domain.ErrInvalid
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_community.execute_v1($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb)`, args(a, key, fp, operation, body)...).Scan(&raw)
	if e != nil {
		return domain.Result{}, storageError(e)
	}
	return decode(raw, a)
}
func (*Store) Original(ctx context.Context, a domain.Actor, key string) (domain.Result, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.Result{}, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_community.original_v1($1,$2,$3,$4,$5,$6,$7,$8)`, args(a, key)...).Scan(&raw)
	if e != nil {
		return domain.Result{}, storageError(e)
	}
	return decode(raw, a)
}
func (*Store) Read(ctx context.Context, a domain.Actor, q domain.Query, p *domain.Position) (domain.ReadPage, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.ReadPage{}, e
	}
	query, e := community.Canonical(q)
	if e != nil {
		return domain.ReadPage{}, e
	}
	position, e := community.Canonical(p)
	if e != nil {
		return domain.ReadPage{}, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_community.read_v1($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9::jsonb)`, args(a, query, position)...).Scan(&raw)
	if e != nil {
		return domain.ReadPage{}, storageError(e)
	}
	var wire struct {
		Result       json.RawMessage  `json:"result"`
		NextPosition *domain.Position `json:"nextPosition"`
	}
	if len(raw) > 790528 || community.ClosedJSON(raw, &wire) != nil {
		return domain.ReadPage{}, domain.ErrUnavailable
	}
	result, e := decode(wire.Result, a)
	return domain.ReadPage{Result: result, Next: wire.NextPosition}, e
}
