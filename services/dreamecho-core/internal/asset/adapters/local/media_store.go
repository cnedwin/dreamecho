// Package local provides an opt-in controlled local object store, without HTTP
// fetches, provider credentials, author-supplied paths or directory traversal.
package local

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"regexp"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
)

var objectKey = regexp.MustCompile(`^media_[0-9a-f]{64}$`)

type Store struct{ root *os.Root }

var _ ports.ObjectStore = (*Store)(nil)

// Open requires an existing explicitly configured root. It does not create or
// enumerate arbitrary directories and keeps all later operations in os.Root.
func Open(directory string) (*Store, error) {
	if directory == "" {
		return nil, domain.ErrUnavailable
	}
	r, e := os.OpenRoot(directory)
	if e != nil {
		return nil, e
	}
	return &Store{root: r}, nil
}
func (s *Store) Close() error {
	if s == nil || s.root == nil {
		return nil
	}
	return s.root.Close()
}
func sum(b []byte) string { h := sha256.Sum256(b); return "sha256:" + hex.EncodeToString(h[:]) }
func (s *Store) Put(ctx context.Context, source io.Reader, limit int64) (out domain.StoredObject, err error) {
	if s == nil || s.root == nil || source == nil || limit < 1 || limit > domain.MaxAssetBytes {
		return out, domain.ErrInvalid
	}
	var entropy [32]byte
	if _, err = rand.Read(entropy[:]); err != nil {
		return out, err
	}
	key := "media_" + hex.EncodeToString(entropy[:])
	f, err := s.root.OpenFile(key, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return out, err
	}
	keep := false
	defer func() {
		_ = f.Close()
		if !keep {
			_ = s.root.Remove(key)
		}
	}()
	h := sha256.New()
	buf := make([]byte, domain.ChunkBytes)
	for {
		if err = ctx.Err(); err != nil {
			return out, err
		}
		n, readErr := io.ReadFull(source, buf)
		if n > 0 {
			out.Bytes += int64(n)
			if out.Bytes > limit {
				return domain.StoredObject{}, domain.ErrInvalid
			}
			chunk := buf[:n]
			if _, err = f.Write(chunk); err != nil {
				return domain.StoredObject{}, err
			}
			_, _ = h.Write(chunk)
			out.ChunkHashes = append(out.ChunkHashes, sum(chunk))
		}
		if errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF) {
			break
		}
		if readErr != nil {
			return domain.StoredObject{}, readErr
		}
	}
	if out.Bytes < 1 {
		return domain.StoredObject{}, domain.ErrInvalid
	}
	if err = f.Sync(); err != nil {
		return domain.StoredObject{}, err
	}
	if err = f.Close(); err != nil {
		return domain.StoredObject{}, err
	}
	out.ObjectVersionID = key
	out.ContentHash = "sha256:" + hex.EncodeToString(h.Sum(nil))
	keep = true
	return out, nil
}
func (s *Store) ReadRange(ctx context.Context, key string, start, length int64) ([]byte, error) {
	if s == nil || s.root == nil || !objectKey.MatchString(key) || start < 0 || length < 1 || length > domain.MaxRangeBytes+2*domain.ChunkBytes {
		return nil, domain.ErrInvalid
	}
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	f, e := s.root.Open(key)
	if e != nil {
		return nil, domain.ErrUnavailable
	}
	defer f.Close()
	i, e := f.Stat()
	if e != nil || !i.Mode().IsRegular() || i.Size() > domain.MaxAssetBytes || start > i.Size()-length {
		return nil, domain.ErrUnavailable
	}
	b := make([]byte, length)
	if _, e = f.ReadAt(b, start); e != nil {
		return nil, domain.ErrUnavailable
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	return b, nil
}
func (s *Store) Erase(ctx context.Context, key string) error {
	if s == nil || s.root == nil || !objectKey.MatchString(key) {
		return domain.ErrInvalid
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	e := s.root.Remove(key)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	return e
}
