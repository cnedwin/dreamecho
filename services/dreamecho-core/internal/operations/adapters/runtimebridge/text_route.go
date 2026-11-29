package runtimebridge

import (
	"bytes"
	"encoding/hex"
	"strings"
	"time"

	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/platform/wire"
)

// TextDeployment is immutable server configuration, not a caller-supplied model
// hint or a routing grant. Changing any deployed model/endpoint requires a new
// registered identity; Runtime compares this identity before provider I/O.
type TextDeployment struct {
	ProviderIdentity   string `json:"providerIdentity"`
	ProviderProfileKey string `json:"providerProfileKey"`
	ProviderModelKey   string `json:"providerModelKey"`
	MaxOutputTokens    uint64 `json:"maxOutputTokens"`
}

type TextRouteConfig struct {
	ConfigurationHash        string
	EffectiveMaxOutputTokens uint64
	Selection                domain.PerformanceRouteDecision
	Deployment               TextDeployment
}

// TextStepFactory only adapts a trusted selected TEXT configuration to the
// existing world dispatch protocol. It performs no routing admission, health
// mutation, provider call, usage booking or customer charge. AdmitDispatch must
// still establish the actual worker/turn/fence and durable one-shot consumption.
type TextStepFactory struct {
	validator *wire.Validator
	key       []byte
	config    TextRouteConfig
	routeHash string
}

func textHash(value string) bool {
	if !strings.HasPrefix(value, "sha256:") || len(value) != 71 || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value[7:])
	return err == nil
}

func NewTextStepFactory(v *wire.Validator, key []byte, c TextRouteConfig) (*TextStepFactory, error) {
	s := c.Selection
	if v == nil || len(key) < 32 || !textHash(c.ConfigurationHash) || s.Model.Capability != domain.PerformanceChatText || s.Route.Capability != domain.PerformanceChatText || !s.Model.Enabled || s.AttemptNumber != 1 || s.BudgetKind != "normal" || s.HalfOpenProbeRequired || s.BackoffMs != 0 || s.EffectiveDeadline.IsZero() {
		return nil, ErrBoundary
	}
	if c.EffectiveMaxOutputTokens == 0 || c.EffectiveMaxOutputTokens > s.Model.MaxOutputTokens || c.Deployment.MaxOutputTokens != c.EffectiveMaxOutputTokens {
		return nil, ErrBoundary
	}
	if v.Validate("#/$defs/PerformanceModelV1", marshal(s.Model)) != nil || v.Validate("#/$defs/PerformanceRouteV1", marshal(s.Route)) != nil {
		return nil, ErrBoundary
	}
	if c.Deployment.ProviderProfileKey != s.Model.ProviderProfileKey || c.Deployment.ProviderModelKey != s.Model.ProviderModelKey || !strings.HasPrefix(c.Deployment.ProviderIdentity, "http-text:") || !textHash("sha256:"+strings.TrimPrefix(c.Deployment.ProviderIdentity, "http-text:")) {
		return nil, ErrBoundary
	}
	member := s.Route.PrimaryModelKey == s.Model.Key
	for _, key := range s.Route.BackupModelKeys {
		member = member || key == s.Model.Key
	}
	if !member {
		return nil, ErrBoundary
	}
	c.Selection.Route.BackupModelKeys = append([]string{}, s.Route.BackupModelKeys...)
	c.Selection.QuotaPolicies = nil // Not a quota or retail authority projection.
	c.Selection.Offer = domain.PerformanceOfferV1{}
	c.Selection.ModeKey = nil
	snapshot := struct {
		SchemaVersion            string                    `json:"schemaVersion"`
		ConfigurationHash        string                    `json:"configurationHash"`
		EffectiveMaxOutputTokens uint64                    `json:"effectiveMaxOutputTokens"`
		Route                    domain.PerformanceRouteV1 `json:"route"`
		Model                    domain.PerformanceModelV1 `json:"model"`
		Deployment               TextDeployment            `json:"deployment"`
	}{"1", c.ConfigurationHash, c.EffectiveMaxOutputTokens, c.Selection.Route, c.Selection.Model, c.Deployment}
	return &TextStepFactory{validator: v, key: bytes.Clone(key), config: c, routeHash: hash(snapshot)}, nil
}

