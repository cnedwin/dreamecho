//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"dreamecho.local/core/internal/content/adapters/definition"
	adapter "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	platform "dreamecho.local/core/platform/postgres"
)

// These observers delegate all authentication and expiry decisions to the real
// AES-GCM codecs. Their only test function is to expose successful admission.
type observedCharacterCursor struct {
	ports.CharacterCursorCodec
	position domain.CharacterPosition
	admitted chan struct{}
	once     sync.Once
}

func (c *observedCharacterCursor) Encode(s domain.Scope, q domain.CharacterListQuery, p domain.CharacterPosition) (string, error) {
	raw, e := c.CharacterCursorCodec.Encode(s, q, p)
	if e == nil {
		c.position = p
	}
	return raw, e
}

func (c *observedCharacterCursor) Decode(s domain.Scope, q domain.CharacterListQuery, raw string) (domain.CharacterPosition, error) {
	p, e := c.CharacterCursorCodec.Decode(s, q, raw)
	if e == nil {
		c.once.Do(func() { close(c.admitted) })
	}
	return p, e
}

type observedDraftCursor struct {
	ports.DraftCatalogCursorCodec
	position domain.DraftCatalogPosition
	admitted chan struct{}
	once     sync.Once
}

func (c *observedDraftCursor) Encode(s domain.Scope, q domain.DraftListQuery, p domain.DraftCatalogPosition) (string, error) {
	raw, e := c.DraftCatalogCursorCodec.Encode(s, q, p)
	if e == nil {
		c.position = p
	}
	return raw, e
}

func (c *observedDraftCursor) Decode(s domain.Scope, q domain.DraftListQuery, raw string) (domain.DraftCatalogPosition, error) {
	p, e := c.DraftCatalogCursorCodec.Decode(s, q, raw)
	if e == nil {
		c.once.Do(func() { close(c.admitted) })
	}
	return p, e
}

func holdCatalogOwner(f *draftFixture) func() {
	f.t.Helper()
	locked, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		k, e := f.within(context.Background(), func(ctx context.Context) error {
			if e := adapter.NewStore().LockCharacterOwner(ctx, f.scope); e != nil {
				return e
			}
			close(locked)
			<-release
			return nil
		})
		if e == nil && k != platform.Committed {
			e = errors.New("owner barrier did not commit")
		}
		done <- e
	}()
	var once sync.Once
	unblock := func() {
		once.Do(func() { close(release) })
	}
	f.t.Cleanup(func() {
		unblock()
		select {
		case e := <-done:
			if e != nil {
				f.t.Error(e)
			}
		case <-time.After(6 * time.Second):
			f.t.Error("owner barrier did not finish")
		}
	})
	select {
	case <-locked:
	case e := <-done:
		f.t.Fatal("owner barrier failed", e)
	case <-time.After(2 * time.Second):
		f.t.Fatal("owner barrier was not acquired")
	}
	return unblock
}

