package main

import (
	"context"
	"dreamecho.local/core/internal/commerce/adapters/paymenthttp"
	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	core "dreamecho.local/core/internal/operations/application/facade"
	transport "dreamecho.local/core/internal/operations/transport/http"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"net/http"
	"strings"
	"time"
)

type retailPurchaseConfiguration struct {
	Enabled bool
	Source  paymenthttp.RetailConfig
	Bearer  string
}

var errRetailPurchaseConfiguration = errors.New("complete independent retail merchant configuration required")

func loadRetailPurchaseConfiguration(get func(string) string) (retailPurchaseConfiguration, error) {
	var c retailPurchaseConfiguration
	if get == nil {
		return c, errRetailPurchaseConfiguration
	}
	flag, raw, bearer := get("DREAMECHO_RETAIL_PURCHASES_ENABLED"), get("DREAMECHO_RETAIL_PAYMENT_CONFIG_JSON"), get("DREAMECHO_RETAIL_PAYMENT_SERVICE_BEARER")
	if flag == "" {
		if raw != "" || bearer != "" {
			return c, errRetailPurchaseConfiguration
		}
		return c, nil
	}
	if flag != "1" || len(raw) < 2 || len(raw) > 16384 || len(bearer) < 16 || len(bearer) > 8192 || strings.IndexFunc(bearer, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return c, errRetailPurchaseConfiguration
	}
	var e error
	c.Source, e = paymenthttp.DecodeRetailConfig([]byte(raw))
	if e != nil {
		return c, e
	}
	source, e := paymenthttp.NewRetailBridge(c.Source, func(context.Context, string, uint64) (string, error) { return bearer, nil })
	if e != nil {
		return c, e
	}
	source.Close()
	c.Enabled = true
	c.Bearer = bearer
	return c, nil
}

type retailPurchaseInstallation struct {
	Handler http.Handler
	source  *paymenthttp.RetailBridge
}

func (p *retailPurchaseInstallation) Close() {
	if p != nil && p.source != nil {
		p.source.Close()
	}
}
func newRetailPurchaseInstallation(c retailPurchaseConfiguration, manager *platform.Manager, application *core.PublicCore, ids *identity.Service, admission *transport.AdmissionBudget) (*retailPurchaseInstallation, error) {
	if !c.Enabled {
		h, e := transport.NewRetailPurchaseHandler(transport.RetailPurchaseHandlerConfig{})
		return &retailPurchaseInstallation{Handler: h}, e
	}
	if manager == nil || application == nil || ids == nil || admission == nil {
		return nil, errRetailPurchaseConfiguration
	}
	source, e := paymenthttp.NewRetailBridge(c.Source, func(_ context.Context, ref string, generation uint64) (string, error) {
		if ref != c.Source.CredentialReference || generation != c.Source.CredentialGeneration {
			return "", errRetailPurchaseConfiguration
		}
		return c.Bearer, nil
	})
	if e != nil {
		return nil, e
	}
	service, e := commerce.NewRetailPurchaseService(commerce.RetailPurchaseConfig{Enabled: true, UnitOfWork: commerceDB.NewRetailPurchaseUnitOfWork(manager), Store: commerceDB.NewRetailPurchaseStore(), Bridge: source, Authority: application.RetailPurchaseAuthority})
	if e != nil {
		source.Close()
		return nil, e
	}
	handler, e := transport.NewRetailPurchaseHandler(transport.RetailPurchaseHandlerConfig{Enabled: true, Admission: admission, Authorizer: composition.NewSessionAuthorizer(manager, ids, time.Now), Service: service})
	if e != nil {
		source.Close()
		return nil, e
	}
	return &retailPurchaseInstallation{Handler: handler, source: source}, nil
}
