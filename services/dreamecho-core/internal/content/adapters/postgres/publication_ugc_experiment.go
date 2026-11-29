package postgres

import (
	"context"
	"dreamecho.local/core/internal/content/adapters/publicationhash"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	"encoding/json"
)

var _ ports.ApprovedExperimentStore = (*Store)(nil)

func (st *Store) ReadPublicationForExperiment(ctx context.Context, s domain.Scope, a domain.PublicationUGCActor, author, id, h string) (domain.ApprovedExperimentPublication, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return domain.ApprovedExperimentPublication{}, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_content.read_publication_for_experiment($1,$2,$3,$4,$5,$6,$7,$8,$9)`, args(s, a.SessionEpoch, a.AuthorizationVersion, a.SubjectExpiresAt, author, id, h)...).Scan(&raw)
	if e != nil {
		return domain.ApprovedExperimentPublication{}, publicationUGCError(e)
	}
	var p domain.ApprovedExperimentPublication
	if json.Unmarshal(raw, &p) != nil || p.PublicationID != id || p.AuthorPrincipalID != author || p.PublicationHash != h || p.Binding.Validate(publicationhash.Hasher{}) != nil {
		return p, domain.ErrInvalid
	}
	return p, nil
}
func (st *Store) CreateApprovedExperimentGrant(ctx context.Context, s domain.Scope, c domain.ApprovedExperimentGrantCommand) (domain.ApprovedExperimentAdmitted, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return domain.ApprovedExperimentAdmitted{}, e
	}
	v := map[string]any{"operationId": c.OperationID, "grantId": c.GrantID, "instanceId": c.InstanceID, "branchId": c.BranchID, "authorPrincipalId": c.AuthorPrincipalID, "publicationId": c.PublicationID, "publicationHash": c.PublicationHash, "validForSeconds": c.ValidForSeconds, "sessionEpoch": c.Actor.SessionEpoch, "authorizationVersion": c.Actor.AuthorizationVersion, "subjectExpiresAt": c.Actor.SubjectExpiresAt, "projection": json.RawMessage(c.Compiled.ProjectionJSON), "projectionHash": c.Compiled.ProjectionHash, "contentVersion": c.Compiled.ContentVersion}
	if c.Compiled.CoverageHash != "" {
		v["coverageHash"] = c.Compiled.CoverageHash
		v["requiredCoverage"] = c.Compiled.CoverageJSON
	}
	raw, e := json.Marshal(v)
	if e != nil {
		return domain.ApprovedExperimentAdmitted{}, e
	}
	var value []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_content.create_approved_experiment_grant($1,$2,$3,$4::jsonb)`, args(s, string(raw))...).Scan(&value)
	if e != nil {
		return domain.ApprovedExperimentAdmitted{}, publicationUGCError(e)
	}
	var out domain.ApprovedExperimentAdmitted
	if json.Unmarshal(value, &out) != nil || out.Grant.GrantID != c.GrantID || out.Grant.ViewerPrincipalID != s.PrincipalID || out.Grant.ProjectionHash != c.Compiled.ProjectionHash || out.Grant.ContentVersion != c.Compiled.ContentVersion {
		return out, domain.ErrInvalid
	}
	return out, nil
}
func (st *Store) ReadApprovedExperimentGrant(ctx context.Context, s domain.Scope, i, b, id string) (domain.ApprovedExperimentAdmitted, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return domain.ApprovedExperimentAdmitted{}, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_content.read_approved_experiment_grant($1,$2,$3,$4,$5,$6)`, args(s, i, b, id)...).Scan(&raw)
	if e != nil {
		return domain.ApprovedExperimentAdmitted{}, publicationUGCError(e)
	}
	var out domain.ApprovedExperimentAdmitted
	if json.Unmarshal(raw, &out) != nil || out.Grant.GrantID != id || out.Grant.ViewerPrincipalID != s.PrincipalID || (out.Grant.CompilerPolicy != domain.ApprovedExperimentPolicyV1 && out.Grant.CompilerPolicy != domain.ApprovedExperimentPolicyV2) {
		return out, domain.ErrInvalid
	}
	return out, nil
}
func (st *Store) RunPublicationRehearsalProbe(ctx context.Context, s domain.Scope, c domain.PublicationRehearsalProbeCommand) (json.RawMessage, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return nil, e
	}
	v := map[string]any{"operationId": c.OperationID, "reportId": c.ReportID, "idempotencyKey": c.IdempotencyKey, "requestFingerprint": c.RequestFingerprint, "sessionEpoch": c.Actor.SessionEpoch, "authorizationVersion": c.Actor.AuthorizationVersion, "subjectExpiresAt": c.Actor.SubjectExpiresAt, "request": c.Request}
	raw, e := json.Marshal(v)
	if e != nil {
		return nil, e
	}
	var out []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_content.run_publication_rehearsal_probe($1,$2,$3,$4::jsonb)`, args(s, string(raw))...).Scan(&out)
	return out, publicationUGCError(e)
}
func (st *Store) ReadPublicationRehearsalProbeOriginal(ctx context.Context, s domain.Scope, id, key, fp string) (json.RawMessage, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return nil, e
	}
	var raw []byte
	var actual string
	e = tx.QueryRow(ctx, `SELECT receipt_json,request_fingerprint FROM dreamecho_content.publication_rehearsal_probe_commands WHERE `+ownerWhere+` AND submission_id=$4 AND idempotency_key=$5`, args(s, id, key)...).Scan(&raw, &actual)
	if e != nil {
		return nil, publicationUGCError(e)
	}
	if actual != fp {
		return nil, domain.ErrConflict
	}
	return raw, nil
}
