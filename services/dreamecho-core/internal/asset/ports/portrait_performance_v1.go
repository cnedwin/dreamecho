package ports

import (
	"context"
	"dreamecho.local/core/internal/asset/domain"
	"encoding/json"
	"time"
)

// Optional and default closed. Capture runs in the caller's real Core TxB.
type PortraitRepository interface {
	WithinPortraitCapture(context.Context, func(context.Context) error) error
	PortraitSelections(context.Context, domain.Scope, []string) ([]domain.PortraitSelection, error)
	PortraitCaptureCapacity(context.Context, domain.Scope, int, int) error
	RegisterPortraitPresentation(context.Context, domain.Scope, domain.PortraitPresentation) error
	ReadPortraitPresentation(context.Context, domain.Scope, string, string) (domain.PortraitPresentation, error)
	PortraitSourceDeadline(context.Context, domain.Scope, json.RawMessage, []string) (time.Time, error)
}
