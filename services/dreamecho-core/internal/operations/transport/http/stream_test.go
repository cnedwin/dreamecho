package httptransport

import (
	"context"
	identity "dreamecho.local/core/internal/identity/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type streamApplication struct {
	pages []core.PublicStreamPage
	calls int
}

func (a *streamApplication) Execute(context.Context, core.PublicRequest) (core.PublicResponse, error) {
	panic("stream must not call business Execute")
}
func (a *streamApplication) ReadStreamPage(context.Context, core.PublicRequest, string) (core.PublicStreamPage, error) {
	a.calls++
	if a.calls <= len(a.pages) {
		return a.pages[a.calls-1], nil
	}
	return core.PublicStreamPage{Frames: []core.PublicStreamFrame{}}, nil
}

type deadlineWriter struct {
	*httptest.ResponseRecorder
	deadlines int
}

func (w *deadlineWriter) SetWriteDeadline(time.Time) error { w.deadlines++; return nil }
func progressFrame() core.PublicStreamFrame {
	raw, _ := json.Marshal(map[string]any{"eventId": "de_event_" + strings.Repeat("0", 26), "schemaVersion": "1", "runId": "de_run_" + strings.Repeat("0", 26), "turnId": "de_turn_" + strings.Repeat("0", 26), "attempt": 1, "sequence": 0, "occurredAt": "2026-10-31T00:00:00Z", "commitStatus": "not_started", "eventType": "generation.progress", "payload": map[string]any{"phase": "context", "completedSteps": 0, "totalSteps": 2}})
	return core.PublicStreamFrame{Cursor: strings.Repeat("c", 32), JSON: raw}
}
func TestStreamUsesTypedControlFrameAndReauthorizesWithoutBusinessExecution(t *testing.T) {
	auth := &authFixture{}
	h := handlerFixture(t, auth, &appFixture{})
	control, _ := json.Marshal(map[string]any{"kind": "snapshot_required", "runId": "de_run_" + strings.Repeat("0", 26), "snapshotRequired": true, "reason": "governance_epoch_changed", "snapshotPath": "/api/dreamecho/v1/runs/de_run_" + strings.Repeat("0", 26)})
	source := &streamApplication{pages: []core.PublicStreamPage{{Frames: []core.PublicStreamFrame{progressFrame()}}, {SnapshotRequired: control}}}
	h.application = source
	h.streamOptions.PollInterval = 10 * time.Millisecond
	r := httptest.NewRequest("GET", "/api/dreamecho/v1/runs/de_run_"+strings.Repeat("0", 26)+"/events", nil)
	r.Header.Set("Authorization", "Bearer opaque")
	w := &deadlineWriter{ResponseRecorder: httptest.NewRecorder()}
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/event-stream") || !strings.Contains(w.Body.String(), "generation.progress") || !strings.Contains(w.Body.String(), "snapshot_required") || w.deadlines < 2 || auth.calls < 3 {
		t.Fatalf("unsafe stream %d %s calls=%d deadlines=%d", w.Code, w.Body.String(), auth.calls, w.deadlines)
	}
	if len(h.streamOwners) != 0 || len(h.streamSlots) != 0 {
		t.Fatal("connection slot leaked")
	}
}
func TestStreamRefusesMalformedPrivateFramesBeforeSendingHeaders(t *testing.T) {
	h := handlerFixture(t, &authFixture{}, &appFixture{})
	h.application = &streamApplication{pages: []core.PublicStreamPage{{Frames: []core.PublicStreamFrame{{Cursor: strings.Repeat("c", 32), JSON: []byte(`{"secret":"PRIVATE"}`)}}}}}
	r := httptest.NewRequest("GET", "/api/dreamecho/v1/runs/de_run_"+strings.Repeat("0", 26)+"/events", nil)
	r.Header.Set("Authorization", "Bearer opaque")
	w := &deadlineWriter{ResponseRecorder: httptest.NewRecorder()}
	h.ServeHTTP(w, r)
	if w.Code != 503 || strings.Contains(w.Body.String(), "PRIVATE") {
		t.Fatal("private invalid event escaped", w.Code, w.Body.String())
	}
}
func TestStreamFirstPollDistinguishesStorageFailureFromRevocation(t *testing.T) {
	for _, item := range []struct {
		name    string
		failure error
		status  int
	}{{"storage", errors.New("private storage failure"), 503}, {"revoked", identity.ErrUnauthorized, 401}} {
		t.Run(item.name, func(t *testing.T) {
			auth := &authFixture{err: item.failure, failAt: 2}
			h := handlerFixture(t, auth, &appFixture{})
			source := &streamApplication{}
			h.application = source
			w := request(h, "GET", "/api/dreamecho/v1/runs/de_run_"+strings.Repeat("0", 26)+"/events", "", nil)
			if w.Code != item.status || source.calls != 0 || strings.Contains(w.Body.String(), "private") {
				t.Fatalf("unsafe initial stream authentication failure: %d %s", w.Code, w.Body.String())
			}
		})
	}
}
func TestStreamConnectionLimitsAreBoundedAndReleased(t *testing.T) {
	h := handlerFixture(t, &authFixture{}, &appFixture{})
	if !h.acquireStream("owner") || !h.acquireStream("owner") || h.acquireStream("owner") {
		t.Fatal("principal connection budget ignored")
	}
	h.releaseStream("owner")
	if !h.acquireStream("owner") {
		t.Fatal("principal connection did not release")
	}
	h.releaseStream("owner")
	h.releaseStream("owner")
	if len(h.streamOwners) != 0 {
		t.Fatal("principal bookkeeping retained after release")
	}
}
