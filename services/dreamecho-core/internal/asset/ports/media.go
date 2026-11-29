package ports

import (
	"context"
	"dreamecho.local/core/internal/asset/domain"
	"io"
)

type UnitOfWork interface {
	Within(context.Context, domain.Scope, func(context.Context) error) (domain.Knowledge, error)
}

// Repository methods run only inside a scoped Core transaction. The current
// asset, grant, license and version rows are locked until that transaction ends.
type Repository interface {
	InstallLicense(context.Context, domain.Owner, domain.License) error
	RevokeLicense(context.Context, domain.Owner, string, string) error
	License(context.Context, domain.Owner, string, string, string) (domain.License, error)
	InspectImport(context.Context, domain.Owner, string, string) (domain.ImportReceipt, error)
	Register(context.Context, domain.ImportCommand, domain.Version, domain.ImportReceipt) (domain.ImportReceipt, error)
	ShareForPlaytest(context.Context, domain.Owner, domain.PlaytestShare) error
	BindCue(context.Context, domain.Owner, domain.CueBinding) error
	PresentationMedia(context.Context, domain.Scope, string) ([]domain.PresentationMedia, error)
	LockReadAuthority(context.Context, domain.Scope, domain.Reference) error
	Authorize(context.Context, domain.Scope, domain.Reference) (domain.ReadAuthorization, error)
	ChangeLifecycle(context.Context, domain.Owner, string, string, string) (domain.LifecycleReceipt, error)
	PendingErasures(context.Context, domain.Owner, string) ([]domain.ErasureJob, error)
	AcknowledgeErasure(context.Context, domain.ErasureJob) error
}

// No remote locator or filesystem path is accepted. Implementations receive
// only opaque, server-issued immutable object versions. No I/O occurs in a UoW.
type ObjectStore interface {
	Put(context.Context, io.Reader, int64) (domain.StoredObject, error)
	ReadRange(context.Context, string, int64, int64) ([]byte, error)
	Erase(context.Context, string) error
}
