//go:build integration

package postgres

import (
	"encoding/binary"
	"io"
	"net"
	"strconv"
	"testing"
)

// dropOneCommitReply is a network fault injector in front of the REAL dedicated
// PostgreSQL server. It never answers a SQL request or simulates database state.
// After the server durably emits COMMIT CommandComplete, it cuts the connection
// before forwarding that acknowledgement to the original client.
func dropOneCommitReply(t *testing.T, host string, port uint16) (string, <-chan struct{}) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	dropped := make(chan struct{})
	go func() {
		client, err := listener.Accept()
		if err != nil {
			return
		}
		defer client.Close()
		backend, err := net.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(int(port))))
		if err != nil {
			return
		}
		defer backend.Close()
		go func() { _, _ = io.Copy(backend, client); _ = backend.Close() }()
		for {
			var header [5]byte
			if _, err = io.ReadFull(backend, header[:]); err != nil {
				return
			}
			length := binary.BigEndian.Uint32(header[1:])
			if length < 4 || length > 1024*1024 {
				return
			}
			body := make([]byte, int(length)-4)
			if _, err = io.ReadFull(backend, body); err != nil {
				return
			}
			if header[0] == 'C' && string(body) == "COMMIT\x00" {
				close(dropped)
				return
			}
			if _, err = client.Write(header[:]); err != nil {
				return
			}
			if _, err = client.Write(body); err != nil {
				return
			}
		}
	}()
	return listener.Addr().String(), dropped
}
