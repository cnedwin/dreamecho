package ports

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
)

type RevisionDecoder interface {
	DecodeUpdate(string, string, []byte) (domain.DecodedCreate, error)
}
type RevisionStore interface {
	LockUpdateKey(context.Context, domain.Scope, string) error
	InspectUpdate(context.Context, domain.Scope, string, string, string) (domain.Update, error)
	UpdateDraft(context.Context, domain.Scope, domain.PersistUpdate) (domain.Update, error)
	GetHead(context.Context, domain.Scope, string) (domain.DraftHead, error)
	ReadRevision(context.Context, domain.Scope, string, uint64) (domain.RevisionSnapshot, error)
	EraseRevision(context.Context, domain.Scope, domain.RevisionErasureCommand) (domain.ErasureResult, error)
}
