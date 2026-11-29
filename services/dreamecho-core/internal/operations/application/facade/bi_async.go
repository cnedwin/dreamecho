package facade

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/ports"
)

var ErrBIAsyncUnavailable = errors.New("asynchronous BI unavailable")

// BIAsync executes one bounded, actual-identity transaction. No operation grants
// balances, changes upstream sources, or treats missing coverage as zero.
func (p *PublicCore) BIAsync(ctx context.Context, subject identity.Subject, action, purpose, from, to string, budget int) (json.RawMessage, error) {
	if p == nil || p.config.UnitOfWork == nil || p.config.Identity == nil || p.config.Coordinator == nil || p.config.Validator == nil || !routingDependencyPresent(p.config.BIAsyncStore) {
		return nil, ErrBIAsyncUnavailable
	}
	if action != "read" && action != "process" && action != "erase" {
		return nil, ErrBIAsyncUnavailable
	}
	role := "OPERATOR"
	if action == "erase" {
		role = "PLAYER"
	}
	if action == "read" && purpose != "operational_reporting" && purpose != "financial_reporting" {
		return nil, ErrBIAsyncUnavailable
	}
	if action == "process" && (budget < 1 || budget > 128) {
		return nil, ErrBIAsyncUnavailable
	}
	if action == "read" {
		start, e := time.Parse("2006-01-02", from)
		if e != nil {
			return nil, ErrBIAsyncUnavailable
		}
		end, e := time.Parse("2006-01-02", to)
		if e != nil || !start.Before(end) || end.Sub(start) > 31*24*time.Hour {
			return nil, ErrBIAsyncUnavailable
		}
	}
	request := ports.BIAsyncRequest{TenantID: subject.TenantID, PrincipalID: subject.PrincipalID, Region: subject.Region, SessionEpoch: subject.SessionEpoch, AuthorizationVersion: subject.AuthorizationVersion, ExpiresAt: subject.ExpiresAt, Purpose: purpose, From: from, To: to, Budget: budget}
	var raw []byte
	k, e := p.config.UnitOfWork.Within(WithSubject(ctx, subject, role), ownerScope(subject), func(tx context.Context) error {
		check := func() error {
			if e := p.config.Identity.AuthorizeInTransaction(tx, subject, role, time.Now()); e != nil {
				return e
			}
			return p.contentAuthority(tx, PublicRequest{Subject: subject}, true)
		}
		if e := check(); e != nil {
			return e
		}
		var e error
		switch action {
		case "read":
			raw, e = p.config.BIAsyncStore.Read(tx, request)
		case "process":
			raw, e = p.config.BIAsyncStore.Process(tx, request)
		case "erase":
			raw, e = p.config.BIAsyncStore.Erase(tx, request)
		}
		if e != nil {
			return e
		}
		if len(raw) > 262144 || !json.Valid(raw) {
			return ErrBIAsyncUnavailable
		}
		ref := "BIAsyncReportV1"
		if action == "erase" {
			ref = "BIAsyncErasureV1"
		} else if action == "process" {
			ref = "BIAsyncProcessResultV1"
		}
		raw, e = canonical(raw)
		if e != nil || p.config.Validator.Validate("#/$defs/"+ref, raw) != nil {
			return ErrBIAsyncUnavailable
		}
		return check()
	})
	if e != nil || k != Committed {
		return nil, ErrBIAsyncUnavailable
	}
	return json.RawMessage(raw), nil
}
