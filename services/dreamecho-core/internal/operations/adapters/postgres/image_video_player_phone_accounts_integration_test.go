//go:build integration

package postgres_test

import (
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
)

type playerPhoneAccount struct {
	Turn     *privatePlaytestHTTPTurn
	Service  *core.ImageVideoExecutionService
	Registry *productionAuthorRegistryFixture
	Player   *httpFixture
	Handler  http.Handler
	Plan     map[string]any
	Selector map[string]any
	Calls    *atomic.Int32
	PNG      []byte
	Story    func() string
}

func withPlayerPhoneAccounts(t *testing.T, use func(a, b playerPhoneAccount)) {
	t.Helper()
	playerVisualGeneratedPNGScenarioWithin(t, func(turn *privatePlaytestHTTPTurn, svc *core.ImageVideoExecutionService, registry *productionAuthorRegistryFixture, player *httpFixture, handler http.Handler, plan, selector map[string]any, calls *atomic.Int32, png []byte, story func() string) bool {
		a := playerPhoneAccount{turn, svc, registry, player, handler, plan, selector, calls, png, story}
		t.Run("account_b", func(t *testing.T) {
			f := newPrivatePlaytestHTTPUsingCurrentDatabase(t)
			draft := f.draft(t)
			grant := f.grant(t, draft, "dreamecho_phone_grant_b")
			launch := f.launch(t, privatePlaytestGrantID(grant), "dreamecho_phone_launch_b")
			turn := privatePlaytestHTTPTurnFromLaunch(t, f, grant, launch)
			turn, plan, selector := playerVisualCommittedFixtureFromTurn(t, turn)
			playerVisualGeneratedPNGScenarioFromCommitted(t, turn, plan, selector, func(turn *privatePlaytestHTTPTurn, svc *core.ImageVideoExecutionService, registry *productionAuthorRegistryFixture, player *httpFixture, handler http.Handler, plan, selector map[string]any, calls *atomic.Int32, png []byte, story func() string) bool {
				b := playerPhoneAccount{turn, svc, registry, player, handler, plan, selector, calls, png, story}
				if a.Turn.fixture.playerScope.PrincipalID == b.Turn.fixture.playerScope.PrincipalID {
					t.Fatal("phone accounts must have distinct player principals")
				}
				use(a, b)
				return true
			}, 480*time.Second)
		})
		return true
	}, 480*time.Second)
}
