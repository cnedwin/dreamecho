//go:build integration

package postgres_test

import (
	"bufio"
	"context"
	memory "dreamecho.local/core/internal/memory/application/facade"
	cursor "dreamecho.local/core/internal/operations/adapters/cursor"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func openStream(t *testing.T, server *httptest.Server, h *httpFixture, run, cursor string) *http.Response {
	t.Helper()
	request, e := http.NewRequest("GET", server.URL+"/api/dreamecho/v1/runs/"+run+"/events", nil)
	if e != nil {
		t.Fatal(e)
	}
	request.Header.Set("Authorization", "Bearer "+h.token)
	request.Header.Set("Accept", "text/event-stream")
	if cursor != "" {
		request.Header.Set("Last-Event-ID", cursor)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	response, e := client.Do(request)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { response.Body.Close(); client.CloseIdleConnections() })
	return response
}
func readStreamFrame(t *testing.T, reader *bufio.Reader) (string, map[string]any) {
	t.Helper()
	for {
		size := 0
		id := ""
		data := []string{}
		for {
			line, e := reader.ReadString('\n')
			if e != nil {
				t.Fatal("stream ended before expected frame", e)
			}
			size += len(line)
			if size > 65536 {
				t.Fatal("frame budget exceeded")
			}
			line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
			if line == "" {
				break
			}
			if strings.HasPrefix(line, "id: ") {
				id = strings.TrimPrefix(line, "id: ")
			}
			if strings.HasPrefix(line, "data: ") {
				data = append(data, strings.TrimPrefix(line, "data: "))
			}
		}
		if len(data) == 0 {
			continue
		}
		var value map[string]any
		if json.Unmarshal([]byte(strings.Join(data, "\n")), &value) != nil {
			t.Fatal("invalid stream JSON")
		}
		return id, value
	}
}
func expectSnapshot(t *testing.T, response *http.Response, reason string) {
	t.Helper()
	if response.StatusCode != 409 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		t.Fatalf("expected snapshot conflict, got %d %s", response.StatusCode, body)
	}
	var body map[string]any
	if json.NewDecoder(response.Body).Decode(&body) != nil || body["kind"] != "snapshot_required" || body["reason"] != reason {
		t.Fatalf("invalid snapshot %+v", body)
	}
}
func TestAuthenticatedSSEUsesOriginalCursorAndClosesOnErasure(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("stream-original")
	c.SessionEpoch = 11
	f.accept(c)
	p := f.prepare(c)
	committed, e := f.service.Commit(context.Background(), f.scope, f.commitCommand(c, p))
	if e != nil || committed.Knowledge != core.Committed {
		t.Fatal(e)
	}
	h := realHTTP(t, f)
	server := httptest.NewServer(h.handler)
	defer server.Close()
	response := openStream(t, server, h, c.Identity.RunID, "")
	if response.StatusCode != 200 || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		t.Fatalf("stream admission %d %s", response.StatusCode, body)
	}
	reader := bufio.NewReader(response.Body)
	first, progress := readStreamFrame(t, reader)
	if progress["sequence"] != float64(0) || progress["eventType"] != "generation.progress" || first == "" {
		t.Fatal("sequence zero missing", progress)
	}
	last, result := readStreamFrame(t, reader)
	if result["sequence"] != float64(1) || result["eventType"] != "turn.committed" || last == "" {
		t.Fatal("commit missing", result)
	}
	receipt := result["payload"].(map[string]any)["receipt"].(map[string]any)
	if receipt["receiptId"] != committed.Snapshot.Receipt.ReceiptID {
		t.Fatal("stream changed original commit proof")
	}
	var persisted time.Time
	if e = f.pool.QueryRow(context.Background(), "SELECT occurred_at FROM dreamecho_operations.outbox WHERE event_id=$1", result["eventId"]).Scan(&persisted); e != nil || result["occurredAt"] != persisted.UTC().Format("2006-01-02T15:04:05.000000Z") {
		t.Fatal("stream fabricated event time", e)
	}
	codec, e := cursor.NewCodec([]byte(strings.Repeat("s", 32)), loadHTTPValidator(t))
	if e != nil {
		t.Fatal(e)
	}
	binding, e := codec.Open(last)
	if e != nil {
		t.Fatal(e)
	}
	for name, mutate := range map[string]func(*core.StreamCursorBinding){"scope": func(b *core.StreamCursorBinding) { b.PrincipalID = f.id("principal", "other") }, "expiry": func(b *core.StreamCursorBinding) { b.ExpiresAt = time.Now().UTC().Add(-time.Second) }, "offset": func(b *core.StreamCursorBinding) { b.LastSequence = 9007199254740991 }} {
		t.Run(name, func(t *testing.T) {
			changed := binding
			mutate(&changed)
			opaque, e := codec.Seal(changed)
			if e != nil {
				t.Fatal(e)
			}
			reason := map[string]string{"scope": "cursor_scope_changed", "expiry": "cursor_expired", "offset": "retention_window_exceeded"}[name]
			expectSnapshot(t, openStream(t, server, h, c.Identity.RunID, opaque), reason)
		})
	}
	expectSnapshot(t, openStream(t, server, h, c.Identity.RunID, strings.Repeat("x", 40)), "cursor_scope_changed")
	f.tx(func(ctx context.Context) error {
		return f.config.Memory.EraseSource(ctx, memory.Scope(f.scope), c.InputSourceID)
	})
	_, control := readStreamFrame(t, reader)
	if control["kind"] != "snapshot_required" || control["reason"] != "governance_epoch_changed" {
		t.Fatal("erasure did not invalidate live stream", control)
	}
	response.Body.Close()
	expectSnapshot(t, openStream(t, server, h, c.Identity.RunID, last), "governance_epoch_changed")
	fresh := decodeHTTP(t, h.call("GET", "/api/dreamecho/v1/runs/"+c.Identity.RunID, "", ""))
	if fresh["result"].(map[string]any)["bodyAvailability"] != "revoked" {
		t.Fatal("erased body retained availability")
	}
}
func TestAuthenticatedSSERechecksMembershipWhileOpen(t *testing.T) {
	f := newFixture(t, false)
	c := f.command("stream-membership")
	c.SessionEpoch = 11
	f.accept(c)
	h := realHTTP(t, f)
	server := httptest.NewServer(h.handler)
	defer server.Close()
	response := openStream(t, server, h, c.Identity.RunID, "")
	if response.StatusCode != 200 {
		t.Fatal("stream failed", response.StatusCode)
	}
	reader := bufio.NewReader(response.Body)
	readStreamFrame(t, reader)
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, "UPDATE dreamecho_identity.session_controls SET active=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3", f.scope.TenantID, f.scope.PrincipalID, f.scope.Region)
		return e
	})
	_, control := readStreamFrame(t, reader)
	if control["kind"] != "snapshot_required" || control["reason"] != "cursor_scope_changed" {
		t.Fatal("revoked membership kept stream open", control)
	}
}

