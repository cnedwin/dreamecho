package main

import (
	"strings"
	"testing"
)

func entitlementConfigurationValues() map[string]string {
	return map[string]string{
		"DREAMECHO_MODE": "development-loopback", "DREAMECHO_DATABASE_URL": "host=127.0.0.1 user=app dbname=fixture", "DREAMECHO_JOB_DISCOVERY_DATABASE_URL": "host=127.0.0.1 user=discovery dbname=fixture", "DREAMECHO_ROOT": "C:/fixture", "DREAMECHO_DEVELOPMENT_ATTACHMENT_JSON": "{}", "DREAMECHO_DEVELOPMENT_BOOTSTRAP_NONCE": strings.Repeat("n", 43), "DREAMECHO_ISSUER_SECRET": strings.Repeat("i", 43), "DREAMECHO_RUNTIME_HMAC_SECRET": strings.Repeat("h", 43), "DREAMECHO_RUNTIME_SERVICE_BEARER": strings.Repeat("b", 43), "DREAMECHO_CURSOR_KEY": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "DREAMECHO_DEVELOPMENT_ACCOUNT_JSON": "{}", "DREAMECHO_STUDIO_HTTP_ADDRESS": "127.0.0.1:8081", "DREAMECHO_DEVELOPMENT_AUTHOR_ACCOUNT_JSON": "{}", "DREAMECHO_OPERATOR_HTTP_ADDRESS": "127.0.0.1:8082", "DREAMECHO_DEVELOPMENT_OPERATOR_ACCOUNT_JSON": "{}",
	}
}
func TestDevelopmentEntitlementFixturesRequireDedicatedExplicitCurrentFlag(t *testing.T) {
	for _, row := range []struct {
		raw            string
		enabled, valid bool
	}{{"", false, true}, {"1", true, true}, {"0", false, false}, {"true", false, false}, {" 1", false, false}, {"1 ", false, false}} {
		t.Run("flag_"+row.raw, func(t *testing.T) {
			v := entitlementConfigurationValues()
			v["DREAMECHO_DEVELOPMENT_ENTITLEMENT_FIXTURES"] = row.raw
			c, err := loadConfiguration(func(k string) string { return v[k] })
			if (err == nil) != row.valid || (row.valid && c.developmentEntitlementFixtures != row.enabled) {
				t.Fatalf("flag %q enabled=%v err=%v", row.raw, c.developmentEntitlementFixtures, err)
			}
		})
	}
	v := entitlementConfigurationValues()
	delete(v, "DREAMECHO_OPERATOR_HTTP_ADDRESS")
	delete(v, "DREAMECHO_DEVELOPMENT_OPERATOR_ACCOUNT_JSON")
	v["DREAMECHO_DEVELOPMENT_ENTITLEMENT_FIXTURES"] = "1"
	if _, err := loadConfiguration(func(k string) string { return v[k] }); err == nil {
		t.Fatal("fixture benefits enabled without explicit operator host")
	}
}
