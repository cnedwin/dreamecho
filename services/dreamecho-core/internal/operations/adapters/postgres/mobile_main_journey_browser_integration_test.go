//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dreamecho.local/core/internal/operations/adapters/composition"
)

// mobileJourneyHosts only provides isolated browser origins and a bounded
// handoff. The caller owns Core, worker startup, database assertions, and must
// join all background workers before returning from the test.
func mobileJourneyHosts(root, control string, api http.Handler, author, reviewer, player []byte) (wait func(context.Context) error, closeHosts func(), err error) {
	listeners := make([]net.Listener, 0, 3)
	servers := make([]*http.Server, 0, 3)
	closeHosts = func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, server := range servers {
			_ = server.Shutdown(ctx)
		}
		for _, listener := range listeners {
			_ = listener.Close()
		}
	}
	success := false
	defer func() {
		if !success {
			closeHosts()
		}
	}()
	for i := 0; i < 3; i++ {
		listener, e := net.Listen("tcp", "127.0.0.1:0")
		if e != nil {
			err = e
			return
		}
		listeners = append(listeners, listener)
	}
	studio, ops, playerHost := listeners[0].Addr().String(), listeners[1].Addr().String(), listeners[2].Addr().String()
	studioDir, playerDir := filepath.Join(root, "apps", "dreamecho-studio", "dist"), filepath.Join(root, "apps", "dreamecho-player-web", "dist")
	sh, e := composition.NewDevelopmentStudioHostHandler(composition.DevelopmentStudioHostConfig{ExplicitDevelopmentLoopback: true, Host: studio, PlayerHost: playerHost, StudioDirectory: studioDir, BootstrapJSON: author, API: api, PrivatePlaytestEnabled: true})
	if e != nil {
		err = e
		return
	}
	oh, e := composition.NewDevelopmentOperationsHostHandler(composition.DevelopmentOperationsHostConfig{ExplicitDevelopmentLoopback: true, Host: ops, StudioHost: studio, PlayerHost: playerHost, StudioDirectory: studioDir, BootstrapJSON: reviewer, API: api})
	if e != nil {
		err = e
		return
	}
	ph, e := composition.NewDevelopmentHostHandler(composition.DevelopmentHostConfig{ExplicitDevelopmentLoopback: true, Host: playerHost, StudioHost: studio, PlayerDirectory: playerDir, BootstrapJSON: player, API: api, PrivatePlaytestEnabled: true, PlayerRetailTurnsEnabled: true})
	if e != nil {
		err = e
		return
	}
	active, done := filepath.Join(control, "active.json"), filepath.Join(control, "done.signal")
	if _, e = os.Stat(done); !os.IsNotExist(e) {
		err = fmt.Errorf("done signal already exists or inaccessible")
		return
	}
	nonceBytes := make([]byte, 24)
	if _, e = rand.Read(nonceBytes); e != nil {
		err = e
		return
	}
	nonce := hex.EncodeToString(nonceBytes)
	manifest, e := json.Marshal(map[string]string{"desktopStudio": "http://" + studio, "desktopReviewer": "http://" + ops, "mobilePlayer": "http://" + playerHost, "nonce": nonce})
	if e != nil {
		err = e
		return
	}
	file, e := os.OpenFile(active, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		err = e
		return
	}
	if _, e = file.Write(manifest); e != nil {
		_ = file.Close()
		_ = os.Remove(active)
		err = e
		return
	}
	if e = file.Close(); e != nil {
		_ = os.Remove(active)
		err = e
		return
	}
	oldClose := closeHosts
	closeHosts = func() {
		oldClose()
		if b, e := os.ReadFile(active); e == nil && bytes.Equal(b, manifest) {
			_ = os.Remove(active)
		}
		if b, e := os.ReadFile(done); e == nil && strings.TrimSpace(string(b)) == nonce {
			_ = os.Remove(done)
		}
	}
	serverErrors := make(chan error, 3)
	for i, handler := range []http.Handler{sh, oh, ph} {
		server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
		servers = append(servers, server)
		listener := listeners[i]
		go func() {
			e := server.Serve(listener)
			if e != nil && e != http.ErrServerClosed {
				serverErrors <- e
			}
		}()
	}
	wait = func(ctx context.Context) error {
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case e := <-serverErrors:
				return e
			case <-ticker.C:
				b, e := os.ReadFile(done)
				if e == nil {
					if strings.TrimSpace(string(b)) != nonce {
						return fmt.Errorf("foreign done signal")
					}
					return nil
				}
				if !os.IsNotExist(e) {
					return e
				}
			}
		}
	}
	success = true
	return
}
