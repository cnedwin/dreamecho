package postgres

import (
	"context"
	"testing"

	"dreamecho.local/core/internal/operations/ports"
)

func TestBIAsyncStoreRequiresTransaction(t *testing.T) {
	for _, store := range []*BIAsyncStore{nil, NewBIAsyncStore()} {
		for _, call := range []func(context.Context, ports.BIAsyncRequest) ([]byte, error){store.Read, store.Process, store.Erase} {
			if value, err := call(context.Background(), ports.BIAsyncRequest{}); err == nil || value != nil {
				t.Fatalf("missing transaction accepted: %s %v", value, err)
			}
		}
	}
}
