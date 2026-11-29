package postgres

import (
	"context"
	"crypto/sha256"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/hex"
	"fmt"
	"time"
)

// AttachedPrimaryWitness is explicitly a development witness for one newly
// created disposable database attachment. It proves no HA or backup continuity.
// A restart, database replacement, replica or changed generation fails closed.
type AttachedPrimaryWitness struct {
	attachment domain.Attachment
	hash       string
	generation uint64
}

func NewAttachedPrimaryWitness(a domain.Attachment, generation uint64, developmentDisposableFixture bool) (*AttachedPrimaryWitness, error) {
	if !developmentDisposableFixture || a.DatabaseName == "" || a.DatabaseOID == 0 || a.PostmasterStartedAt.IsZero() || a.InRecovery || generation == 0 {
		return nil, domain.ErrAuthority
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("development-attached-primary:%s:%d:%s:%d", a.DatabaseName, a.DatabaseOID, a.PostmasterStartedAt.UTC().Format(time.RFC3339Nano), generation)))
	return &AttachedPrimaryWitness{attachment: a, hash: "sha256:" + hex.EncodeToString(sum[:]), generation: generation}, nil
}
func (w *AttachedPrimaryWitness) EvidenceHash() string {
	if w == nil {
		return ""
	}
	return w.hash
}
func (w *AttachedPrimaryWitness) Verify(_ context.Context, _ domain.Scope, a domain.Authority) (domain.AuthorityEvidence, error) {
	if w == nil || a.Generation != w.generation || a.Attachment.DatabaseName != w.attachment.DatabaseName || a.Attachment.DatabaseOID != w.attachment.DatabaseOID || !a.Attachment.PostmasterStartedAt.Equal(w.attachment.PostmasterStartedAt) || a.Attachment.InRecovery || !a.Ready || !a.OldWriterFenced || a.ContinuityClass != "SAME_AUTHORITY_CONTINUOUS" || a.ProofHash != w.hash || a.HistoryScopeHash != w.hash || a.DispatchBudgetScopeHash != w.hash || a.DatabaseIdentity != fmt.Sprint(w.attachment.DatabaseOID) || a.WriterIdentity != w.attachment.PostmasterStartedAt.UTC().Format(time.RFC3339Nano) || !a.ProofExpiresAt.After(time.Now()) {
		return domain.AuthorityEvidence{}, domain.ErrAuthority
	}
	return domain.AuthorityEvidence{Generation: a.Generation, EvidenceHash: w.hash, HistoryVerified: true}, nil
}

// InitializeDevelopmentAuthority may only initialize an absent gate while the
// fixture is new. It never upgrades restored/unproven rows to ready.
func (w *AttachedPrimaryWitness) InitializeDevelopmentAuthority(ctx context.Context, s domain.Scope, expires time.Time) error {
	if w == nil || !expires.After(time.Now()) {
		return domain.ErrAuthority
	}
	a, e := PrimaryAttachment(ctx)
	if e != nil {
		return e
	}
	if a.DatabaseName != w.attachment.DatabaseName || a.DatabaseOID != w.attachment.DatabaseOID || !a.PostmasterStartedAt.Equal(w.attachment.PostmasterStartedAt) || a.InRecovery {
		return domain.ErrAuthority
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.authority_continuity(tenant_id,principal_id,region,generation,cluster_identity,database_identity,writer_identity,continuity_class,proof_hash,proof_expires_at,history_scope_hash,dispatch_budget_scope_hash,old_writer_fenced,ready) VALUES($1,$2,$3,$4,'development-attached-primary',$5,$6,'SAME_AUTHORITY_CONTINUOUS',$7,$8,$7,$7,true,true)`, s.TenantID, s.PrincipalID, s.Region, w.generation, fmt.Sprint(a.DatabaseOID), a.PostmasterStartedAt.UTC().Format(time.RFC3339Nano), w.hash, expires)
	return e
}
