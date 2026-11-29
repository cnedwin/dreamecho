package ports

import (
	"context"
	"time"
)

// TerminalTimeReader reads immutable receipt metadata without body authority.
type TerminalTimeReader interface {
	TerminalTime(context.Context, Scope, Identity) (time.Time, error)
}
