package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type PreferenceDecoder interface {
	PreferenceForgetDecoder
	DecodeAddress([]byte) (domain.DecodedAddressPreference, error)
	DecodeCorrection([]byte) (domain.DecodedAddressPreference, error)
}
type PreferenceStore interface {
	PreferenceForgetStore
	LockPreferenceKey(context.Context, domain.AccountScope, string, string) error
	InspectPreference(context.Context, domain.AccountScope, string, string, string) (domain.PreferenceWriteResult, error)
	ApplyAddressPreference(context.Context, domain.AccountScope, domain.PersistAddressPreference) (domain.PreferenceWriteResult, error)
	CurrentPreference(context.Context, domain.AccountScope) (domain.CurrentPreference, error)
	ReadPreferenceSource(context.Context, domain.AccountScope, domain.PreferenceSourceQuery) (domain.PreferenceSourceResult, error)
}
