package main

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
	transport "dreamecho.local/core/internal/operations/transport/http"
)

func TestMainConfigurationRejectsUnloadedImageVideoActivation(t *testing.T) {
	for _, field := range []string{"DREAMECHO_DEVELOPMENT_IMAGE_VIDEO", "DREAMECHO_IMAGE_VIDEO_RUNTIME_ENDPOINT", "DREAMECHO_IMAGE_VIDEO_DATABASE_URL", "DREAMECHO_IMAGE_VIDEO_SERVICE_BEARER", "DREAMECHO_IMAGE_VIDEO_SIGNING_KEY_BASE64"} {
		t.Run(field, func(t *testing.T) {
			values := entitlementConfigurationValues()
			values[field] = "unexpected-partial-visual-configuration"
			_, err := loadConfiguration(func(key string) string { return values[key] })
			if !errors.Is(err, errImageVideoConfiguration) {
				t.Fatalf("image/video configuration was ignored: %v", err)
			}
		})
	}
}

func TestImageVideoHostSlowPlayerDoesNotBlockAuthorAndShutdownJoinsWorkers(t *testing.T) {
	scopes := []core.Scope{{TenantID: "tenant", PrincipalID: "player", Region: "region"}, {TenantID: "tenant", PrincipalID: "author", Region: "region"}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered := make(chan core.Scope, 2)
	finished := make(chan core.Scope, 2)
	var playerOnce, authorOnce sync.Once
	done := startImageVideoDrainWorkers(ctx, scopes, time.Millisecond, func(ctx context.Context, scope core.Scope, limit uint32) error {
		if limit != 4 {
			t.Error("worker quota was not bounded to half the shared eight-job budget", limit)
		}
		once := &playerOnce
		if scope.PrincipalID == "author" {
			once = &authorOnce
		}
		once.Do(func() { entered <- scope })
		<-ctx.Done()
		finished <- scope
		return ctx.Err()
	})
	seen := map[string]bool{}
	for len(seen) != 2 {
		select {
		case scope := <-entered:
			seen[scope.PrincipalID] = true
		case <-time.After(time.Second):
			cancel()
			<-done
			t.Fatal("slow player blocked the independently configured author worker")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker shutdown did not join both cancelled drains")
	}
	if len(finished) != 2 {
		t.Fatal("shutdown completed before both worker drains returned", len(finished))
	}
}

func TestMainConfigurationLoadsExplicitImageVideoLane(t *testing.T) {
	values := entitlementConfigurationValues()
	values["DREAMECHO_MEDIA_ENABLED"] = "1"
	values["DREAMECHO_MEDIA_OBJECT_ROOT"] = t.TempDir()
	values["DREAMECHO_MEDIA_LEASE_KEY_BASE64"] = base64.RawStdEncoding.EncodeToString([]byte(strings.Repeat("m", 32)))
	values["DREAMECHO_DEVELOPMENT_IMAGE_VIDEO"] = "1"
	values["DREAMECHO_IMAGE_VIDEO_WORKER_ID"] = "de_worker_00000000000000000000000000"
	values["DREAMECHO_IMAGE_VIDEO_RUNTIME_ENDPOINT"] = "http://127.0.0.1:9100"
	values["DREAMECHO_IMAGE_VIDEO_DATABASE_URL"] = "visual-database-test-only"
	values["DREAMECHO_IMAGE_VIDEO_SERVICE_BEARER"] = strings.Repeat("v", 32)
	values["DREAMECHO_IMAGE_VIDEO_SIGNING_KEY_BASE64"] = base64.RawStdEncoding.EncodeToString([]byte(strings.Repeat("s", 32)))
	get := func(key string) string { return values[key] }
	if _, err := loadConfigurationForPlatform(get, "linux"); !errors.Is(err, errImageVideoConfiguration) {
		t.Fatal("visual lane enabled on a non-Windows platform", err)
	}
	if runtime.GOOS != "windows" {
		if _, err := loadConfiguration(get); !errors.Is(err, errImageVideoConfiguration) {
			t.Fatal("visual lane enabled on the actual non-Windows host", err)
		}
	}
	c, err := loadConfigurationForPlatform(get, "windows")
	if err != nil || !c.imageVideo.Enabled || c.imageVideo.DatabaseURL != values["DREAMECHO_IMAGE_VIDEO_DATABASE_URL"] || len(c.imageVideo.SigningKey) != 32 {
		t.Fatal("explicit visual lane was not loaded", err)
	}
	delete(values, "DREAMECHO_MEDIA_ENABLED")
	delete(values, "DREAMECHO_MEDIA_OBJECT_ROOT")
	delete(values, "DREAMECHO_MEDIA_LEASE_KEY_BASE64")
	if _, err = loadConfigurationForPlatform(get, "windows"); !errors.Is(err, errImageVideoConfiguration) {
		t.Fatal("visual lane enabled without media storage", err)
	}
}

func TestImageVideoHostRoutesUseVersionedLane(t *testing.T) {
	fallback := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(418) })
	visual := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(202) })
	handler := mountImageVideoExecutionRoute(fallback, visual)
	for _, path := range []string{transport.ImageVideoExecutionPrefix + "player/quotes", transport.ImageVideoExecutionPrefix + "author/operations", transport.ImageVideoExecutionPrefix + "author/results"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, path, nil))
		if response.Code != 202 {
			t.Fatalf("visual route fell through: %s: %d", path, response.Code)
		}
	}
	for _, path := range []string{"/api/dreamecho/v1/character-assets", "/api/dreamecho/v2/image-video-other/author/quotes", "/healthz"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != 418 {
			t.Fatalf("unrelated route was intercepted: %s: %d", path, response.Code)
		}
	}
	disabled := mountImageVideoExecutionRoute(fallback, &transport.ImageVideoExecutionHandler{})
	response := httptest.NewRecorder()
	disabled.ServeHTTP(response, httptest.NewRequest(http.MethodPost, transport.ImageVideoExecutionPrefix+"author/quotes", nil))
	if response.Code != 503 || !strings.Contains(response.Body.String(), "DREAMECHO_SERVICE_UNAVAILABLE") {
		t.Fatal("disabled lane did not fail closed", response.Code)
	}
}

