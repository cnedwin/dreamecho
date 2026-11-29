package composition

import (
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
)

type DevelopmentStudioHostConfig struct {
	ExplicitDevelopmentLoopback bool
	Host, StudioDirectory       string
	PlayerHost                  string
	PrivatePlaytestEnabled      bool
	// Display-only development marker. It never grants a Core capability.
	AuthorSyntheticEnabled bool
	BootstrapJSON          []byte
	API                    http.Handler
}

// NewDevelopmentStudioHostHandler admits the AUTHOR bootstrap shape only. The
// bootstrap selects a workspace; current database membership remains authority.
func NewDevelopmentStudioHostHandler(c DevelopmentStudioHostConfig) (http.Handler, error) {
	address, port, e := net.SplitHostPort(c.Host)
	if e != nil || port == "" || net.ParseIP(address) == nil || !net.ParseIP(address).IsLoopback() || !c.ExplicitDevelopmentLoopback || c.API == nil {
		return nil, errors.New("explicit literal-loopback Studio host required")
	}
	if !literalLoopbackPreviewHost(c.PlayerHost) || c.PlayerHost == c.Host {
		return nil, errors.New("distinct literal-loopback Player preview target required")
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
	if decoder.Decode(&value) != nil || value.Kind != "authoring" || !bootstrapPrincipal.MatchString(value.PrincipalID) || value.SessionEpoch == nil || *value.SessionEpoch > 9007199254740991 || !strings.HasPrefix(value.AccessToken, "de_local_") || len(value.AccessToken) < 40 || len(value.AccessToken) > 8192 {
		return nil, errors.New("bounded AUTHOR bootstrap required")
	}
	bootstrap, e := json.Marshal(value)
	if e != nil {
		return nil, e
	}
	h, e := newDevelopmentStaticHost(c.Host, c.StudioDirectory, bootstrap, "__DREAMECHO_STUDIO_DEVELOPMENT__", c.API)
	if e != nil {
		return nil, e
	}
	h.previewDestination = (&url.URL{Scheme: "http", Host: c.PlayerHost, Path: developmentPublicPreviewPath}).String()
	h.studioEntry = true
	h.authorSyntheticEnabled = c.AuthorSyntheticEnabled
	h.privatePlaytestEnabled = c.PrivatePlaytestEnabled
	h.privatePlaytestDestination = c.PlayerHost
	return h, nil
}
