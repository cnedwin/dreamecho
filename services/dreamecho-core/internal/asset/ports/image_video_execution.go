package ports

import (
	"context"
	"dreamecho.local/core/internal/asset/domain"
)

// Implementations must inspect/decode the supplied exact bounded bytes. A
// supplier duration, HTTP content-type or signed declaration is insufficient.
type ImageVideoActualProbe interface {
	ProbeVideo(context.Context, string, []byte, domain.ImageVideoProbeBudget) (domain.ImageVideoByteEvidence, error)
}

type ImageVideoQuarantineStore interface {
	StageVisual(context.Context, domain.ImageVideoStageIdentity, string, []byte, []byte) (domain.ImageVideoQuarantineStage, error)
	RecoverVisual(context.Context, domain.ImageVideoStageIdentity, []byte) (domain.ImageVideoQuarantineStage, []byte, error)
	RecoverVisualIntent(context.Context, domain.ImageVideoStageIdentity, string, string, int64, []byte) (domain.ImageVideoQuarantineStage, []byte, error)
	EraseVisual(context.Context, domain.ImageVideoStageIdentity) error
	VerifyVisualErased(context.Context, domain.ImageVideoStageIdentity) error
	AcknowledgeVisual(context.Context, domain.ImageVideoStageIdentity) error
	VisualTombstoned(context.Context, domain.ImageVideoStageIdentity) (bool, error)
	ReadVisualRange(context.Context, domain.ImageVideoStageIdentity, int64, int64) ([]byte, error)
}
