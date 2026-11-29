package main

import (
	"dreamecho.local/core/internal/community/adapters/definition"
	communityDB "dreamecho.local/core/internal/community/adapters/postgres"
	community "dreamecho.local/core/internal/community/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	core "dreamecho.local/core/internal/operations/application/facade"
	transport "dreamecho.local/core/internal/operations/transport/http"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"
)

var errCommunityConfiguration = errors.New("complete independent community cursor configuration required")

type communityConfiguration struct {
	Enabled     bool
	CursorKeyID string
	CursorKey   []byte
}

func loadCommunityConfiguration(get func(string) string) (communityConfiguration, error) {
	var c communityConfiguration
	if get == nil {
		return c, errCommunityConfiguration
	}
	flag, keyID, encoded := get("DREAMECHO_COMMUNITY_ENABLED"), get("DREAMECHO_COMMUNITY_CURSOR_KEY_ID"), get("DREAMECHO_COMMUNITY_CURSOR_KEY")
	if flag == "" {
		if keyID != "" || encoded != "" {
			return c, errCommunityConfiguration
		}
		return c, nil
	}
	if flag != "1" || strings.TrimSpace(encoded) != encoded {
		return c, errCommunityConfiguration
	}
	key, e := base64.StdEncoding.Strict().DecodeString(encoded)
	if e != nil {
		return c, errCommunityConfiguration
	}
	if _, e = definition.NewCursorCodec(keyID, key, time.Now); e != nil {
		return c, errCommunityConfiguration
	}
	return communityConfiguration{true, keyID, key}, nil
}
func newCommunityInstallation(c communityConfiguration, m *platform.Manager, app *core.PublicCore, ids *identity.Service, admission *transport.AdmissionBudget) (http.Handler, error) {
	if !c.Enabled {
		return transport.NewCommunityHandler(transport.CommunityHandlerConfig{})
	}
	if m == nil || app == nil || ids == nil || admission == nil {
		return nil, errCommunityConfiguration
	}
	codec, e := definition.NewCursorCodec(c.CursorKeyID, c.CursorKey, time.Now)
	if e != nil {
		return nil, e
	}
	service, e := community.NewService(community.Config{Enabled: true, UnitOfWork: communityDB.NewUnitOfWork(m), Store: communityDB.NewStore(), Cursors: codec, Authority: app.CommunityAuthority})
	if e != nil {
		return nil, e
	}
	return transport.NewCommunityHandler(transport.CommunityHandlerConfig{Enabled: true, Admission: admission, Authorizer: composition.NewSessionAuthorizer(m, ids, time.Now), Service: service})
}
