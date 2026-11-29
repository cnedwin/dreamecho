package httptransport

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	identity "dreamecho.local/core/internal/identity/application/facade"
)

type bearerRecordingAuthorizer struct {
	calls       int
	token, role string
}

func (a *bearerRecordingAuthorizer) Authenticate(_ context.Context, token, role string) (identity.Subject, error) {
	a.calls++
	a.token, a.role = token, role
	return identity.Subject{}, nil
}

func TestIndependentMediaTransportPassesBareCredentialToIdentity(t *testing.T) {
	for _, role := range []string{"PLAYER", "AUTHOR", "OPERATOR"} {
		a := &bearerRecordingAuthorizer{}
		r := httptest.NewRequest("POST", "/api/dreamecho/v1/media/read-leases", nil)
		r.Header.Set("Authorization", "Bearer synthetic.header.signature")
		if _, err := authenticateHTTPBearer(a, r, role); err != nil || a.calls != 1 || a.token != "synthetic.header.signature" || a.role != role {
			t.Fatal("HTTP scheme leaked into the identity credential", err)
		}
	}
}

func TestAmbiguousBearerNeverReachesIdentity(t *testing.T) {
	for _, values := range [][]string{nil, {""}, {"Bearer "}, {"bearer credential"}, {"Bearer a b"}, {"Bearer a\tb"}, {"Bearer a,b"}, {"Bearer " + strings.Repeat("a", 8200)}, {"Bearer first", "Bearer second"}} {
		a := &bearerRecordingAuthorizer{}
		r := httptest.NewRequest("GET", "/api/dreamecho/v1/media/status", nil)
		for _, value := range values {
			r.Header.Add("Authorization", value)
		}
		if _, err := authenticateHTTPBearer(a, r, "PLAYER"); err == nil || a.calls != 0 {
			t.Fatal("ambiguous bearer reached identity")
		}
	}
}
