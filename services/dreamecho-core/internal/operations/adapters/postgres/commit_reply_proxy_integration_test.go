//go:build integration

package postgres_test

import (
	"encoding/binary"
	"io"
	"net"
	"strconv"
	"testing"
	"time"
)

// Real loopback protocol fixture, not PostgreSQL/business-commit evidence.
// The one-shot proxy must reject a subsequent pgx CancelRequest connection.
// Otherwise pgx waits its unchanged 15s cleanup bound on an unaccepted socket.
func TestCommitReplyFaultProxyOwnsOneConnectionWithoutStrandingCancel(t *testing.T) {
	backend, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer backend.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, e := backend.Accept()
		if e == nil {
			accepted <- conn
		}
	}()
	host, portText, e := net.SplitHostPort(backend.Addr().String())
	if e != nil {
		t.Fatal(e)
	}
	port, e := strconv.ParseUint(portText, 10, 16)
	if e != nil {
		t.Fatal(e)
	}
	address, dropped := policyDropCommitReply(t, host, uint16(port))
	client, e := net.DialTimeout("tcp", address, time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	var server net.Conn
	select {
	case server = <-accepted:
	case <-time.After(time.Second):
		t.Fatal("first connection did not reach this fixture's backend")
	}
	defer server.Close()
	// Acceptance has completed on the proxy before backend.Accept can return.
	// Its listening socket is no longer needed and must not strand cancellation.
	extra, e := net.DialTimeout("tcp", address, time.Second)
	if e == nil {
		defer extra.Close()
		if e = extra.SetReadDeadline(time.Now().Add(150 * time.Millisecond)); e != nil {
			t.Fatal(e)
		}
		_, readErr := extra.Read(make([]byte, 1))
		t.Fatalf("one-shot fault endpoint accepted a second connection; read=%v (pgx cancellation would wait on this socket)", readErr)
	}
	// Closing the listening socket must leave the accepted data connection alive.
	if e = client.SetDeadline(time.Now().Add(time.Second)); e != nil {
		t.Fatal(e)
	}
	if e = server.SetDeadline(time.Now().Add(time.Second)); e != nil {
		t.Fatal(e)
	}
	if _, e = client.Write([]byte("first-connection-only")); e != nil {
		t.Fatal(e)
	}
	received := make([]byte, len("first-connection-only"))
	if _, e = io.ReadFull(server, received); e != nil || string(received) != "first-connection-only" {
		t.Fatal("accepted connection was interrupted", e)
	}
	// Forward an ordinary frame, then discard the complete COMMIT response.
	ordinary := []byte{'Z', 0, 0, 0, 5, 'I'}
	if _, e = server.Write(ordinary); e != nil {
		t.Fatal(e)
	}
	actual := make([]byte, len(ordinary))
	if _, e = io.ReadFull(client, actual); e != nil || string(actual) != string(ordinary) {
		t.Fatal("ordinary protocol response was not preserved", e)
	}
	commit := append([]byte{'C', 0, 0, 0, 0}, []byte("COMMIT\x00")...)
	binary.BigEndian.PutUint32(commit[1:5], uint32(len(commit)-1))
	if _, e = server.Write(commit); e != nil {
		t.Fatal(e)
	}
	select {
	case <-dropped:
	case <-time.After(time.Second):
		t.Fatal("full COMMIT response was not observed before discard")
	}
	if n, e := client.Read(actual); n != 0 || e != io.EOF {
		t.Fatal("COMMIT response leaked or original client was not closed", n, e)
	}
	if n, e := server.Read(actual); n != 0 || e != io.EOF {
		t.Fatal("owned backend connection was not closed", n, e)
	}
}
