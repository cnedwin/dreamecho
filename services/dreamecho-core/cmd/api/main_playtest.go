package main

import (
	"context"
	"errors"
	"time"

	development "dreamecho.local/core/internal/identity/adapters/development"
	identity "dreamecho.local/core/internal/identity/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/ports"
)

// The disposable controller installs only the immutable fixed assignment after
// both real accounts have committed. Core initializes each actual Subject's own
// witness. Resume verifies originals and never creates or repairs a witness.
func admitDevelopmentPlaytestParticipants(ctx context.Context, uow ports.UnitOfWork, ids *identity.Service, issuer *development.Issuer, player, author identity.DevelopmentAccount, configurationHash, startup string, issuedAt time.Time) error {
	playerToken, e := issuer.IssuePlayer(player, issuedAt)
	if e != nil {
		return e
	}
	authorToken, e := issuer.IssueAuthor(author, issuedAt)
	if e != nil {
		return e
	}
	for _, token := range []string{playerToken, authorToken} {
		subject, e := ids.Decode(token, time.Now())
		if e != nil {
			return e
		}
		scope := core.Scope{TenantID: subject.TenantID, PrincipalID: subject.PrincipalID, Region: subject.Region}
		deadline := time.Now().Add(10 * time.Second)
		for {
			knowledge, e := uow.Within(ctx, scope, func(tx context.Context) error {
				if startup == "fresh" {
					_, e := ids.InitializePlaytestParticipant(tx, subject, configurationHash)
					return e
				}
				_, e := ids.VerifyPlaytestParticipant(tx, subject, configurationHash)
				return e
			})
			if e == nil && knowledge == core.Committed {
				break
			}
			if knowledge != core.KnownNotCommitted || startup != "fresh" || !errors.Is(e, identity.ErrPlaytestUnavailable) || !time.Now().Before(deadline) {
				return errors.New("original private participant initialization or verification denied")
			}
			// Only the acknowledged absent-assignment rollback is polled. Unknown
			// COMMIT, duplicate initialization and changed configuration stop startup.
			timer := time.NewTimer(100 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	return nil
}
