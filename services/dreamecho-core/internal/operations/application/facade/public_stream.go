package facade

import (
	"context"
	"encoding/json"
	"time"
)

// StreamCursorBinding is authority-bound control metadata, never an offset
// supplied by a client. Its authenticated ciphertext is the only wire cursor.
type StreamCursorBinding struct {
	TenantID           string    `json:"tenantId"`
	PrincipalID        string    `json:"principalId"`
	SessionEpoch       uint64    `json:"sessionEpoch"`
	RunID              string    `json:"runId"`
	LastSequence       uint64    `json:"lastSequence"`
	AudienceRevision   uint64    `json:"audienceRevision"`
	DeletionEpoch      uint64    `json:"deletionEpoch"`
	PermissionRevision uint64    `json:"permissionRevision"`
	ExpiresAt          time.Time `json:"expiresAt"`
}
type StreamCursorCodec interface {
	Seal(StreamCursorBinding) (string, error)
	Open(string) (StreamCursorBinding, error)
}
type PublicStreamFrame struct {
	Cursor string
	JSON   []byte
}
type PublicStreamPage struct {
	Frames           []PublicStreamFrame
	SnapshotRequired []byte
	Terminal         bool
}
type PublicEventSource interface {
	ReadStreamPage(context.Context, PublicRequest, string) (PublicStreamPage, error)
}

func snapshotRequired(runID, reason string) []byte {
	raw, _ := json.Marshal(map[string]any{"kind": "snapshot_required", "runId": runID, "snapshotRequired": true, "reason": reason, "snapshotPath": "/api/dreamecho/v1/runs/" + runID})
	return raw
}

// ReadStreamPage reads only immutable event/receipt metadata. Each call enters a
// fresh guarded UoW; source-body reads, generation, charging and network writes
// are outside this method. The initial event sequence is exactly zero.
func (p *PublicCore) ReadStreamPage(ctx context.Context, r PublicRequest, cursor string) (PublicStreamPage, error) {
	c := p.config
	runID := r.Parameters["runId"]
	if c.Coordinator == nil || c.StreamCursors == nil || c.Validator == nil {
		return PublicStreamPage{}, unavailable()
	}
	location, e := c.Coordinator.Locate(ctx, ownerScope(r.Subject), runID)
	if e != nil {
		return PublicStreamPage{}, publicError(e)
	}
	run, e := p.readRun(ctx, r, location, true)
	if e != nil {
		return PublicStreamPage{}, publicError(e)
	}
	now := c.Coordinator.config.Now().UTC()
	current := StreamCursorBinding{TenantID: r.Subject.TenantID, PrincipalID: r.Subject.PrincipalID, SessionEpoch: r.Subject.SessionEpoch, RunID: runID, AudienceRevision: run.Snapshot.Accepted.AcceptedRevision, DeletionEpoch: run.DeletionEpoch, PermissionRevision: run.PermissionRevision, ExpiresAt: now.Add(2 * time.Minute)}
	if r.Subject.ExpiresAt.Before(current.ExpiresAt) {
		current.ExpiresAt = r.Subject.ExpiresAt.UTC()
	}
	changed := func(reason string) (PublicStreamPage, error) {
		return PublicStreamPage{SnapshotRequired: snapshotRequired(runID, reason)}, nil
	}
	if !run.ReadReady {
		return changed("governance_epoch_changed")
	}
	if cursor != "" && run.Result["kind"] == "committed" && run.Result["bodyAvailability"] != "available" {
		return changed("governance_epoch_changed")
	}
	next := uint64(0)
	if cursor != "" {
		old, e := c.StreamCursors.Open(cursor)
		if e != nil {
			return changed("cursor_scope_changed")
		}
		if !old.ExpiresAt.After(now) {
			return changed("cursor_expired")
		}
		if old.TenantID != current.TenantID || old.PrincipalID != current.PrincipalID || old.SessionEpoch != current.SessionEpoch || old.RunID != current.RunID || old.AudienceRevision != current.AudienceRevision {
			return changed("cursor_scope_changed")
		}
		if old.DeletionEpoch != current.DeletionEpoch || old.PermissionRevision != current.PermissionRevision {
			return changed("governance_epoch_changed")
		}
		if old.LastSequence >= 9007199254740991 || old.LastSequence >= uint64(len(run.Events)) {
			return changed("retention_window_exceeded")
		}
		next = old.LastSequence + 1
	}
	page := PublicStreamPage{Frames: []PublicStreamFrame{}, Terminal: terminal(run.Snapshot)}
	for _, event := range run.Events {
		if event.Sequence < next {
			continue
		}
		if len(page.Frames) >= 128 || event.At.IsZero() {
			return changed("retention_window_exceeded")
		}
		wire := map[string]any{"eventId": event.ID, "schemaVersion": "1", "runId": runID, "turnId": location.Identity.TurnID, "attempt": event.Attempt, "sequence": event.Sequence, "occurredAt": stamp(event.At)}
		switch event.Type {
		case "dreamecho.interaction.turn_accepted.v1":
			wire["eventType"] = "generation.progress"
			wire["commitStatus"] = "not_started"
			wire["payload"] = map[string]any{"phase": "context", "completedSteps": 0, "totalSteps": 2}
		case "dreamecho.world.event_committed.v1":
			if run.Result["kind"] != "committed" {
				return PublicStreamPage{}, publicError(ErrInconsistent)
			}
			wire["eventType"] = "turn.committed"
			wire["commitStatus"] = "committed"
			wire["payload"] = run.Result
		case "dreamecho.interaction.turn_aborted.v1":
			if run.Result["kind"] != "aborted" {
				return PublicStreamPage{}, publicError(ErrInconsistent)
			}
			kind := "run.failed"
			if run.Snapshot.AbortReceipt != nil && run.Snapshot.AbortReceipt.Reason == "CANCELED" {
				kind = "run.cancelled"
			}
			wire["eventType"] = kind
			wire["commitStatus"] = "known_rolled_back"
			wire["payload"] = run.Result["receipt"]
		default:
			return changed("retention_window_exceeded")
		}
		raw, e := json.Marshal(wire)
		if e != nil || c.Validator.Validate("#/$defs/StreamEvent", raw) != nil {
			return PublicStreamPage{}, publicError(ErrInconsistent)
		}
		current.LastSequence = event.Sequence
		opaque, e := c.StreamCursors.Seal(current)
		if e != nil {
			return PublicStreamPage{}, unavailable()
		}
		page.Frames = append(page.Frames, PublicStreamFrame{Cursor: opaque, JSON: raw})
	}
	return page, nil
}