func TestAuthenticatedHTTPGrantExpiryRevokesResultAndStream(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("stream-grant-expiry")
	c.SessionEpoch = 11
	f.accept(c)
	expiry := time.Now().UTC().Add(2500 * time.Millisecond)
	k, e := f.manager.Within(context.Background(), platform.Scope{TenantID: f.scope.TenantID, PrincipalID: f.scope.PrincipalID, Region: f.scope.Region, InstanceID: f.scope.InstanceID, BranchID: f.scope.BranchID, ObserverID: f.id("character", "a")}, func(ctx context.Context) error {
		g, e := f.config.Memory.LockGovernance(ctx, memory.Scope(f.scope))
		if e != nil {
			return e
		}
		return f.config.Memory.GrantSource(ctx, memory.Scope(f.scope), memory.SourceGrant{GrantID: f.id("record", "persistent-grant"), SourceID: c.InputSourceID, SourceRevision: 1, ObserverID: f.id("character", "a"), Purpose: "character_response", Permission: "generation.use", PermissionRevision: g.Revision.PermissionRevision, ValidUntil: expiry})
	})
	if e != nil || k != platform.Committed {
		t.Fatal("scoped grant fixture failed", e)
	}
	p := f.prepare(c)
	committed, e := f.service.Commit(context.Background(), f.scope, f.commitCommand(c, p))
	if e != nil || committed.Snapshot.Receipt == nil {
		t.Fatal(e)
	}
	h := realHTTP(t, f)
	before := decodeHTTP(t, h.call("GET", "/api/dreamecho/v1/runs/"+c.Identity.RunID, "", ""))
	if before["result"].(map[string]any)["bodyAvailability"] != "available" {
		t.Fatal("fixture grant expired before initial delivery")
	}
	opaque := before["recovery"].(map[string]any)["cursor"].(string)
	server := httptest.NewServer(h.handler)
	defer server.Close()
	response := openStream(t, server, h, c.Identity.RunID, opaque)
	defer response.Body.Close()
	if response.StatusCode != 200 {
		t.Fatal("initial grant did not admit stream", response.StatusCode)
	}
	wait := time.Until(expiry) + 30*time.Millisecond
	if wait < 0 || wait > 3*time.Second {
		t.Fatal("expiry fixture fell outside bounded wall-clock window")
	}
	time.Sleep(wait)
	after := decodeHTTP(t, h.call("GET", "/api/dreamecho/v1/runs/"+c.Identity.RunID, "", ""))
	if after["result"].(map[string]any)["bodyAvailability"] != "revoked" {
		t.Fatal("expired persistent grant left original result readable")
	}
	oldReceipt, _ := json.Marshal(before["result"].(map[string]any)["receipt"])
	newReceipt, _ := json.Marshal(after["result"].(map[string]any)["receipt"])
	if string(oldReceipt) != string(newReceipt) {
		t.Fatal("grant expiry rewrote immutable accounting proof")
	}
	capabilities, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/ClientCapabilities.json"))
	if e != nil {
		t.Fatal(e)
	}
	query, _ := json.Marshal(map[string]any{"runId": c.Identity.RunID, "clientCapabilities": json.RawMessage(capabilities)})
	presentation := decodeHTTP(t, h.call("POST", "/api/dreamecho/v1/presentation-read-queries", string(query), ""))
	if presentation["kind"] != "unavailable" || presentation["reason"] != "revoked" {
		t.Fatal("expired manifest restored a presentation", presentation)
	}
	_, control := readStreamFrame(t, bufio.NewReader(response.Body))
	if control["kind"] != "snapshot_required" || control["reason"] != "governance_epoch_changed" {
		t.Fatal("passive grant expiry did not close an open stream", control)
	}
}
