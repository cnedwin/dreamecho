package main

import (
	"strings"
	"testing"
)

func TestDevelopmentConfigurationCannotImplicitlyEnableOrExposeDatabaseAdmin(t *testing.T) {
	if _, e := loadConfiguration(func(string) string { return "" }); e == nil {
		t.Fatal("implicit development startup")
	}
	values := map[string]string{"DREAMECHO_MODE": "development-loopback", "DREAMECHO_DATABASE_URL": "host=127.0.0.1 user=app dbname=fixture", "DREAMECHO_ROOT": "C:/fixture", "DREAMECHO_DEVELOPMENT_ATTACHMENT_JSON": "{}", "DREAMECHO_DEVELOPMENT_BOOTSTRAP_NONCE": strings.Repeat("n", 43), "DREAMECHO_ISSUER_SECRET": strings.Repeat("i", 43), "DREAMECHO_RUNTIME_HMAC_SECRET": strings.Repeat("h", 43), "DREAMECHO_RUNTIME_SERVICE_BEARER": strings.Repeat("b", 43), "DREAMECHO_CURSOR_KEY": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
	values["DREAMECHO_JOB_DISCOVERY_DATABASE_URL"] = "host=127.0.0.1 user=discovery dbname=fixture"
	values["DREAMECHO_DEVELOPMENT_ACCOUNT_JSON"] = "{}"
	if _, e := loadConfiguration(func(k string) string { return values[k] }); e != nil {
		t.Fatal(e)
	}
	values["DREAMECHO_HTTP_ADDRESS"] = "0.0.0.0:8080"
	if _, e := loadConfiguration(func(k string) string { return values[k] }); e == nil {
		t.Fatal("public fixture listener")
	}
}
