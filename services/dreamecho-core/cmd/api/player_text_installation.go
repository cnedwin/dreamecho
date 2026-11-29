package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	runtimebridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"dreamecho.local/core/platform/wire"
)

var errPlayerTextInstallationConfiguration = errors.New("explicit complete local PLAYER TEXT installation required")
var playerTextWorldAuthorizationID = regexp.MustCompile(`^de_worldtextauth_[0-9a-hjkmnp-tv-z]{26}$`)
var playerTextLogicalModelKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

type playerTextInstallationConfiguration struct {
	Enabled, DevelopmentLoopback bool
	ModelAuthorizations          map[string]string
	FinalizationReserve          time.Duration
}

func loadPlayerTextInstallationConfiguration(get func(string) string) (playerTextInstallationConfiguration, error) {
	bad := func() (playerTextInstallationConfiguration, error) {
		return playerTextInstallationConfiguration{}, errPlayerTextInstallationConfiguration
	}
	if get == nil {
		return bad()
	}
	flag := get("DREAMECHO_DEVELOPMENT_PLAYER_TEXT")
	raw := get("DREAMECHO_DEVELOPMENT_PLAYER_TEXT_AUTHORIZATIONS_JSON")
	reserve := get("DREAMECHO_DEVELOPMENT_PLAYER_TEXT_FINALIZATION_RESERVE_MS")
	if get("DREAMECHO_DEVELOPMENT_PLAYER_TEXT_AUTHORIZATION_ID") != "" {
		return bad()
	}
	if flag == "" {
		if raw != "" || reserve != "" {
			return bad()
		}
		return playerTextInstallationConfiguration{}, nil
	}
	if flag != "1" || get("DREAMECHO_MODE") != "development-loopback" || len(raw) < 2 || len(raw) > 32768 || !utf8.ValidString(raw) {
		return bad()
	}
	if _, err := wire.CanonicalHash([]byte(raw)); err != nil {
		return bad()
	}
	var decoded map[string]string
	if json.Unmarshal([]byte(raw), &decoded) != nil {
		return bad()
	}
	models, ok := clonePlayerTextModelAuthorizations(decoded)
	if !ok {
		return bad()
	}
	ms := uint64(5000)
	if reserve != "" {
		n, err := strconv.ParseUint(reserve, 10, 32)
		if err != nil || n < 1000 || n > 60000 || strconv.FormatUint(n, 10) != reserve {
			return bad()
		}
		ms = n
	}
	return playerTextInstallationConfiguration{Enabled: true, DevelopmentLoopback: true, ModelAuthorizations: models, FinalizationReserve: time.Duration(ms) * time.Millisecond}, nil
}

func clonePlayerTextModelAuthorizations(in map[string]string) (map[string]string, bool) {
	if len(in) < 1 || len(in) > 128 {
		return nil, false
	}
	out := make(map[string]string, len(in))
	for model, id := range in {
		if !playerTextLogicalModelKey.MatchString(model) || !playerTextWorldAuthorizationID.MatchString(id) {
			return nil, false
		}
		out[model] = id
	}
	return out, true
}

func playerTextRuntimeConfigurationValid(c runtimebridge.ClientConfig) bool {
	if !c.DevelopmentLoopback || c.TLS != nil || len(c.ServiceBearer) < 32 || len(c.ServiceBearer) > 4096 || c.Timeout <= 0 || c.Timeout > 2*time.Minute {
		return false
	}
	for _, b := range []byte(c.ServiceBearer) {
		if b < 33 || b > 126 {
			return false
		}
	}
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.Scheme != "http" || u.Opaque != "" || u.User != nil || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" || u.Path != "/internal/dreamecho/v1/runtime-executions" || u.String() != c.Endpoint {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	return err == nil && port > 0 && strconv.FormatUint(port, 10) == u.Port() && ip != nil && ip.IsLoopback()
}

// Prepared resources do not install a worker, grant a send or enable a public
// offer. The actual C-owned resolver and one-shot store must still be composed.
type playerTextInstallationResources struct {
	mu                  sync.Mutex
	Runtime             *runtimebridge.TextClient
	validator           *wire.Validator
	signingKey          []byte
	modelAuthorizations map[string]string
}

func preparePlayerTextInstallation(c playerTextInstallationConfiguration, runtime runtimebridge.ClientConfig, validator *wire.Validator, key []byte) (*playerTextInstallationResources, error) {
	if !c.Enabled {
		return nil, nil
	}
	models, ok := clonePlayerTextModelAuthorizations(c.ModelAuthorizations)
	if !ok || !c.DevelopmentLoopback || c.FinalizationReserve < time.Second || c.FinalizationReserve > time.Minute || validator == nil || len(key) < 32 || len(key) > 4096 || !playerTextRuntimeConfigurationValid(runtime) {
		return nil, errPlayerTextInstallationConfiguration
	}
	client, err := runtimebridge.NewTextClient(runtime, validator)
	if err != nil {
		return nil, errPlayerTextInstallationConfiguration
	}
	return &playerTextInstallationResources{Runtime: client, validator: validator, signingKey: bytes.Clone(key), modelAuthorizations: models}, nil
}

func (p *playerTextInstallationResources) Close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	client := p.Runtime
	p.Runtime = nil
	clear(p.signingKey)
	p.signingKey = nil
	p.validator = nil
	p.modelAuthorizations = nil
	p.mu.Unlock()
	if client != nil {
		client.Close()
	}
}

func (p *playerTextInstallationResources) service(store ports.PlayerTextExecutionStore, reserve time.Duration) (*core.PlayerTextExecutionService, error) {
	if p == nil {
		return nil, nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.Runtime == nil || p.validator == nil || len(p.signingKey) < 32 {
		return nil, errPlayerTextInstallationConfiguration
	}
	validator, key := p.validator, bytes.Clone(p.signingKey)
	return core.NewPlayerTextExecutionService(core.PlayerTextExecutionConfig{Funding: commerce.NewPlayerTurnExecutionReader(commerceDB.NewPlayerTurnStore()), Store: store, Validator: validator, ModelAuthorizations: p.modelAuthorizations, Runtime: p.Runtime, LocalReserve: reserve, BuildFactory: func(in core.PlayerTextFactoryInput) (core.RuntimeStepFactory, string, error) {
		factory, e := runtimebridge.NewTextStepFactory(validator, key, runtimebridge.TextRouteConfig{ConfigurationHash: in.ConfigurationHash, EffectiveMaxOutputTokens: in.EffectiveMaxOutputTokens, Selection: domain.PerformanceRouteDecision{Model: in.Model, Route: in.Route, AttemptNumber: 1, BudgetKind: "normal", EffectiveDeadline: in.DeadlineAt}, Deployment: runtimebridge.TextDeployment{ProviderIdentity: in.ProviderIdentity, ProviderProfileKey: in.ProviderProfileKey, ProviderModelKey: in.ProviderModelKey, MaxOutputTokens: in.EffectiveMaxOutputTokens}})
		if e != nil {
			return nil, "", e
		}
		return factory.Prepare, factory.RouteHash(), nil
	}})
}
