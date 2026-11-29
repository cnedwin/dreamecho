package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"time"
)

var _ ports.ActorPrivateCastBudgetStore = (*Store)(nil)

func (s *Store) FreezeActorPrivateCastQuote(ctx context.Context, v domain.Scope, p domain.ActorPrivateCastPlan) (string, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return "", e
	}
	var now time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return "", e
	}
	if e = p.Validate(now); e != nil {
		return "", e
	}
	raw, e := json.Marshal(p)
	if e != nil {
		return "", e
	}
	raw, e = jsoncanonicalizer.Transform(raw)
	if e != nil {
		return "", e
	}
	hash, e := wire.CanonicalHash(raw)
	if e != nil {
		return "", e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.actor_private_cast_quotes_v1(tenant_id,principal_id,region,quote_id,plan_hash,plan_json)VALUES($1,$2,$3,$4,$5,$6)`, v.TenantID, v.PrincipalID, v.Region, p.QuoteID, hash, string(raw))
	return hash, e
}
func (s *Store) BindActorPrivateCastAdmission(ctx context.Context, c ports.ActorPrivateCastAdmission) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.actor_private_cast_admissions_v1(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,quote_id,plan_hash,commit_key,request_fingerprint)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, args(c.Scope, c.Identity.TurnID, c.Identity.RunID, c.QuoteID, c.PlanHash, c.Identity.CommitKey, c.Identity.InputFingerprint)...)
	return e
}

func (s *Store) ReadActorPrivateCastQuote(ctx context.Context, v domain.Scope, quoteID string) (domain.ActorPrivateCastPlan, string, error) {
	var plan domain.ActorPrivateCastPlan
	tx, e := platform.Session(ctx)
	if e != nil {
		return plan, "", e
	}
	var raw, hash string
	e = tx.QueryRow(ctx, `SELECT plan_json,plan_hash FROM dreamecho_operations.actor_private_cast_quotes_v1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND quote_id=$4`, v.TenantID, v.PrincipalID, v.Region, quoteID).Scan(&raw, &hash)
	if e != nil {
		return plan, "", missing(e)
	}
	if json.Unmarshal([]byte(raw), &plan) != nil {
		return plan, "", domain.ErrActorPrivateRejected
	}
	return plan, hash, nil
}
func (s *Store) ReadActorPrivateAcceptedCast(ctx context.Context, v domain.Scope, id domain.Identity) (domain.ActorPrivateCastPlan, string, error) {
	var out domain.ActorPrivateCastPlan
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, "", e
	}
	var raw, hash string
	e = tx.QueryRow(ctx, `SELECT q.plan_json,q.plan_hash FROM dreamecho_operations.actor_private_cast_admissions_v1 a JOIN dreamecho_operations.actor_private_cast_quotes_v1 q USING(tenant_id,principal_id,region,quote_id,plan_hash)WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id,a.commit_key,a.request_fingerprint)=($1,$2,$3,$4,$5,$6,$7,$8,$9)`, args(v, id.TurnID, id.RunID, id.CommitKey, id.InputFingerprint)...).Scan(&raw, &hash)
	if e != nil {
		return out, "", missing(e)
	}
	if json.Unmarshal([]byte(raw), &out) != nil {
		return out, "", domain.ErrActorPrivateRejected
	}
	return out, hash, nil
}
