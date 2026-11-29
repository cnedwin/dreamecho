package main

import (
	"context"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAuthorSyntheticConfigurationRequiresExplicitCompleteIndependentServices(t *testing.T) {
	v := studioConfigValues()
	get := func(k string) string { return v[k] }
	c, e := loadConfiguration(get)
	if e != nil || c.authorSynthetic.Enabled {
		t.Fatal("implicit author executor", e)
	}
	for _, flag := range []string{"0", "true", "yes", "2"} {
		v["DREAMECHO_DEVELOPMENT_AUTHOR_SYNTHETIC"] = flag
		if _, e = loadConfiguration(get); e == nil {
			t.Fatal("nonexplicit flag enabled service", flag)
		}
	}
	v["DREAMECHO_DEVELOPMENT_AUTHOR_SYNTHETIC"] = "1"
	if _, e = loadConfiguration(get); e == nil {
		t.Fatal("executor without AUTHOR host")
	}
	v["DREAMECHO_STUDIO_HTTP_ADDRESS"] = "127.0.0.1:8081"
	v["DREAMECHO_DEVELOPMENT_AUTHOR_ACCOUNT_JSON"] = "{}"
	v["DREAMECHO_AUTHOR_EXECUTION_DATABASE_URL"] = "host=127.0.0.1 user=author_exec dbname=fixture"
	v["DREAMECHO_AUTHOR_EXECUTION_DISCOVERY_DATABASE_URL"] = "host=127.0.0.1 user=author_discovery dbname=fixture"
	v["DREAMECHO_AUTHOR_EXECUTION_SERVICE_KEY"] = "local_author_synthetic_v1"
	c, e = loadConfiguration(get)
	if e != nil || !c.authorSynthetic.Enabled {
		t.Fatal("complete explicit service denied", e)
	}
	for _, tc := range []struct{ key, value string }{
		{"DREAMECHO_AUTHOR_EXECUTION_DATABASE_URL", "host=127.0.0.1 user=app dbname=fixture"},
		{"DREAMECHO_AUTHOR_EXECUTION_DISCOVERY_DATABASE_URL", "host=127.0.0.1 user=author_exec dbname=fixture"},
		{"DREAMECHO_AUTHOR_EXECUTION_DATABASE_URL", "host=127.0.0.1 user=author_exec dbname=other"},
		{"DREAMECHO_AUTHOR_EXECUTION_DATABASE_URL", "host=192.0.2.2 user=author_exec dbname=fixture"},
		{"DREAMECHO_AUTHOR_EXECUTION_SERVICE_KEY", "../local"},
		{"DREAMECHO_AUTHOR_EXECUTION_LEASE_MS", "999"},
		{"DREAMECHO_AUTHOR_EXECUTION_LEASE_MS", "90001"},
		{"DREAMECHO_AUTHOR_EXECUTION_WORKERS", "5"},
		{"DREAMECHO_AUTHOR_EXECUTION_QUEUE_SIZE", "0"},
		{"DREAMECHO_AUTHOR_EXECUTION_POLL_MS", "49"},
	} {
		t.Run(tc.key+tc.value, func(t *testing.T) {
			old := v[tc.key]
			v[tc.key] = tc.value
			defer func() { v[tc.key] = old }()
			if _, e := loadConfiguration(get); e == nil {
				t.Fatal("unsafe execution configuration admitted")
			}
		})
	}
	delete(v, "DREAMECHO_DEVELOPMENT_AUTHOR_SYNTHETIC")
	if _, e = loadConfiguration(get); e == nil {
		t.Fatal("orphan service secrets silently accepted while disabled")
	}
}

func TestAuthorSyntheticDisabledCompositionOpensNoServicePool(t *testing.T) {
	installation, e := newAuthorSyntheticInstallation(context.Background(), authorSyntheticConfiguration{}, domain.Attachment{}, core.Scope{}, core.PublicCoreConfig{}, nil, nil)
	if e != nil || installation != nil {
		t.Fatal("disabled switch installed or opened a service", e)
	}
}

func TestAuthorSyntheticLauncherPolicyPassesActualDomainAndConfiguration(t *testing.T) {
	raw, e := os.ReadFile("testdata/author-synthetic-policy-request.json")
	if e != nil {
		t.Fatal(e)
	}
	var request struct {
		Definition domain.PerformancePolicyDefinitionV1 `json:"definition"`
	}
	if json.Unmarshal(raw, &request) != nil {
		t.Fatal("invalid shared launcher fixture")
	}
	if _, e = domain.NewPerformancePolicy(request.Definition); e != nil {
		t.Fatal("schema-valid launcher policy violates domain", e)
	}
	definition, e := json.Marshal(request.Definition)
	if e != nil {
		t.Fatal(e)
	}
	definition, e = jsoncanonicalizer.Transform(definition)
	if e != nil {
		t.Fatal(e)
	}
	meta := domain.PerformancePolicyMetadata{PolicyID: "de_policy_" + strings.Repeat("0", 26), Revision: 1, ContentHash: domain.PerformancePolicyRawHash(definition), PublishedBy: "de_principal_" + strings.Repeat("0", 26), PublishedAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}
	meta.ETag = domain.PerformancePolicyETag(meta)
	keys := []string{}
	for _, offer := range request.Definition.Offers {
		keys = append(keys, offer.Key)
	}
	config, hash, e := core.AuthorExecutionConfiguration(domain.PerformancePolicySnapshot{Metadata: meta, DefinitionJSON: definition}, core.NewLocalSyntheticAuthorHandler().Describe(), []string{"ugc_text", "ugc_tags"}, keys)
	if e != nil || hash != domain.PerformancePolicyRawHash(config) || len(config) == 0 || len(config) > 262144 {
		t.Fatal("actual local configuration rejected", e)
	}
}

func TestAuthorSyntheticInitializationRequiresSeparateExactCommand(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want bool
		bad  bool
	}{{nil, false, false}, {[]string{"--initialize-author-synthetic-fixture"}, true, false}, {[]string{"--initialize-author-synthetic-fixture=1"}, false, true}, {[]string{"--initialize-author-synthetic-fixture", "resume"}, false, true}} {
		actual, e := authorSyntheticInitializationCommand(tc.args)
		if actual != tc.want || (e != nil) != tc.bad {
			t.Fatal("initialization command implicit or ambiguous", tc.args, actual, e)
		}
	}
}
