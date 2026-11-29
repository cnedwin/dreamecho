//go:build integration

package postgres_test

import (
	"context"
	"crypto/rand"
	definition "dreamecho.local/core/internal/content/adapters/definition"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	"dreamecho.local/core/internal/content/adapters/publicationhash"
	content "dreamecho.local/core/internal/content/application/facade"
	contentDomain "dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/identity/adapters/development"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	presentation "dreamecho.local/core/internal/operations/adapters/presentation"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"strings"
	"testing"
	"time"
)

// newMobileJourneyFixture installs only synthetic identity and policy authority.
// It creates no authored assets, World, reports, reviews, or turns.
func newMobileJourneyFixture(t *testing.T) (*privatePlaytestHTTPFixture, *httpFixture) {
	return newMobileJourneyFixtureWithTextPolicy(t, textFixtureApproval{})
}

func newMobileJourneyFixtureWithTextPolicy(t *testing.T, policy presentation.TextPolicy) (*privatePlaytestHTTPFixture, *httpFixture) {
	t.Helper()
	cursorKey := make([]byte, 32)
	if _, err := rand.Read(cursorKey); err != nil {
		t.Fatal(err)
	}
	characterCursor, err := definition.NewCharacterCursorCodec(cursorKey, 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	draftCursor, err := definition.NewDraftCatalogCursorCodec(cursorKey, 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	f := newPrivatePlaytestHTTPWithPublicConfig(t, func(c *core.Config) {
		c.CommittedExperienceCaptureEnabled = true
		c.PresentationCompiler = presentation.NewCompiler(loadHTTPValidator(t), presentation.Config{DevelopmentFixture: true, ContentVersion: digest("forbidden-global-starter-version"), TextPolicy: policy})
	}, func(c *core.PublicCoreConfig) {
		chars := content.NewCharacterService(contentDB.NewStore(), definition.NewDecoder(loadHTTPValidator(t)), characterCursor)
		c.Characters = chars
		c.DraftCatalog = content.NewDraftCatalogService(contentDB.NewStore(), draftCursor)
		c.PublicationUGC = content.NewPublicationUGCService(contentDB.NewStore(), c.Content, chars, definition.NewDecoder(loadHTTPValidator(t)), publicationhash.Hasher{})
		configurePlayerRetailTurnHTTP(t, c)
	})
	reviewerID := f.author.id("principal", "approved-reviewer")
	reviewerScope := core.Scope{TenantID: f.author.scope.TenantID, PrincipalID: reviewerID, Region: f.author.scope.Region}
	witness, ok := f.author.fixture.config.Authority.(*adapter.AttachedPrimaryWitness)
	if !ok {
		t.Fatal("actual attached witness required")
	}
	_, err = f.author.fixture.config.UnitOfWork.Within(context.Background(), reviewerScope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		for _, q := range []string{`INSERT INTO dreamecho_identity.principals VALUES($1,$2,$3)`, `INSERT INTO dreamecho_identity.session_controls VALUES($1,$2,$3,31,1,true)`} {
			if _, e := tx.Exec(ctx, q, f.author.scope.TenantID, reviewerID, f.author.scope.Region); e != nil {
				return e
			}
		}
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships VALUES($1,$2,$3,$4,'OPERATOR',1,clock_timestamp()+interval '1 hour')`, f.author.scope.TenantID, reviewerID, f.author.scope.Region, f.author.id("membership", "approved-reviewer"))
		if e != nil {
			return e
		}
		return witness.InitializeDevelopmentAuthority(ctx, reviewerScope, time.Now().Add(time.Hour))
	})
	if err != nil {
		t.Fatal("provision independently scoped reviewer", err)
	}
	mobileJourneyInstallPublicationPolicy(t, f, reviewerID)
	issuer, err := development.NewIssuer([]byte(strings.Repeat("h", 32)), true, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, err := issuer.Issue(identityDomain.Session{TenantID: f.author.scope.TenantID, PrincipalID: reviewerID, Region: f.author.scope.Region, SessionEpoch: 31, AuthorizationVersion: 1, Roles: []identityDomain.Role{identityDomain.Operator}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	reviewer := *f.author
	reviewer.token = token
	return f, &reviewer
}

// mobileJourneyInstallPublicationPolicy installs authority only and returns its policy hash.
func mobileJourneyInstallPublicationPolicy(t *testing.T, f *privatePlaytestHTTPFixture, reviewerID string) string {
	t.Helper()
	// Test-admin configuration creates policy authority only, never reports or evidence.
	tx, err := f.author.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(context.Background(), `SET LOCAL ROLE dreamecho_migration_owner`); err != nil {
		t.Fatal(err)
	}
	reader := contentDomain.PublicationUGCInstalledReaderHash(publicationhash.Hasher{})
	route := contentDomain.PublicationUGCInstalledRouteHash(publicationhash.Hasher{})
	var policy string
	err = tx.QueryRow(context.Background(), `INSERT INTO dreamecho_content.publication_ugc_policies(tenant_id,region,policy_hash,policy_revision,reader_hash,route_hash,required_checks,valid_until,enabled) SELECT $1,$2,dreamecho_content.playtest_digest(jsonb_build_object('kind','dreamecho.publication_ugc.policy.v1','revision',1,'readerHash',$3::text,'routeHash',$4::text,'requiredChecks',to_jsonb(ARRAY['schema','public_projection','source_rights','asset_rights','dependency_closure','reader_compatibility','route_binding','behavior_rehearsal']::text[]),'use','catalog_preview_only')),1,$3,$4,ARRAY['schema','public_projection','source_rights','asset_rights','dependency_closure','reader_compatibility','route_binding','behavior_rehearsal']::text[],clock_timestamp()+interval '1 hour',true RETURNING policy_hash`, f.author.scope.TenantID, f.author.scope.Region, reader, route).Scan(&policy)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(context.Background(), `INSERT INTO dreamecho_content.publication_ugc_reviewer_authorizations(tenant_id,principal_id,region,authorization_id,reviewer_principal_id,policy_hash,valid_until) VALUES($1,$2,$3,$4,$5,$6,clock_timestamp()+interval '1 hour')`, f.author.scope.TenantID, f.author.scope.PrincipalID, f.author.scope.Region, f.author.id("authorization", "approved-reviewer"), reviewerID, policy)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(context.Background(), `INSERT INTO dreamecho_content.publication_ugc_validator_authorizations(tenant_id,region,authorization_id,execution_login,execution_identity,policy_hash,valid_until) VALUES($1,$2,$3,$4,'dreamecho.core_committed_rehearsal.v2',$5,clock_timestamp()+interval '1 hour')`, f.author.scope.TenantID, f.author.scope.Region, f.author.id("authorization", "approved-rehearsal"), f.author.login, policy)
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	return policy
}
