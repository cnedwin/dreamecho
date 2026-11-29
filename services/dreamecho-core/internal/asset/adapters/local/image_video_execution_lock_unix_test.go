//go:build darwin || linux

package local

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"dreamecho.local/core/internal/asset/domain"
)

func TestVisualLockAcrossProcesses(t *testing.T) {
	digest := sum([]byte("lock fixture"))
	id := domain.ImageVideoStageIdentity{SchemaVersion: "2", OwnerScopeHash: digest, OperationID: "de_perfop_" + strings.Repeat("0", 26), ProviderCallID: "de_providercall_" + strings.Repeat("0", 26), RequestHash: digest, ConfigurationHash: digest, InputHash: digest, SourceHash: digest, OutputRightsHash: digest}
	if dir := os.Getenv("DREAMECHO_VISUAL_LOCK_TEST_DIR"); dir != "" {
		store, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()
		release, err := store.lockVisual(context.Background(), id)
		if os.Getenv("DREAMECHO_VISUAL_LOCK_EXPECT_BLOCKED") == "1" {
			if err == nil {
				release()
				t.Fatal("another process acquired a held lock")
			}
			if !errors.Is(err, syscall.EWOULDBLOCK) {
				t.Fatalf("unexpected lock error: %v", err)
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		release()
		return
	}
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = store.lockVisual(cancelled, id); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled lock: %v", err)
	}
	release, err := store.lockVisual(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	child := func(blocked string) {
		cmd := exec.Command(os.Args[0], "-test.run=^TestVisualLockAcrossProcesses$")
		cmd.Env = append(os.Environ(), "DREAMECHO_VISUAL_LOCK_TEST_DIR="+dir, "DREAMECHO_VISUAL_LOCK_EXPECT_BLOCKED="+blocked)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("child lock: %v: %s", err, output)
		}
	}
	child("1")
	release()
	child("0")
}