func (f *TextStepFactory) RouteHash() string {
	if f == nil {
		return ""
	}
	return f.routeHash
}

func (f *TextStepFactory) Prepare(s core.RuntimeStepSnapshot, c core.DispatchCommand) (core.DispatchCommand, core.DispatchAssembler, memory.SourceManifest, error) {
	if f == nil || c.RouteHash != f.routeHash || c.CallAttempt != 1 || c.PlanRevision != 1 || c.BudgetKind != "NORMAL" {
		return c, nil, memory.SourceManifest{}, ErrBoundary
	}
	a, err := NewAssembler(f.validator, f.key, StepInput{Context: s.Context, Input: s.Input, IntentJSON: s.IntentJSON, ProviderIdentity: f.config.Deployment.ProviderIdentity, ProviderIdempotencyKey: "dreamecho-provider-" + c.ProviderCallID, CostUpperBound: f.config.Selection.Model.ProviderCostUpperBound, CostCurrency: f.config.Selection.Model.ProviderCostCurrency, Lifetime: time.Duration(f.config.Selection.Model.RequestTimeoutMs) * time.Millisecond, TextMaxOutputTokens: f.config.EffectiveMaxOutputTokens})
	if err != nil {
		return c, nil, memory.SourceManifest{}, err
	}
	return a.Bind(c), &textAssembler{base: a, routeHash: f.routeHash, deadline: f.config.Selection.EffectiveDeadline}, a.Manifest(), nil
}

type textAssembler struct {
	base      *Assembler
	routeHash string
	deadline  time.Time
}

func (a *textAssembler) Build(c core.DispatchCommand, b core.DispatchBudget, now time.Time) (string, []byte, error) {
	if a == nil || a.base == nil || c.RouteHash != a.routeHash || c.CallAttempt != 1 || c.PlanRevision != 1 || c.BudgetKind != "NORMAL" || now.IsZero() || !now.Before(a.deadline) {
		return "", nil, ErrBoundary
	}
	// The original route deadline wins over the model timeout. This serializer
	// cannot grant fresh time to a later replay or retry.
	clone := *a.base
	clone.input = a.base.input
	if remaining := a.deadline.Sub(now); remaining < clone.input.Lifetime {
		clone.input.Lifetime = remaining
	}
	return clone.Build(c, b, now)
}

func (a *textAssembler) Seal(raw []byte, consumed time.Time) ([]byte, error) {
	if a == nil || a.base == nil || a.base.validator.Validate("#/$defs/RuntimeExecutionRequest", raw) != nil {
		return nil, ErrBoundary
	}
	body, err := rawObject(raw)
	if err != nil {
		return nil, err
	}
	steps, ok := body["steps"].([]any)
	if !ok || len(steps) != 1 {
		return nil, ErrBoundary
	}
	step, ok := steps[0].(map[string]any)
	if !ok {
		return nil, ErrBoundary
	}
	d, ok := step["sentDispatch"].(map[string]any)
	if !ok {
		return nil, ErrBoundary
	}
	budget, ok := d["budget"].(map[string]any)
	if !ok {
		return nil, ErrBoundary
	}
	expires, err := time.Parse(time.RFC3339Nano, d["expiresAt"].(string))
	if err != nil || consumed.IsZero() || !consumed.Before(expires) || expires.After(a.deadline) || d["routeSnapshotHash"] != a.routeHash || d["providerIdentity"] != a.base.input.ProviderIdentity || budget["costUpperBound"] != a.base.input.CostUpperBound || budget["costCurrency"] != a.base.input.CostCurrency {
		return nil, ErrBoundary
	}
	return a.base.Seal(raw, consumed)
}
