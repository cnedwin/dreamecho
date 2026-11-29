package ports

import (
	"context"
	"dreamecho.local/core/internal/asset/domain"
)

// Exact metadata readback. Missing rows never certify that an unknown commit
// failed. These operations cannot insert a command, extend a grant or erase data.
type MediaOriginalReader interface {
	InspectLifecycle(context.Context, domain.Owner, string, string, string) (domain.LifecycleReceipt, error)
	InspectShare(context.Context, domain.Owner, domain.PlaytestShare) (domain.ShareSnapshot, error)
	InspectLicense(context.Context, domain.Owner, string, string) (domain.LicenseSnapshot, error)
	InspectErasure(context.Context, domain.Owner, string) (domain.ErasureSnapshot, error)
}
