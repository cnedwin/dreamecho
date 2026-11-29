package definition_test

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"dreamecho.local/core/internal/content/adapters/definition"
	"dreamecho.local/core/internal/content/domain"
)

func TestDraftCatalogCursorBindsOrdinalScopeAndDistinctPurpose(t *testing.T) {
	key := bytes.Repeat([]byte{3}, 32)
	c, e := definition.NewDraftCatalogCursorCodec(key, time.Minute)
	if e != nil {
		t.Fatal(e)
	}
	s := domain.Scope{TenantID: "de_tenant_11111111111111111111111111", PrincipalID: "de_principal_11111111111111111111111111", Region: "catalog-test"}
	q := domain.DraftListQuery{Limit: 2}
	p := domain.DraftCatalogPosition{Watermark: 10, LastOrdinal: 2, LastPackageID: "de_package_11111111111111111111111111"}
	token, e := c.Encode(s, q, p)
	if e != nil {
		t.Fatal("valid private catalog continuation could not encode", e)
	}
	got, e := c.Decode(s, q, token)
	if e != nil || got != p {
		t.Fatal("exact catalog continuation changed", got, e)
	}
	q.Limit = 3
	if _, e = c.Decode(s, q, token); !errors.Is(e, domain.ErrDraftCatalogCursor) {
		t.Fatal("limit changed beneath cursor", e)
	}
	q.Limit = 2
	other := s
	other.Region = "other-region"
	if _, e = c.Decode(other, q, token); !errors.Is(e, domain.ErrDraftCatalogCursor) {
		t.Fatal("catalog scope changed beneath cursor", e)
	}
	role, _ := definition.NewCharacterCursorCodec(key, time.Minute)
	if _, e = role.Decode(s, domain.CharacterListQuery{Status: "active", Limit: 2}, token); !errors.Is(e, domain.ErrCharacterCursor) {
		t.Fatal("role cursor borrowed catalog purpose", e)
	}
}
