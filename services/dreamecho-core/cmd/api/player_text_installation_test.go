package main

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	runtimebridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	"dreamecho.local/core/platform/wire"
)

func playerTextInstallationValidator(t *testing.T) *wire.Validator {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	v, err := wire.NewValidator(raw)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func playerTextInstallationEnvironment() map[string]string {
	return map[string]string{
		"DREAMECHO_MODE":                                        "development-loopback",
		"DREAMECHO_DEVELOPMENT_PLAYER_TEXT":                     "1",
		"DREAMECHO_DEVELOPMENT_PLAYER_TEXT_AUTHORIZATIONS_JSON": `{"chat_local":"de_worldtextauth_` + strings.Repeat("0", 26) + `"}`,
	}
}

func TestPlayerTextInstallationConfigurationCannotEnableImplicitlyOrOutsideDevelopment(t *testing.T) {
	off, err := loadPlayerTextInstallationConfiguration(func(string) string { return "" })
	if err != nil || off.Enabled {
		t.Fatal("default must remain disabled", off, err)
	}
	if _, err = loadPlayerTextInstallationConfiguration(nil); err == nil {
		t.Fatal("nil environment reader accepted")
	}
	for _, test := range []struct{ name, key, value string }{
		{"production mode", "DREAMECHO_MODE", "production"},
		{"missing mode", "DREAMECHO_MODE", ""},
		{"implicit true", "DREAMECHO_DEVELOPMENT_PLAYER_TEXT", "true"},
		{"unknown flag", "DREAMECHO_DEVELOPMENT_PLAYER_TEXT", "0"},
		{"missing world authorization", "DREAMECHO_DEVELOPMENT_PLAYER_TEXT_AUTHORIZATIONS_JSON", ""},
		{"author identity cannot substitute", "DREAMECHO_DEVELOPMENT_PLAYER_TEXT_AUTHORIZATIONS_JSON", `{"chat_local":"de_deployment_` + strings.Repeat("0", 26) + `"}`},
		{"malformed world authorization", "DREAMECHO_DEVELOPMENT_PLAYER_TEXT_AUTHORIZATIONS_JSON", `{"chat_local":"de_worldtextauth_` + strings.Repeat("I", 26) + `"}`},
		{"legacy single id is not a fallback", "DREAMECHO_DEVELOPMENT_PLAYER_TEXT_AUTHORIZATION_ID", "de_worldtextauth_" + strings.Repeat("0", 26)},
		{"zero reserve", "DREAMECHO_DEVELOPMENT_PLAYER_TEXT_FINALIZATION_RESERVE_MS", "0"},
		{"reserve too short", "DREAMECHO_DEVELOPMENT_PLAYER_TEXT_FINALIZATION_RESERVE_MS", "999"},
		{"reserve too long", "DREAMECHO_DEVELOPMENT_PLAYER_TEXT_FINALIZATION_RESERVE_MS", "60001"},
		{"noninteger reserve", "DREAMECHO_DEVELOPMENT_PLAYER_TEXT_FINALIZATION_RESERVE_MS", "1000.0"},
		{"ambiguous reserve", "DREAMECHO_DEVELOPMENT_PLAYER_TEXT_FINALIZATION_RESERVE_MS", "01000"},
	} {
		t.Run(test.name, func(t *testing.T) {
			values := playerTextInstallationEnvironment()
			values[test.key] = test.value
			if c, err := loadPlayerTextInstallationConfiguration(func(k string) string { return values[k] }); err == nil || c.Enabled {
				t.Fatal("invalid configuration enabled a worker", c, err)
			}
		})
	}
	for _, key := range []string{"DREAMECHO_DEVELOPMENT_PLAYER_TEXT_AUTHORIZATIONS_JSON", "DREAMECHO_DEVELOPMENT_PLAYER_TEXT_AUTHORIZATION_ID", "DREAMECHO_DEVELOPMENT_PLAYER_TEXT_FINALIZATION_RESERVE_MS"} {
		t.Run("orphan_"+key, func(t *testing.T) {
			if _, err := loadPlayerTextInstallationConfiguration(func(k string) string {
				if k == key {
					return "leftover"
				}
				return ""
			}); err == nil {
				t.Fatal("orphan settings silently ignored")
			}
		})
	}
}

func TestPlayerTextInstallationConfigurationFreezesWorldAuthorizationAndReserve(t *testing.T) {
	for _, test := range []struct {
		raw  string
		want time.Duration
	}{{"", 5 * time.Second}, {"1000", time.Second}, {"60000", time.Minute}} {
		values := playerTextInstallationEnvironment()
		values["DREAMECHO_DEVELOPMENT_PLAYER_TEXT_FINALIZATION_RESERVE_MS"] = test.raw
		c, err := loadPlayerTextInstallationConfiguration(func(k string) string { return values[k] })
		if err != nil || !c.Enabled || !c.DevelopmentLoopback || len(c.ModelAuthorizations) != 1 || c.ModelAuthorizations["chat_local"] != "de_worldtextauth_"+strings.Repeat("0", 26) || c.FinalizationReserve != test.want {
			t.Fatal("explicit local configuration not retained", c, err)
		}
	}
}

func TestPlayerTextInstallationModelAuthorizationsAreClosedAndBounded(t *testing.T) {
	id := "de_worldtextauth_" + strings.Repeat("0", 26)
	for _, raw := range []string{`{}`, `null`, `[]`, `{"chat_local":null}`, `{"chat_local":true}`, `{"chat_local":{"authorizationId":"` + id + `"}}`, `{"Chat_local":"` + id + `"}`, `{" chat_local":"` + id + `"}`, `{"chat_local":"` + id + `","chat_local":"` + id + `"}`, `{"chat_local":"` + id + `","\u0063hat_local":"` + id + `"}`, strings.Repeat(" ", 32769)} {
		values := playerTextInstallationEnvironment()
		values["DREAMECHO_DEVELOPMENT_PLAYER_TEXT_AUTHORIZATIONS_JSON"] = raw
		if _, err := loadPlayerTextInstallationConfiguration(func(k string) string { return values[k] }); err == nil {
			t.Fatal("ambiguous or unsupported model mapping adopted", raw)
		}
	}
	values := playerTextInstallationEnvironment()
	values["DREAMECHO_DEVELOPMENT_PLAYER_TEXT_AUTHORIZATIONS_JSON"] = `{"chat_local":"` + id + `","chat_quality":"de_worldtextauth_` + strings.Repeat("1", 26) + `"}`
	c, err := loadPlayerTextInstallationConfiguration(func(k string) string { return values[k] })
	if err != nil || len(c.ModelAuthorizations) != 2 || c.ModelAuthorizations["chat_quality"] != "de_worldtextauth_"+strings.Repeat("1", 26) || c.ModelAuthorizations["unknown"] != "" {
		t.Fatal("model mapping guessed an authorization", c, err)
	}
	for _, count := range []int{128, 129} {
		models := make(map[string]string, count)
		for n := 0; n < count; n++ {
			models[fmt.Sprintf("logical_%03d", n)] = id
		}
		raw, err := json.Marshal(models)
		if err != nil {
			t.Fatal(err)
		}
		values["DREAMECHO_DEVELOPMENT_PLAYER_TEXT_AUTHORIZATIONS_JSON"] = string(raw)
		cfg, err := loadPlayerTextInstallationConfiguration(func(k string) string { return values[k] })
		if count == 128 && (err != nil || len(cfg.ModelAuthorizations) != 128) {
			t.Fatal("valid bounded model set refused", err)
		}
		if count == 129 && (err == nil || cfg.Enabled) {
			t.Fatal("model mapping budget exceeded")
		}
	}
}

func TestPlayerTextInstallationPreparesNoPurchaseAndClosesOwnedSigningMaterial(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer server.Close()
	values := playerTextInstallationEnvironment()
	c, err := loadPlayerTextInstallationConfiguration(func(k string) string { return values[k] })
	if err != nil {
		t.Fatal(err)
	}
	key := []byte(strings.Repeat("k", 43))
	runtime := runtimebridge.ClientConfig{Endpoint: server.URL + "/internal/dreamecho/v1/runtime-executions", ServiceBearer: strings.Repeat("b", 43), DevelopmentLoopback: true, Timeout: 30 * time.Second}
	prepared, err := preparePlayerTextInstallation(c, runtime, playerTextInstallationValidator(t), key)
	if err != nil || prepared == nil || prepared.Runtime == nil {
		t.Fatal("local transport could not prepare", err)
	}
	key[0] = '!'
	if prepared.signingKey[0] != 'k' {
		t.Fatal("signing material aliases caller")
	}
	c.ModelAuthorizations["chat_local"] = "de_worldtextauth_" + strings.Repeat("1", 26)
	if prepared.modelAuthorizations["chat_local"] != "de_worldtextauth_"+strings.Repeat("0", 26) {
		t.Fatal("authorization map aliases caller")
	}
	prepared.Close()
	prepared.Close()
	if prepared.Runtime != nil || len(prepared.signingKey) != 0 || calls.Load() != 0 {
		t.Fatal("preparation/close purchased or retained authority", calls.Load())
	}
	if out, err := preparePlayerTextInstallation(playerTextInstallationConfiguration{}, runtimebridge.ClientConfig{}, nil, nil); err != nil || out != nil {
		t.Fatal("disabled configuration required live dependencies", err)
	}
}

func TestPlayerTextInstallationRequiresActualTypedObservationProtocol(t *testing.T) {
	old, err := wire.NewValidator([]byte(`{"$id":"urn:dreamecho:schema:root:v1","$defs":{"RuntimeExecutionResult":{"type":"object"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	values := playerTextInstallationEnvironment()
	cfg, err := loadPlayerTextInstallationConfiguration(func(k string) string { return values[k] })
	if err != nil {
		t.Fatal(err)
	}
	runtime := runtimebridge.ClientConfig{Endpoint: "http://127.0.0.1:8091/internal/dreamecho/v1/runtime-executions", ServiceBearer: strings.Repeat("b", 43), DevelopmentLoopback: true, Timeout: 30 * time.Second}
	if prepared, err := preparePlayerTextInstallation(cfg, runtime, old, []byte(strings.Repeat("k", 43))); err == nil || prepared != nil {
		if prepared != nil {
			prepared.Close()
		}
		t.Fatal("legacy result protocol silently installed as TEXT")
	}
}

func TestPlayerTextInstallationRejectsUnsafeTransportBeforeAnyRequest(t *testing.T) {
	values := playerTextInstallationEnvironment()
	c, err := loadPlayerTextInstallationConfiguration(func(k string) string { return values[k] })
	if err != nil {
		t.Fatal(err)
	}
	v := playerTextInstallationValidator(t)
	for _, test := range []struct {
		name   string
		change func(*playerTextInstallationConfiguration, *runtimebridge.ClientConfig, **wire.Validator, *[]byte)
	}{
		{"nil validator", func(_ *playerTextInstallationConfiguration, _ *runtimebridge.ClientConfig, v **wire.Validator, _ *[]byte) {
			*v = nil
		}},
		{"short key", func(_ *playerTextInstallationConfiguration, _ *runtimebridge.ClientConfig, _ **wire.Validator, k *[]byte) {
			*k = []byte("short")
		}},
		{"oversized key", func(_ *playerTextInstallationConfiguration, _ *runtimebridge.ClientConfig, _ **wire.Validator, k *[]byte) {
			*k = make([]byte, 4097)
		}},
		{"nonlocal config", func(c *playerTextInstallationConfiguration, _ *runtimebridge.ClientConfig, _ **wire.Validator, _ *[]byte) {
			c.DevelopmentLoopback = false
		}},
		{"missing world authorization", func(c *playerTextInstallationConfiguration, _ *runtimebridge.ClientConfig, _ **wire.Validator, _ *[]byte) {
			c.ModelAuthorizations = nil
		}},
		{"unbounded reserve", func(c *playerTextInstallationConfiguration, _ *runtimebridge.ClientConfig, _ **wire.Validator, _ *[]byte) {
			c.FinalizationReserve = 0
		}},
		{"production transport", func(_ *playerTextInstallationConfiguration, r *runtimebridge.ClientConfig, _ **wire.Validator, _ *[]byte) {
			r.DevelopmentLoopback = false
		}},
		{"dormant insecure TLS", func(_ *playerTextInstallationConfiguration, r *runtimebridge.ClientConfig, _ **wire.Validator, _ *[]byte) {
			r.TLS = &tls.Config{InsecureSkipVerify: true}
		}},
		{"hostname DNS", func(_ *playerTextInstallationConfiguration, r *runtimebridge.ClientConfig, _ **wire.Validator, _ *[]byte) {
			r.Endpoint = "http://localhost:8091/internal/dreamecho/v1/runtime-executions"
		}},
		{"remote", func(_ *playerTextInstallationConfiguration, r *runtimebridge.ClientConfig, _ **wire.Validator, _ *[]byte) {
			r.Endpoint = "http://203.0.113.1:8091/internal/dreamecho/v1/runtime-executions"
		}},
		{"wrong path", func(_ *playerTextInstallationConfiguration, r *runtimebridge.ClientConfig, _ **wire.Validator, _ *[]byte) {
			r.Endpoint = "http://127.0.0.1:8091/internal/dreamecho/v1/author-runtime-executions"
		}},
		{"encoded path alias", func(_ *playerTextInstallationConfiguration, r *runtimebridge.ClientConfig, _ **wire.Validator, _ *[]byte) {
			r.Endpoint = "http://127.0.0.1:8091/internal/dreamecho/v1/%72untime-executions"
		}},
		{"empty query", func(_ *playerTextInstallationConfiguration, r *runtimebridge.ClientConfig, _ **wire.Validator, _ *[]byte) {
			r.Endpoint += "?"
		}},
		{"userinfo", func(_ *playerTextInstallationConfiguration, r *runtimebridge.ClientConfig, _ **wire.Validator, _ *[]byte) {
			r.Endpoint = "http://hidden@127.0.0.1:8091/internal/dreamecho/v1/runtime-executions"
		}},
		{"missing port", func(_ *playerTextInstallationConfiguration, r *runtimebridge.ClientConfig, _ **wire.Validator, _ *[]byte) {
			r.Endpoint = "http://127.0.0.1/internal/dreamecho/v1/runtime-executions"
		}},
		{"zero port", func(_ *playerTextInstallationConfiguration, r *runtimebridge.ClientConfig, _ **wire.Validator, _ *[]byte) {
			r.Endpoint = "http://127.0.0.1:0/internal/dreamecho/v1/runtime-executions"
		}},
		{"unsafe bearer", func(_ *playerTextInstallationConfiguration, r *runtimebridge.ClientConfig, _ **wire.Validator, _ *[]byte) {
			r.ServiceBearer = strings.Repeat("b", 32) + "\x00"
		}},
		{"oversized bearer", func(_ *playerTextInstallationConfiguration, r *runtimebridge.ClientConfig, _ **wire.Validator, _ *[]byte) {
			r.ServiceBearer = strings.Repeat("b", 4097)
		}},
		{"no bounded timeout", func(_ *playerTextInstallationConfiguration, r *runtimebridge.ClientConfig, _ **wire.Validator, _ *[]byte) {
			r.Timeout = 0
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := c
			runtime := runtimebridge.ClientConfig{Endpoint: "http://127.0.0.1:8091/internal/dreamecho/v1/runtime-executions", ServiceBearer: strings.Repeat("b", 43), DevelopmentLoopback: true, Timeout: 30 * time.Second}
			validator := v
			key := []byte(strings.Repeat("k", 43))
			test.change(&cfg, &runtime, &validator, &key)
			prepared, err := preparePlayerTextInstallation(cfg, runtime, validator, key)
			if err == nil || prepared != nil {
				if prepared != nil {
					prepared.Close()
				}
				t.Fatal("unsafe runtime configuration prepared", err)
			}
			if strings.Contains(err.Error(), runtime.ServiceBearer) || strings.Contains(err.Error(), runtime.Endpoint) {
				t.Fatal("configuration error exposed connection details")
			}
		})
	}
}