func TestImageVideoHostDrainsSeparatePlayerAndAuthorNamespaces(t *testing.T) {
	player := core.Scope{TenantID: "tenant", PrincipalID: "player", Region: "region"}
	author := core.Scope{TenantID: "tenant", PrincipalID: "author", Region: "region"}
	got, err := imageVideoDrainScopes(player, author)
	if err != nil || len(got) != 2 || got[0] != player || got[1] != author {
		t.Fatal("both independently configured accounts must be drained", got, err)
	}
	got, err = imageVideoDrainScopes(player, core.Scope{})
	if err != nil || len(got) != 1 || got[0] != player {
		t.Fatal("player-only host could not select its namespace", got, err)
	}
	for _, bad := range []core.Scope{player, {TenantID: "other", PrincipalID: "author", Region: "region"}, {TenantID: "tenant", PrincipalID: "author", Region: "other"}, {PrincipalID: "author"}, {TenantID: "tenant", PrincipalID: "author", Region: "region", InstanceID: "world"}} {
		if _, err = imageVideoDrainScopes(player, bad); !errors.Is(err, errImageVideoConfiguration) {
			t.Fatal("unsafe visual drain namespace accepted", bad, err)
		}
	}
	if _, err = imageVideoDrainScopes(core.Scope{}); !errors.Is(err, errImageVideoConfiguration) {
		t.Fatal("empty primary namespace accepted", err)
	}
	if _, err = imageVideoDrainScopes(player, author, author); !errors.Is(err, errImageVideoConfiguration) {
		t.Fatal("unbounded drain namespaces accepted", err)
	}
}
