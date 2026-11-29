//go:build windows

package local

import (
	"context"
	"dreamecho.local/core/internal/asset/application/codec"
	"dreamecho.local/core/internal/asset/domain"
	"os"
	"syscall"
	"unsafe"
)

var visualLockFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")

// A permanent metadata lock file carries a kernel-owned byte-range lock. The
// kernel releases it on process death; its presence never proves an erase.
func (s *Store) lockVisual(ctx context.Context, id domain.ImageVideoStageIdentity) (func(), error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if s == nil || s.root == nil {
		return nil, domain.ErrUnavailable
	}
	h, e := codec.ImageVideoIdentityHash(id)
	if e != nil {
		return nil, e
	}
	f, e := s.root.OpenFile("visual_lock_"+h[7:], os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	var overlapped syscall.Overlapped
	ok, _, callError := visualLockFileEx.Call(f.Fd(), 3, 0, 1, 0, uintptr(unsafe.Pointer(&overlapped)))
	if ok == 0 {
		f.Close()
		return nil, callError
	}
	return func() { _ = f.Close() }, nil
}
