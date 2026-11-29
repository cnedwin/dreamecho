package runtimebridge

import (
	"strings"
	"testing"
	"time"
)

func TestAuthorRuntimeClientUsesIndependentPathAndClosedTransport(t *testing.T) {
	v, _, _ := assemblerFixture(t)
	for _, endpoint := range []string{"http://example.invalid" + AuthorRuntimePath, "http://localhost" + AuthorRuntimePath, "http://127.0.0.1" + runtimePath, "http://127.0.0.1" + AuthorRuntimePath + "?token=forbidden", "http://user:secret@127.0.0.1" + AuthorRuntimePath} {
		if c, e := NewAuthorClient(ClientConfig{Endpoint: endpoint, ServiceBearer: strings.Repeat("b", 32), DevelopmentLoopback: true, Timeout: time.Second}, v); e == nil {
			c.Close()
			t.Fatal("unsafe or World endpoint admitted", endpoint)
		}
	}
	endpoint := "http://127.0.0.1:1" + AuthorRuntimePath
	c, e := NewAuthorClient(ClientConfig{Endpoint: endpoint, ServiceBearer: strings.Repeat("b", 32), DevelopmentLoopback: true, Timeout: time.Second}, v)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if _, e = c.Execute(t.Context(), nil); e == nil {
		t.Fatal("nil permit accepted")
	}
}