func awaitRealCatalogLockWait(f *draftFixture, admitted <-chan struct{}, pid <-chan int32) {
	f.t.Helper()
	select {
	case <-admitted:
	case <-time.After(time.Second):
		f.t.Fatal("real cursor was not valid before the owner wait")
	}
	var backend int32
	select {
	case backend = <-pid:
	case <-time.After(time.Second):
		f.t.Fatal("missing real PostgreSQL waiting backend")
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		var waiting bool
		e := f.admin.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_locks WHERE pid=$1 AND locktype='advisory' AND NOT granted)`, backend).Scan(&waiting)
		if e != nil {
			f.t.Fatal(e)
		}
		if waiting {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	f.t.Fatal("request did not wait at the real owner advisory barrier")
}

func TestCharacterAssetDirectoryRejectsCursorExpiringDuringOwnerLockWait(t *testing.T) {
	f := newDraftFixture(t)
	base := characterService(f)
	for _, label := range []string{"expiry_a", "expiry_b", "expiry_c"} {
		createCharacterNamed(f, base, label, label, []string{})
	}
	const ttl = 400 * time.Millisecond
	codec, e := definition.NewCharacterCursorCodec(bytes.Repeat([]byte{31}, 32), ttl)
	if e != nil {
		t.Fatal(e)
	}
	observed := &observedCharacterCursor{CharacterCursorCodec: codec, admitted: make(chan struct{})}
	svc := content.NewCharacterService(adapter.NewStore(), nil, observed)
	q := content.CharacterListQuery{Status: "active", Limit: 1}
	first := characterPage(f, svc, q)
	q.Cursor = first.NextCursor
	if q.Cursor == "" {
		t.Fatal("missing real continuation")
	}
	// Capture the actual server-issued continuation; issue its short-lived token
	// only after fixture setup and the waiting transaction are ready.
	position := observed.position
	unblock := holdCatalogOwner(f)
	pid := make(chan int32, 1)
	type result struct {
		page content.CharacterPage
		k    platform.CommitKnowledge
		e    error
	}
	done := make(chan result, 1)
	go func() {
		var page content.CharacterPage
		k, e := f.within(context.Background(), func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			var backend int32
			if e := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&backend); e != nil {
				return e
			}
			pid <- backend
			query := q
			query.Cursor = ""
			fresh, e := codec.Encode(f.scope, query, position)
			if e != nil {
				return e
			}
			query.Cursor = fresh
			page, e = svc.List(ctx, f.scope, query)
			return e
		})
		done <- result{page, k, e}
	}()
	awaitRealCatalogLockWait(f, observed.admitted, pid)
	time.Sleep(ttl + 30*time.Millisecond)
	unblock()
	got := <-done
	if got.k != platform.KnownNotCommitted || !errors.Is(got.e, content.ErrCharacterCursor) || got.page.Items != nil || got.page.Watermark != 0 || got.page.NextCursor != "" {
		t.Fatal("expired cursor delivered or renewed a role page after the real lock wait", got.k, got.e, len(got.page.Items), got.page.Watermark, got.page.NextCursor != "")
	}
}

func TestDraftCatalogRejectsCursorExpiringDuringOwnerLockWait(t *testing.T) {
	f := newDraftFixture(t)
	for _, label := range []string{"expiry_a", "expiry_b", "expiry_c"} {
		f.create(f.command(label, "en-US"))
	}
	const ttl = 400 * time.Millisecond
	codec, e := definition.NewDraftCatalogCursorCodec(bytes.Repeat([]byte{32}, 32), ttl)
	if e != nil {
		t.Fatal(e)
	}
	observed := &observedDraftCursor{DraftCatalogCursorCodec: codec, admitted: make(chan struct{})}
	svc := content.NewDraftCatalogService(adapter.NewStore(), observed)
	q := content.DraftListQuery{Limit: 1}
	first := draftCatalogPage(f, svc, q)
	q.Cursor = first.NextCursor
	if q.Cursor == "" {
		t.Fatal("missing real continuation")
	}
	// Capture the actual server-issued continuation; issue its short-lived token
	// only after fixture setup and the waiting transaction are ready.
	position := observed.position
	unblock := holdCatalogOwner(f)
	pid := make(chan int32, 1)
	type result struct {
		page content.DraftPage
		k    platform.CommitKnowledge
		e    error
	}
	done := make(chan result, 1)
	go func() {
		var page content.DraftPage
		k, e := f.within(context.Background(), func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			var backend int32
			if e := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&backend); e != nil {
				return e
			}
			pid <- backend
			query := q
			query.Cursor = ""
			fresh, e := codec.Encode(f.scope, query, position)
			if e != nil {
				return e
			}
			query.Cursor = fresh
			page, e = svc.ListDrafts(ctx, f.scope, query)
			return e
		})
		done <- result{page, k, e}
	}()
	awaitRealCatalogLockWait(f, observed.admitted, pid)
	time.Sleep(ttl + 30*time.Millisecond)
	unblock()
	got := <-done
	if got.k != platform.KnownNotCommitted || !errors.Is(got.e, content.ErrDraftCatalogCursor) || got.page.Items != nil || got.page.Watermark != 0 || got.page.NextCursor != "" {
		t.Fatal("expired cursor delivered or renewed a world page after the real lock wait", got.k, got.e, len(got.page.Items), got.page.Watermark, got.page.NextCursor != "")
	}
}
