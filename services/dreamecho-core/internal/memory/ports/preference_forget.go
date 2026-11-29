package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type PreferenceForgetDecoder interface {
	DecodeForget([]byte) (domain.DecodedAddressPreferenceForget, error)
}
type PreferenceForgetStore interface {
	InspectPreferenceForget(context.Context, domain.AccountScope, string, string) (domain.PreferenceForgetWriteResult, error)
	ApplyAddressPreferenceForget(context.Context, domain.AccountScope, domain.PersistAddressPreferenceForget) (domain.PreferenceForgetWriteResult, error)
}
