package facade

import "dreamecho.local/core/internal/community/domain"

type Actor = domain.Actor
type Command = domain.Command
type Query = domain.Query
type Result = domain.Result

var (
	ErrInvalid     = domain.ErrInvalid
	ErrConflict    = domain.ErrConflict
	ErrNotFound    = domain.ErrNotFound
	ErrUnknown     = domain.ErrUnknown
	ErrUnavailable = domain.ErrUnavailable
)

func ValidKey(s string) bool { return domain.ValidKey(s) }
