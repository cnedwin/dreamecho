package httptransport

import (
	"net/http"
	"strings"

	identity "dreamecho.local/core/internal/identity/application/facade"
)

// Authorizer accepts the credential, not the HTTP scheme. Keep one exact
// parser for the independent JSON, binary and multipart transports.
func authenticateHTTPBearer(authorizer Authorizer, r *http.Request, role string) (identity.Subject, error) {
	if authorizer == nil || r == nil || (role != "PLAYER" && role != "AUTHOR" && role != "OPERATOR") {
		return identity.Subject{}, identity.ErrUnauthorized
	}
	value, ok := singleHeader(r.Header, "Authorization")
	if !ok || !strings.HasPrefix(value, "Bearer ") || len(value) > 8200 {
		return identity.Subject{}, identity.ErrUnauthorized
	}
	token := strings.TrimPrefix(value, "Bearer ")
	if token == "" || strings.ContainsAny(token, " \t\r\n,") {
		return identity.Subject{}, identity.ErrUnauthorized
	}
	return authorizer.Authenticate(r.Context(), token, role)
}
