package runtimebridge

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

func textRouteConfig() TextRouteConfig {
	return TextRouteConfig{
		ConfigurationHash:        "sha256:" + strings.Repeat("a", 64),
		EffectiveMaxOutputTokens: 128,
		Deployment:               TextDeployment{ProviderIdentity: "http-text:" + strings.Repeat("d", 64), ProviderProfileKey: "local_http", ProviderModelKey: "text-model-1", MaxOutputTokens: 128},
		Selection: domain.PerformanceRouteDecision{
			Model:      domain.PerformanceModelV1{Key: "actor_text", Capability: domain.PerformanceChatText, Label: domain.PerformanceLabelV1{EN: "Text", ZH: "文本"}, ProviderProfileKey: "local_http", ProviderModelKey: "text-model-1", Enabled: true, ProviderCostUpperBound: "7", ProviderCostCurrency: "USD", MaxInputTokens: 1024, MaxOutputTokens: 128, RequestTimeoutMs: 3000},
			Route:      domain.PerformanceRouteV1{Key: "chat", Capability: domain.PerformanceChatText, PrimaryModelKey: "actor_text", BackupModelKeys: []string{}, KnownFailureMaxAttempts: 2, FailureThreshold: 2, FailureWindowSeconds: 60, CooldownSeconds: 30, HalfOpenLeaseSeconds: 10, RetryBackoffMs: 0, OperationDeadlineMs: 30000},
			BudgetKind: "normal", AttemptNumber: 1, EffectiveDeadline: time.Now().UTC().Add(time.Minute),
		},
	}
}

func TestTextRouteFactoryBindsSelectedModelToSignedDispatch(t *testing.T) {
	v, input, command := assemblerFixture(t)
	config := textRouteConfig()
	factory, err := NewTextStepFactory(v, []byte(strings.Repeat("k", 32)), config)
	if err != nil {
		t.Fatal(err)
	}
	config.Selection.Route.BackupModelKeys = append(config.Selection.Route.BackupModelKeys, "changed")
	config.Selection.Model.ProviderModelKey = "changed"
	config.Deployment.ProviderIdentity = "changed"
	command.RouteHash = factory.RouteHash()
	command, builder, _, err := factory.Prepare(core.RuntimeStepSnapshot{Context: input.Context, Input: input.Input, IntentJSON: input.IntentJSON}, command)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	_, draft, err := builder.Build(command, core.DispatchBudget{NormalUsed: 1}, now)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := builder.Seal(draft, now.Add(time.Millisecond))
	if err != nil || v.Validate("#/$defs/RuntimeExecutionRequest", raw) != nil {
		t.Fatalf("closed wire: %v", err)
	}
	var request struct {
		Steps []struct {
			SentDispatch struct {
				ProviderIdentity, RouteSnapshotHash string
				Budget                              struct{ CostUpperBound, CostCurrency string }
				ExpiresAt                           time.Time
			}
		}
	}
	if err = json.Unmarshal(raw, &request); err != nil {
		t.Fatal(err)
	}
	d := request.Steps[0].SentDispatch
	if d.ProviderIdentity != "http-text:"+strings.Repeat("d", 64) || d.RouteSnapshotHash != factory.RouteHash() || d.Budget.CostUpperBound != "7" || d.Budget.CostCurrency != "USD" || !d.ExpiresAt.Equal(now.Add(3*time.Second)) {
		t.Fatalf("selected deployment not pinned: %+v", d)
	}
}

func TestTextRouteFactoryRejectsUnsupportedOrSubstitutedAuthority(t *testing.T) {
	v, _, _ := assemblerFixture(t)
	cases := []struct {
		name   string
		change func(*TextRouteConfig)
	}{
		{"model", func(c *TextRouteConfig) { c.Deployment.ProviderModelKey = "different" }},
		{"profile", func(c *TextRouteConfig) { c.Deployment.ProviderProfileKey = "different" }},
		{"non-text", func(c *TextRouteConfig) { c.Selection.Model.Capability = domain.PerformanceUGCText }},
		{"disabled", func(c *TextRouteConfig) { c.Selection.Model.Enabled = false }},
		{"not-in-route", func(c *TextRouteConfig) { c.Selection.Model.Key = "different" }},
		{"fallback-needs-durable-world-authority", func(c *TextRouteConfig) { c.Selection.AttemptNumber = 2 }},
		{"probe-needs-durable-world-lease", func(c *TextRouteConfig) { c.Selection.HalfOpenProbeRequired = true }},
		{"extra-needs-durable-world-authority", func(c *TextRouteConfig) { c.Selection.BudgetKind = "extra" }},
		{"identity", func(c *TextRouteConfig) { c.Deployment.ProviderIdentity = "deterministic-fixture:test-only" }},
		{"missing-config-hash", func(c *TextRouteConfig) { c.ConfigurationHash = "" }},
		{"deployment-cap-mismatch", func(c *TextRouteConfig) { c.Deployment.MaxOutputTokens = 129 }},
		{"effective-cap-missing", func(c *TextRouteConfig) { c.EffectiveMaxOutputTokens = 0 }},
		{"effective-cap-exceeds-model", func(c *TextRouteConfig) { c.Selection.Model.MaxOutputTokens = 127 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := textRouteConfig()
			tc.change(&c)
			if f, e := NewTextStepFactory(v, []byte(strings.Repeat("k", 32)), c); e == nil || f != nil {
				t.Fatal("invalid or unsupported selected route accepted")
			}
		})
	}
}

func TestTextRouteFactoryRejectsCallerRouteBudgetAttemptAndElapsedDeadline(t *testing.T) {
	v, input, base := assemblerFixture(t)
	config := textRouteConfig()
	f, err := NewTextStepFactory(v, []byte(strings.Repeat("k", 32)), config)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"route", "budget", "attempt"} {
		t.Run(field, func(t *testing.T) {
			c := base
			c.RouteHash = f.RouteHash()
			switch field {
			case "route":
				c.RouteHash = "sha256:" + strings.Repeat("e", 64)
			case "budget":
				c.BudgetKind = "EXTRA"
			case "attempt":
				c.CallAttempt = 2
			}
			if _, b, _, e := f.Prepare(core.RuntimeStepSnapshot{Context: input.Context, Input: input.Input, IntentJSON: input.IntentJSON}, c); e == nil || b != nil {
				t.Fatal("caller substitution accepted")
			}
		})
	}
	base.RouteHash = f.RouteHash()
	c, b, _, err := f.Prepare(core.RuntimeStepSnapshot{Context: input.Context, Input: input.Input, IntentJSON: input.IntentJSON}, base)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = b.Build(c, core.DispatchBudget{NormalUsed: 1}, config.Selection.EffectiveDeadline); err == nil {
		t.Fatal("expired selected route dispatched")
	}
	before := config.Selection.EffectiveDeadline.Add(-time.Millisecond)
	_, draft, err := b.Build(c, core.DispatchBudget{NormalUsed: 1}, before)
	if err != nil {
		t.Fatal(err)
	}
	value, _ := rawObject(draft)
	d := value["steps"].([]any)[0].(map[string]any)["sentDispatch"].(map[string]any)
	if d["expiresAt"] != config.Selection.EffectiveDeadline.Format(time.RFC3339Nano) {
		t.Fatal("model timeout outlived selected route deadline")
	}
}
