//go:build integration

package postgres_test

import (
	definition "dreamecho.local/core/internal/content/adapters/definition"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	"dreamecho.local/core/internal/content/adapters/publicationhash"
	content "dreamecho.local/core/internal/content/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"encoding/json"
	"testing"
)

func TestPublicationUGCTransportKeepsActualAuthorAndReviewerRolesSeparate(t *testing.T) {
	h, _, _ := realContentHTTPConfigured(t, "publication_ugc_roles", func(c *core.PublicCoreConfig) {
		v := loadHTTPValidator(t)
		characters := content.NewCharacterService(contentDB.NewStore(), definition.NewDecoder(v), nil)
		c.Characters = characters
		c.PublicationUGC = content.NewPublicationUGCService(contentDB.NewStore(), c.Content, characters, definition.NewDecoder(v), publicationhash.Hasher{})
	})
	if r := h.call("GET", "/api/dreamecho/v1/author-creator-workspace-access", "", ""); r.Code != 200 {
		t.Fatalf("actual AUTHOR access route failed: %d %s", r.Code, r.Body.String())
	}
	for _, path := range []string{"/api/dreamecho/v1/creator-workspace-access", "/api/dreamecho/v1/reviewer-creator-workspace-access"} {
		r := h.call("GET", path, "", "")
		if r.Code != 401 && r.Code != 403 {
			t.Fatalf("AUTHOR silently became PLAYER/OPERATOR on %s: %d %s", path, r.Code, r.Body.String())
		}
	}
	q, _ := json.Marshal(map[string]any{"authorPrincipalId": h.id("principal", "different_author"), "submissionId": h.id("submission", "other")})
	if r := h.call("POST", "/api/dreamecho/v1/publication-ugc-submission-queries", string(q), ""); r.Code != 403 {
		t.Fatalf("owner-only route selected a foreign reviewer namespace: %d %s", r.Code, r.Body.String())
	}
	if r := h.call("POST", "/api/dreamecho/v1/publication-ugc-review-submission-queries", string(q), ""); r.Code != 401 && r.Code != 403 {
		t.Fatalf("AUTHOR read an independent review path: %d %s", r.Code, r.Body.String())
	}
	original, _ := json.Marshal(map[string]any{"operationType": "publication_ugc.review", "targetId": h.scope.PrincipalID + ":" + h.id("submission", "other"), "idempotencyKey": "publication_review_original_wrong_role_01", "requestFingerprint": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"})
	if r := h.call("POST", "/api/dreamecho/v1/publication-ugc-command-read-queries", string(original), ""); r.Code != 403 {
		t.Fatalf("AUTHOR original endpoint accepted reviewer operation: %d %s", r.Code, r.Body.String())
	}
}
