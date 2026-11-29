package httptransport

import (
	"context"
	core "dreamecho.local/core/internal/operations/application/facade"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"
)

type StreamOptions struct {
	MaximumDuration, PollInterval, WriteTimeout, HeartbeatInterval time.Duration
	MaxEvents, MaxBytes, GlobalConnections, PrincipalConnections   int
}

func boundedStreamOptions(v StreamOptions) (StreamOptions, error) {
	if v.MaximumDuration == 0 {
		v.MaximumDuration = 30 * time.Second
	}
	if v.PollInterval == 0 {
		v.PollInterval = 250 * time.Millisecond
	}
	if v.WriteTimeout == 0 {
		v.WriteTimeout = 4 * time.Second
	}
	if v.HeartbeatInterval == 0 {
		v.HeartbeatInterval = 5 * time.Second
	}
	if v.MaxEvents == 0 {
		v.MaxEvents = 128
	}
	if v.MaxBytes == 0 {
		v.MaxBytes = 65536
	}
	if v.GlobalConnections == 0 {
		v.GlobalConnections = 16
	}
	if v.PrincipalConnections == 0 {
		v.PrincipalConnections = 2
	}
	if v.MaximumDuration < 50*time.Millisecond || v.MaximumDuration > 30*time.Second || v.PollInterval < 10*time.Millisecond || v.PollInterval > time.Second || v.WriteTimeout <= 0 || v.WriteTimeout > 4*time.Second || v.HeartbeatInterval < 10*time.Millisecond || v.HeartbeatInterval > 5*time.Second || v.MaxEvents < 2 || v.MaxEvents > 128 || v.MaxBytes < 4096 || v.MaxBytes > 65536 || v.GlobalConnections < 1 || v.GlobalConnections > 16 || v.PrincipalConnections < 1 || v.PrincipalConnections > 2 {
		return v, errors.New("invalid bounded stream options")
	}
	return v, nil
}
func (h *Handler) acquireStream(owner string) bool {
	h.streamMu.Lock()
	defer h.streamMu.Unlock()
	if h.streamOwners[owner] >= h.streamOptions.PrincipalConnections {
		return false
	}
	select {
	case h.streamSlots <- struct{}{}:
		h.streamOwners[owner]++
		return true
	default:
		return false
	}
}
func (h *Handler) releaseStream(owner string) {
	h.streamMu.Lock()
	defer h.streamMu.Unlock()
	if h.streamOwners[owner] == 0 {
		return
	}
	h.streamOwners[owner]--
	if h.streamOwners[owner] == 0 {
		delete(h.streamOwners, owner)
	}
	<-h.streamSlots
}
func streamSnapshot(run, reason string) []byte {
	raw, _ := json.Marshal(map[string]any{"kind": "snapshot_required", "runId": run, "snapshotRequired": true, "reason": reason, "snapshotPath": "/api/dreamecho/v1/runs/" + run})
	return raw
}

