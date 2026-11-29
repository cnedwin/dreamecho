//go:build darwin || linux

package local

import (
	"context"
	"os"
	"syscall"

	"dreamecho.local/core/internal/asset/application/codec"
	"dreamecho.local/core/internal/asset/domain"
)

// The permanent root-contained file carries a kernel lock released on process death.
func (s *Store) lockVisual(ctx context.Context, id domain.ImageVideoStageIdentity) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s == nil || s.root == nil {
		return nil, domain.ErrUnavailable
	}
	hash, err := codec.ImageVideoIdentityHash(id)
	if err != nil {
		return nil, err
	}
	file, err := s.root.OpenFile("visual_lock_"+hash[7:], os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		_ = file.Close()
		return nil, err
	}
	return func() { _ = file.Close() }, nil
}
