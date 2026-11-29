package composition

import (
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
)

type DevelopmentOperationsHostConfig struct {
	ExplicitDevelopmentLoopback bool
	Host, StudioDirectory       string
	PlayerHost, StudioHost      string
	BootstrapJSON               []byte
	API                         http.Handler
	CommunityEnabled bool
	RetailPurchasesEnabled      bool
}

// NewDevelopmentOperationsHostHandler admits the OPERATOR bootstrap shape only. The
// bootstrap selects a workspace; current database membership remains authority.
func NewDevelopmentOperationsHostHandler(c DevelopmentOperationsHostConfig) (http.Handler, error) {
	address, port, e := net.SplitHostPort(c.Host)
	if e != nil || port == "" || !literalLoopbackPreviewHost(c.Host) || net.ParseIP(address) == nil || !net.ParseIP(address).IsLoopback() || !c.ExplicitDevelopmentLoopback || c.API == nil {
		return nil, errors.New("explicit literal-loopback Studio host required")
	}
	if !literalLoopbackPreviewHost(c.PlayerHost) || !literalLoopbackPreviewHost(c.StudioHost) || c.PlayerHost == c.Host || c.StudioHost == c.Host || c.PlayerHost == c.StudioHost {
		return nil, errors.New("three distinct literal-loopback hosts required")
	}
	_, playerPort, _ := net.SplitHostPort(c.PlayerHost)
	_, studioPort, _ := net.SplitHostPort(c.StudioHost)
	if port == playerPort || port == studioPort || playerPort == studioPort {
		return nil, errors.New("three distinct loopback ports required")
	}
	if _, e = wire.CanonicalHash(c.BootstrapJSON); e != nil {
		return nil, errors.New("invalid Studio bootstrap")
	}
	var value struct {
		Kind         string  `json:"kind"`
		PrincipalID  string  `json:"principalId"`
		SessionEpoch *uint64 `json:"sessionEpoch"`
		AccessToken  string  `json:"accessToken"`
	}
	decoder := json.NewDecoder(strings.NewReader(string(c.BootstrapJSON)))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&value) != nil || value.Kind != "operations" || !bootstrapPrincipal.MatchString(value.PrincipalID) || value.SessionEpoch == nil || *value.SessionEpoch > 9007199254740991 || !strings.HasPrefix(value.AccessToken, "de_local_") || len(value.AccessToken) < 40 || len(value.AccessToken) > 8192 {
		return nil, errors.New("bounded OPERATOR bootstrap required")
	}
	bootstrap, e := json.Marshal(value)
	if e != nil {
		return nil, e
	}
	h, e := newDevelopmentStaticHost(c.Host, c.StudioDirectory, bootstrap, "__DREAMECHO_STUDIO_DEVELOPMENT__", c.API)
	if e != nil {
		return nil, e
	}
	h.retailPurchasesEnabled = c.RetailPurchasesEnabled
	h.communityEnabled = c.CommunityEnabled
	return h, nil
}