func (h *Handler) serveRunEvents(w http.ResponseWriter, r *http.Request, ctx context.Context, route *route, request core.PublicRequest, bearer string) {
	source, ok := h.application.(core.PublicEventSource)
	if !ok {
		h.problem(w, request.RequestID, 503, "DREAMECHO_SERVICE_UNAVAILABLE", false)
		return
	}
	owner := request.Subject.TenantID + "/" + request.Subject.PrincipalID + "/" + strconv.FormatUint(request.Subject.SessionEpoch, 10)
	if !h.acquireStream(owner) {
		h.problem(w, request.RequestID, 429, "DREAMECHO_REQUEST_RATE_LIMITED", false)
		return
	}
	defer h.releaseStream(owner)
	started := false
	defer func() {
		if recover() != nil && !started {
			h.problem(w, request.RequestID, 503, "DREAMECHO_SERVICE_UNAVAILABLE", false)
		}
	}()
	controller := http.NewResponseController(w)
	streamContext, cancel := context.WithTimeout(ctx, h.streamOptions.MaximumDuration)
	defer cancel()
	frameRef := schemaRef(route.operation.Responses["200"].Content["text/event-stream"].Schema.Ref)
	if frameRef == "" {
		h.problem(w, request.RequestID, 503, "DREAMECHO_SERVICE_UNAVAILABLE", false)
		return
	}
	cursor := request.Parameters["Last-Event-ID"]
	poll := time.NewTicker(h.streamOptions.PollInterval)
	defer poll.Stop()
	lease := time.NewTimer(h.streamOptions.MaximumDuration)
	defer lease.Stop()
	count, written := 0, 0
	lastWrite := time.Now()
	write := func(raw []byte) bool {
		if written+len(raw) > h.streamOptions.MaxBytes {
			return false
		}
		if controller.SetWriteDeadline(time.Now().Add(h.streamOptions.WriteTimeout)) != nil {
			return false
		}
		n, e := w.Write(raw)
		written += n
		if e != nil || n != len(raw) {
			return false
		}
		if controller.Flush() != nil {
			return false
		}
		lastWrite = time.Now()
		return true
	}
	control := func(raw []byte) bool {
		if h.validator.Validate("#/$defs/SnapshotRequired", raw) != nil || h.validator.Validate(frameRef, raw) != nil {
			return false
		}
		return write(append(append([]byte("data: "), raw...), []byte("\n\n")...))
	}
	for {
		// Refresh authentication and current membership on every poll, then the
		// application rechecks it inside its read UoW. No database lock spans Write.
		subject, e := h.authorizer.Authenticate(streamContext, bearer, route.role)
		if e != nil {
			if started {
				control(streamSnapshot(request.Parameters["runId"], "cursor_scope_changed"))
			} else {
				h.authenticationProblem(w, request.RequestID, e)
			}
			return
		}
		request.Subject = subject
		pageContext := core.WithSubject(streamContext, subject, route.role)
		page, e := source.ReadStreamPage(pageContext, request, cursor)
		if e != nil {
			if started {
				control(streamSnapshot(request.Parameters["runId"], "cursor_scope_changed"))
			} else {
				var failure core.PublicFailure
				if errors.As(e, &failure) {
					h.problem(w, request.RequestID, failure.Status, failure.Code, failure.Retryable)
				} else {
					h.problem(w, request.RequestID, 503, "DREAMECHO_SERVICE_UNAVAILABLE", false)
				}
			}
			return
		}
		if len(page.SnapshotRequired) > 0 {
			if h.validator.Validate("#/$defs/SnapshotRequired", page.SnapshotRequired) != nil {
				if !started {
					h.problem(w, request.RequestID, 503, "DREAMECHO_SERVICE_UNAVAILABLE", false)
				}
				return
			}
			if !started {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(409)
				_, _ = w.Write(page.SnapshotRequired)
			} else {
				control(page.SnapshotRequired)
			}
			return
		}
		batchBytes := 0
		for _, frame := range page.Frames {
			if h.validator.Validate(frameRef, frame.JSON) != nil || !h.validateString("#/$defs/OpaqueToken", frame.Cursor) {
				if !started {
					h.problem(w, request.RequestID, 503, "DREAMECHO_SERVICE_UNAVAILABLE", false)
				}
				return
			}
			batchBytes += len(frame.JSON) + len(frame.Cursor) + 14
		}
		if len(page.Frames)+count >= h.streamOptions.MaxEvents || written+batchBytes > h.streamOptions.MaxBytes-2048 {
			raw := streamSnapshot(request.Parameters["runId"], "retention_window_exceeded")
			if !started {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(409)
				_, _ = w.Write(raw)
			} else {
				control(raw)
			}
			return
		}
		if !started {
			if controller.SetWriteDeadline(time.Now().Add(h.streamOptions.WriteTimeout)) != nil {
				h.problem(w, request.RequestID, 503, "DREAMECHO_SERVICE_UNAVAILABLE", false)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
			w.Header().Set("X-Accel-Buffering", "no")
			w.WriteHeader(200)
			started = true
			if controller.Flush() != nil {
				return
			}
		}
		for _, frame := range page.Frames {
			data := []byte("id: " + frame.Cursor + "\ndata: ")
			data = append(data, frame.JSON...)
			data = append(data, '\n', '\n')
			if !write(data) {
				return
			}
			count++
			cursor = frame.Cursor
		}
		if time.Since(lastWrite) >= h.streamOptions.HeartbeatInterval {
			if !write([]byte(": dreamecho heartbeat\n\n")) {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-lease.C:
			control(streamSnapshot(request.Parameters["runId"], "cursor_expired"))
			return
		case <-streamContext.Done():
			if r.Context().Err() == nil {
				control(streamSnapshot(request.Parameters["runId"], "cursor_expired"))
			}
			return
		case <-poll.C:
		}
	}
}
