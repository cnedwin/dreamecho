//go:build integration

package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	contentpg "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

func generationAuthor(aTenant, aPrincipal, region string) content.GenerationSourceActor {
	return content.GenerationSourceActor{Scope: content.Scope{TenantID: aTenant, PrincipalID: aPrincipal, Region: region}, Purpose: "author_result_read", SessionEpoch: 1, AuthorizationVersion: 1, SubjectExpiresAt: time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano)}
}

func TestPerformanceOperationStorageSourceReadAndGovernanceNeverSeed(t *testing.T) {
	f, a := quoteAuthorFixture(t)
	s := contentpg.NewGenerationStore()
	actor := generationAuthor(a.TenantID, a.PrincipalID, a.Region)
	quoteCommit(t, f, a, func(ctx context.Context) error {
		g, e := s.LockGenerationGovernance(ctx, actor, content.GenerationReadLock)
		if e != nil {
			return e
		}
		if g.Revision != 0 || g.OwnerScopeHash == "" {
			t.Fatal("actual installed empty governance was not virtual0")
		}
		_, e = s.ReadGenerationSource(ctx, actor, content.GenerationSourceReference{OwnerScopeHash: g.OwnerScopeHash, SourceID: performanceTestID(t, "gensource"), SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64)})
		if !errors.Is(e, content.ErrGenerationSourceNotFound) {
			t.Fatalf("missing real source was fabricated: %v", e)
		}
		return nil
	})
	var governance, sources, profile int
	if e := f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_content.generation_governance WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_content.generation_sources WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_memory.account_sources WHERE tenant_id=$1)`, a.TenantID).Scan(&governance, &sources, &profile); e != nil || governance+sources+profile != 0 {
		t.Fatalf("read seeded generation/profile state: %d/%d/%d %v", governance, sources, profile, e)
	}
}

func TestPerformanceOperationStorageSourceRequiresActualAuthorOrAssignedWorker(t *testing.T) {
	f, a := quoteAuthorFixture(t)
	s := contentpg.NewGenerationStore()
	for _, kind := range []string{"wrong-role", "expired-subject", "wrong-auth-version", "forged-worker"} {
		t.Run(kind, func(t *testing.T) {
			actor := generationAuthor(a.TenantID, a.PrincipalID, a.Region)
			scope := a
			switch kind {
			case "wrong-role":
				actor.Scope.PrincipalID, scope.PrincipalID = f.player.PrincipalID, f.player.PrincipalID
			case "expired-subject":
				actor.SubjectExpiresAt = time.Now().UTC().Add(-time.Second).Format(time.RFC3339Nano)
			case "wrong-auth-version":
				actor.AuthorizationVersion = 2
			case "forged-worker":
				actor.Purpose, actor.SessionEpoch, actor.AuthorizationVersion, actor.SubjectExpiresAt = "worker_input", 0, 0, ""
				actor.Worker = &content.GenerationWorkerWitness{OperationID: performanceTestID(t, "perfop"), WorkerID: performanceTestID(t, "worker"), AssignmentID: performanceTestID(t, "assignment"), WriterID: performanceTestID(t, "writer"), ServiceLogin: f.core.Config().ConnConfig.User, Fence: 1, ControlVersion: 1, AuthorityGeneration: 1, AuthorityEvidenceHash: "sha256:" + strings.Repeat("a", 64)}
			}
			k, e := quoteWithin(f, scope, func(ctx context.Context) error {
				_, e := s.LockGenerationGovernance(ctx, actor, content.GenerationReadLock)
				return e
			})
			var pe *pgconn.PgError
			if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "42501" {
				t.Fatalf("source actor failed to enforce actual authority: %s %v", k, e)
			}
		})
	}
}

func TestPerformanceOperationStorageInputCanPrepareInUOWButCannotCommitWithoutAdmission(t *testing.T) {
	f, a := quoteAuthorFixture(t)
	s := contentpg.NewGenerationStore()
	actor := generationAuthor(a.TenantID, a.PrincipalID, a.Region)
	actor.Purpose = "input_intake"
	body := performanceTestCanonical(t, map[string]any{"kind": "author_instruction", "instruction": "explicit storage fixture", "referenceSources": []any{}})
	deps := []content.GenerationDependencyReference{}
	w := content.GenerationSourceWrite{SourceID: performanceTestID(t, "gensource"), OperationID: performanceTestID(t, "perfop"), Kind: content.GenerationInput, CanonicalBody: body, ContentHash: performanceRawHash(body), CanonicalBytes: uint64(len(body)), Dependencies: deps, DependencyManifestHash: performanceRawHash(performanceTestCanonical(t, deps)), ExpectedGovernanceEpoch: 0}
	prepared := false
	k, e := quoteWithin(f, a, func(ctx context.Context) error {
		row, e := s.WriteGenerationSource(ctx, actor, w)
		if e != nil {
			return e
		}
		prepared = row.Metadata.Reference.SourceID == w.SourceID && string(row.CanonicalBody) == string(body)
		return nil
	})
	var pe *pgconn.PgError
	if !prepared || k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "23503" && pe.Code != "23514" {
		t.Fatalf("governed input must prepare in shared UOW but never orphan commit: prepared%v %s %v", prepared, k, e)
	}
	var sources, governance, profile int
	if e := f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_content.generation_sources WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_content.generation_governance WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_memory.account_sources WHERE tenant_id=$1)`, a.TenantID).Scan(&sources, &governance, &profile); e != nil || sources+governance+profile != 0 {
		t.Fatalf("orphan input rollback left state/profile: %d/%d/%d %v", sources, governance, profile, e)
	}
}
