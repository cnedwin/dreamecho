package main

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestAuthorCapabilityHostRequiresSeparateExplicitConfiguration(t *testing.T) {
	empty := func(string) string { return "" }
	c, e := loadAuthorCapabilityConfiguration(empty)
	if e != nil || c.Enabled {
		t.Fatal("unconfigured AUTHOR must be disabled")
	}
	values := map[string]string{"DREAMECHO_AUTHOR_CAPABILITY_SERVICE_KEY": "reviewed_author"}
	get := func(k string) string { return values[k] }
	if _, e = loadAuthorCapabilityConfiguration(get); e == nil {
		t.Fatal("partial disabled configuration must not activate")
	}
	values["DREAMECHO_DEVELOPMENT_AUTHOR_CAPABILITY"] = "1"
	values["DREAMECHO_MODE"] = "development-loopback"
	values["DREAMECHO_AUTHOR_CAPABILITY_DATABASE_URL"] = "configured-execution"
	values["DREAMECHO_AUTHOR_CAPABILITY_DISCOVERY_DATABASE_URL"] = "configured-discovery"
	values["DREAMECHO_AUTHOR_CAPABILITY_CORE_ENDPOINTS_JSON"] = "{}"
	values["DREAMECHO_AUTHOR_CAPABILITY_FIRST_SIGNING_KEY_BASE64"] = base64.RawStdEncoding.EncodeToString([]byte(strings.Repeat("a", 32)))
	values["DREAMECHO_AUTHOR_CAPABILITY_SIGNING_KEY_BASE64"] = values["DREAMECHO_AUTHOR_CAPABILITY_FIRST_SIGNING_KEY_BASE64"]
	if _, e = loadAuthorCapabilityConfiguration(get); e == nil {
		t.Fatal("first and follow-on signing authority must be distinct")
	}
	values["DREAMECHO_AUTHOR_CAPABILITY_SIGNING_KEY_BASE64"] = base64.RawStdEncoding.EncodeToString([]byte(strings.Repeat("b", 32)))
	c, e = loadAuthorCapabilityConfiguration(get)
	if e != nil || !c.Enabled {
		t.Fatal("explicit loader does not install endpoints or start any service", e)
	}
	values["DREAMECHO_DEVELOPMENT_AUTHOR_SYNTHETIC"] = "1"
	if _, e = loadAuthorCapabilityConfiguration(get); e == nil {
		t.Fatal("synthetic and production service lanes must not be combined")
	}
}

func TestMainConfigurationActuallyLoadsAuthorCapabilityLane(t *testing.T) {
	values := studioConfigValues()
	values["DREAMECHO_AUTHOR_CAPABILITY_SERVICE_KEY"] = "unregistered-partial"
	if _, err := loadConfiguration(func(k string) string { return values[k] }); err == nil {
		t.Fatal("composition root ignored partial capability configuration")
	}
	values["DREAMECHO_DEVELOPMENT_AUTHOR_CAPABILITY"] = "1"
	values["DREAMECHO_AUTHOR_CAPABILITY_DATABASE_URL"] = "execution-test-only"
	values["DREAMECHO_AUTHOR_CAPABILITY_DISCOVERY_DATABASE_URL"] = "discovery-test-only"
	values["DREAMECHO_AUTHOR_CAPABILITY_CORE_ENDPOINTS_JSON"] = "{}"
	values["DREAMECHO_AUTHOR_CAPABILITY_FIRST_SIGNING_KEY_BASE64"] = base64.RawStdEncoding.EncodeToString([]byte(strings.Repeat("a", 32)))
	values["DREAMECHO_AUTHOR_CAPABILITY_SIGNING_KEY_BASE64"] = base64.RawStdEncoding.EncodeToString([]byte(strings.Repeat("b", 32)))
	if _, err := loadConfiguration(func(k string) string { return values[k] }); err == nil {
		t.Fatal("AUTHOR lane requires a separately configured Studio account")
	}
	values["DREAMECHO_STUDIO_HTTP_ADDRESS"] = "127.0.0.1:8081"
	values["DREAMECHO_DEVELOPMENT_AUTHOR_ACCOUNT_JSON"] = "{}"
	config, err := loadConfiguration(func(k string) string { return values[k] })
	if err != nil || !config.authorCapability.Enabled {
		t.Fatalf("explicit capability configuration not loaded: %v", err)
	}
	// This is loader admission only; installation still verifies DB registrations.
}
