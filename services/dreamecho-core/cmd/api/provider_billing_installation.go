package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"dreamecho.local/core/internal/commerce/adapters/billinghttp"
	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

// Billing lookup requires its own explicit deployment/trust bundle. A Runtime
// signing key, a successful execution, or a user URL cannot enable it.
type providerBillingConfiguration struct {
	Enabled bool
	Source  billinghttp.Config
	Bearer  string
}

var errProviderBillingConfiguration = errors.New("complete explicit independent supplier billing configuration required")

func loadProviderBillingConfiguration(get func(string) string) (providerBillingConfiguration, error) {
	var c providerBillingConfiguration
	if get == nil {
		return c, errProviderBillingConfiguration
	}
	flag, raw, bearer := get("DREAMECHO_PROVIDER_BILLING_ENABLED"), get("DREAMECHO_PROVIDER_BILLING_CONFIG_JSON"), get("DREAMECHO_PROVIDER_BILLING_SERVICE_BEARER")
	if flag == "" {
		if raw != "" || bearer != "" {
			return c, errProviderBillingConfiguration
		}
		return c, nil
	}
	if flag != "1" || get("DREAMECHO_MODE") != "development-loopback" || len(raw) < 2 || len(raw) > 16384 || len(bearer) < 16 || len(bearer) > 8192 || strings.IndexFunc(bearer, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return c, errProviderBillingConfiguration
	}
	var decodeErr error
	c.Source, decodeErr = billinghttp.DecodeConfig([]byte(raw))
	if decodeErr != nil {
		return c, errProviderBillingConfiguration
	}
	s, e := billinghttp.New(c.Source, func(context.Context, string, uint64) (string, error) { return bearer, nil })
	if e != nil {
		return c, errProviderBillingConfiguration
	}
	s.Close()
	c.Enabled = true
	c.Bearer = bearer
	return c, nil
}

type providerBillingInstallation struct {
	Service *commerce.ProviderBillingService
	source  *billinghttp.Source
	cancel  context.CancelFunc
}

func (p *providerBillingInstallation) Close() {
	if p != nil {
		p.cancel()
		p.source.Close()
	}
}
func newProviderBillingInstallation(ctx context.Context, c providerBillingConfiguration, manager *platform.Manager, coordinator *core.Service, namespace commerce.ProviderBillingScope) (*providerBillingInstallation, error) {
	if !c.Enabled {
		return nil, nil
	}
	if manager == nil || coordinator == nil {
		return nil, errProviderBillingConfiguration
	}
	source, e := billinghttp.New(c.Source, func(_ context.Context, ref string, generation uint64) (string, error) {
		if ref != c.Source.CredentialReference || generation != c.Source.CredentialGeneration {
			return "", errProviderBillingConfiguration
		}
		return c.Bearer, nil
	})
	if e != nil {
		return nil, e
	}
	service, e := commerce.NewProviderBillingService(commerce.ProviderBillingConfig{Enabled: true, UnitOfWork: commerceDB.NewProviderBillingUnitOfWork(manager), Store: commerceDB.NewProviderBillingStore(), Source: source, AuthorityID: c.Source.AuthorityID, Authority: func(tx context.Context, v commerce.ProviderBillingScope) error {
		return coordinator.CheckInspectionAuthority(tx, core.Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region})
	}})
	if e != nil {
		source.Close()
		return nil, e
	}
	worker, cancel := context.WithCancel(ctx)
	out := &providerBillingInstallation{Service: service, source: source, cancel: cancel}
	go func() {
		timer := time.NewTicker(time.Minute)
		defer timer.Stop()
		for {
			select {
			case <-worker.Done():
				return
			case <-timer.C:
				_ = service.RunPending(worker, namespace, 1)
			}
		}
	}()
	return out, nil
}
