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

func TestDevelopmentOperatorConfigurationRequiresCompleteThirdLoopback(t *testing.T) {
	v := studioConfigValues()
	v["DREAMECHO_STUDIO_HTTP_ADDRESS"] = "127.0.0.1:8081"
	v["DREAMECHO_DEVELOPMENT_AUTHOR_ACCOUNT_JSON"] = "{}"
	v["DREAMECHO_OPERATOR_HTTP_ADDRESS"] = "127.0.0.1:8082"
	get := func(k string) string { return v[k] }
	if _, e := loadConfiguration(get); e == nil {
		t.Fatal("operator without original account accepted")
	}
	v["DREAMECHO_DEVELOPMENT_OPERATOR_ACCOUNT_JSON"] = "{}"
	if c, e := loadConfiguration(get); e != nil || c.operatorAddress != "127.0.0.1:8082" {
		t.Fatalf("complete operator denied: %v", e)
	}
	for _, a := range []string{"127.0.0.1:8080", "127.0.0.1:8081", "127.0.0.1:9090", "0.0.0.0:8082", "localhost:8082", "[::1]:8081", "127.0.0.1:08082", "127.0.0.1:0", "127.0.0.1:80", "127.0.0.1:65536"} {
		v["DREAMECHO_OPERATOR_HTTP_ADDRESS"] = a
		if _, e := loadConfiguration(get); e == nil {
			t.Fatalf("invalid operator address %s", a)
		}
	}
	v["DREAMECHO_OPERATOR_HTTP_ADDRESS"] = "127.0.0.1:8082"
	delete(v, "DREAMECHO_STUDIO_HTTP_ADDRESS")
	delete(v, "DREAMECHO_DEVELOPMENT_AUTHOR_ACCOUNT_JSON")
	if _, e := loadConfiguration(get); e == nil {
		t.Fatal("operator silently upgrades a single host")
	}
	delete(v, "DREAMECHO_OPERATOR_HTTP_ADDRESS")
	if _, e := loadConfiguration(get); e == nil {
		t.Fatal("orphan operator metadata")
	}
}

func TestDevelopmentTripleAccountBindingIsVersionedAndPreservesLegacy(t *testing.T) {
	p := `{"tenantId":"tenant","principalId":"player","region":"local","membershipId":"m1","sessionEpoch":1,"authorizationVersion":1,"expiresAt":"2030-01-01T00:00:00Z"}`
	a := strings.ReplaceAll(strings.ReplaceAll(p, "player", "author"), "m1", "m2")
	o := strings.ReplaceAll(strings.ReplaceAll(p, "player", "operator"), "m1", "m3")
	old, e := developmentAccountsHash(p, a)
	if e != nil {
		t.Fatal(e)
	}
	same, e := developmentAccountsHashWithOperator(p, a, "")
	if e != nil || same != old {
		t.Fatal("legacy dual marker changed")
	}
	single, _ := developmentAccountsHash(p, "")
	same, e = developmentAccountsHashWithOperator(p, "", "")
	if e != nil || single != same {
		t.Fatal("legacy single marker changed")
	}
	got, e := developmentAccountsHashWithOperator(p, a, o)
	if e != nil {
		t.Fatal(e)
	}
	var pv, av, ov any
	_ = json.Unmarshal([]byte(p), &pv)
	_ = json.Unmarshal([]byte(a), &av)
	_ = json.Unmarshal([]byte(o), &ov)
	if got != identityHash(map[string]any{"kind": "dreamecho.development.accounts.v2", "player": pv, "author": av, "operator": ov}) || got == old {
		t.Fatal("triple marker not exact independent v2")
	}
	for _, bad := range []string{p, a, strings.ReplaceAll(o, "2030-01-01", "2030-01-02"), strings.ReplaceAll(o, "local", "other")} {
		if _, e := developmentAccountsHashWithOperator(p, a, bad); e == nil {
			t.Fatal("altered original operator accepted")
		}
	}
	if _, e := developmentAccountsHashWithOperator(p, "", o); e == nil {
		t.Fatal("operator without author")
	}
	changed, e := developmentAccountsHashWithOperator(p, a, strings.ReplaceAll(o, "m3", "m4"))
	if e != nil || changed == got {
		t.Fatal("operator metadata not bound")
	}
}

func TestDevelopmentThirdListenerFailureClosesAllEarlierListeners(t *testing.T) {
	reserve := func() string {
		l, e := net.Listen("tcp", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		a := l.Addr().String()
		_ = l.Close()
		return a
	}
	a, b := reserve(), reserve()
	occupied, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer occupied.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if e = serveDevelopmentServers(ctx, &http.Server{Addr: a, Handler: http.NotFoundHandler()}, &http.Server{Addr: b, Handler: http.NotFoundHandler()}, &http.Server{Addr: occupied.Addr().String(), Handler: http.NotFoundHandler()}); e == nil {
		t.Fatal("third failure accepted")
	}
	for _, address := range []string{a, b} {
		l, e := net.Listen("tcp", address)
		if e != nil {
			t.Fatal("earlier listener leaked")
		}
		_ = l.Close()
	}
}
