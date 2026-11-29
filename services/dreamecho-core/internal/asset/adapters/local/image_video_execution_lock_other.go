//go:build !windows && !darwin && !linux

package local

import (
	"context"
	"dreamecho.local/core/internal/asset/domain"
)

// A deployment on another OS must install its own real cross-process storage
// locking adapter; a process-local mutex cannot prove physical erase ordering.
func (s *Store) lockVisual(context.Context, domain.ImageVideoStageIdentity) (func(), error) {
	return nil, domain.ErrUnavailable
}
