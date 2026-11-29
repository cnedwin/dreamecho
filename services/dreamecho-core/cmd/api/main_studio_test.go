package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func studioConfigValues() map[string]string {
	return map[string]string{"DREAMECHO_MODE": "development-loopback", "DREAMECHO_DATABASE_URL": "host=127.0.0.1 user=app dbname=fixture", "DREAMECHO_ROOT": "C:/fixture", "DREAMECHO_DEVELOPMENT_ATTACHMENT_JSON": "{}", "DREAMECHO_DEVELOPMENT_BOOTSTRAP_NONCE": strings.Repeat("n", 43), "DREAMECHO_ISSUER_SECRET": strings.Repeat("i", 43), "DREAMECHO_RUNTIME_HMAC_SECRET": strings.Repeat("h", 43), "DREAMECHO_RUNTIME_SERVICE_BEARER": strings.Repeat("b", 43), "DREAMECHO_CURSOR_KEY": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "DREAMECHO_JOB_DISCOVERY_DATABASE_URL": "host=127.0.0.1 user=discovery dbname=fixture", "DREAMECHO_DEVELOPMENT_ACCOUNT_JSON": "{}"}
}

func TestDevelopmentStudioConfigurationRequiresCompleteSeparateLoopback(t *testing.T) {
	v := studioConfigValues()
	v["DREAMECHO_STUDIO_HTTP_ADDRESS"] = "127.0.0.1:8081"
	get := func(k string) string { return v[k] }
	if _, e := loadConfiguration(get); e == nil {
		t.Fatal("Studio without independent AUTHOR config")
	}
	v["DREAMECHO_DEVELOPMENT_AUTHOR_ACCOUNT_JSON"] = "{}"
	if _, e := loadConfiguration(get); e != nil {
		t.Fatal(e)
	}
	for _, address := range []string{"127.0.0.1:8080", "0.0.0.0:8081", "localhost:8081"} {
		v["DREAMECHO_STUDIO_HTTP_ADDRESS"] = address
		if _, e := loadConfiguration(get); e == nil {
			t.Fatal("invalid dual host accepted")
		}
	}
	delete(v, "DREAMECHO_STUDIO_HTTP_ADDRESS")
	if _, e := loadConfiguration(get); e == nil {
		t.Fatal("orphan AUTHOR config")
	}
}

func TestDevelopmentAccountBindingIncludesBothOriginalAccounts(t *testing.T) {
	player := `{"tenantId":"tenant","principalId":"player","region":"local","membershipId":"m1","sessionEpoch":1,"authorizationVersion":1,"expiresAt":"2030-01-01T00:00:00Z"}`
	author := strings.ReplaceAll(strings.ReplaceAll(player, "player", "author"), "m1", "m2")
	hash, e := developmentAccountsHash(player, author)
	if e != nil {
		t.Fatal(e)
	}
	var p, a map[string]any
	_ = json.Unmarshal([]byte(player), &p)
	_ = json.Unmarshal([]byte(author), &a)
	want := identityHash(map[string]any{"kind": "dreamecho.development.accounts.v1", "player": p, "author": a})
	if hash != want {
		t.Fatal("dual account marker not exact")
	}
	if changed, e := developmentAccountsHash(player, strings.ReplaceAll(author, "m2", "m3")); e != nil || changed == hash {
		t.Fatal("author mutation not bound")
	}
	if _, e := developmentAccountsHash(player, strings.ReplaceAll(author, "2030-01-01", "2030-01-02")); e == nil {
		t.Fatal("AUTHOR expiry extension accepted")
	}
	if _, e := developmentAccountsHash(player, player); e == nil {
		t.Fatal("same principal reused")
	}
	legacy, e := developmentAccountsHash(player, "")
	if e != nil || legacy != identityHash(p) {
		t.Fatal("PLAYER-only marker changed")
	}
}

func TestDevelopmentDualListenerFailureClosesFirstOwnedListener(t *testing.T) {
	first, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	address := first.Addr().String()
	_ = first.Close()
	occupied, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer occupied.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if e = serveDevelopmentServers(ctx, &http.Server{Addr: address, Handler: http.NotFoundHandler()}, &http.Server{Addr: occupied.Addr().String(), Handler: http.NotFoundHandler()}); e == nil {
		t.Fatal("half-started servers accepted")
	}
	probe, e := net.Listen("tcp", address)
	if e != nil {
		t.Fatal("owned first listener leaked")
	}
	_ = probe.Close()
}
