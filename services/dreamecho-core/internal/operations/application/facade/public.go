package facade

import (
	"context"
	identity "dreamecho.local/core/internal/identity/application/facade"
)

// PublicRequest has already passed canonical HTTP validation and authentication.
// Subject retains private verification evidence and must be rechecked in writes.
type PublicRequest struct {
	OperationID               string
	Subject                   identity.Subject
	Parameters                map[string]string
	IdempotencyKey, RequestID string
	Body                      []byte
}
type PublicResponse struct {
	Status  int
	Body    []byte
	Headers map[string]string
}
type PublicApplication interface {
	Execute(context.Context, PublicRequest) (PublicResponse, error)
}
type PublicFailure struct {
	Status    int
	Code      string
	Retryable bool
}

func (f PublicFailure) Error() string { return f.Code }

// DetailedPublicFailure carries only finite, contract-validated problem details.
// Private definitions and raw repository errors never belong in this payload.
type DetailedPublicFailure struct {
	PublicFailure
	Details map[string]any
}

func (f DetailedPublicFailure) Unwrap() error { return f.PublicFailure }

type subjectContextKey struct{}
type authenticatedSubject struct {
	subject identity.Subject
	role    string
}

// WithSubject preserves verified authority for the guarded composition UoW.
func WithSubject(ctx context.Context, s identity.Subject, role string) context.Context {
	return context.WithValue(ctx, subjectContextKey{}, authenticatedSubject{s, role})
}
func SubjectFromContext(ctx context.Context) (identity.Subject, string, bool) {
	v, ok := ctx.Value(subjectContextKey{}).(authenticatedSubject)
	return v.subject, v.role, ok
}
