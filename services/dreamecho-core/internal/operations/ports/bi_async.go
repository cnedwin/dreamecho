package ports

import (
	"context"
	"time"
)

// BIAsyncRequest contains only the verified identity and bounded query inputs.
type BIAsyncRequest struct {
	TenantID, PrincipalID, Region      string
	SessionEpoch, AuthorizationVersion uint64
	ExpiresAt                          time.Time
	Purpose, From, To                  string
	Budget                             int
}

type BIAsyncStore interface {
	Read(context.Context, BIAsyncRequest) ([]byte, error)
	Process(context.Context, BIAsyncRequest) ([]byte, error)
	Erase(context.Context, BIAsyncRequest) ([]byte, error)
}
