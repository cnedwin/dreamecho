package postgres

import (
	"context"
	"encoding/json"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
	platform "dreamecho.local/core/platform/postgres"
)

type ProviderBuiltinVoiceRepository struct{}

func NewProviderBuiltinVoiceRepository() *ProviderBuiltinVoiceRepository {
	return &ProviderBuiltinVoiceRepository{}
}

var _ ports.ProviderBuiltinVoiceRepository = (*ProviderBuiltinVoiceRepository)(nil)

func (*ProviderBuiltinVoiceRepository) BuiltinVoicePhysicalStatus(ctx context.Context, a domain.ProviderBuiltinVoiceActor, owner, id string) (domain.ProviderBuiltinVoicePhysicalStatus, error) {
	var out domain.ProviderBuiltinVoicePhysicalStatus
	e := builtinCall(ctx, a, `SELECT dreamecho_asset.provider_builtin_physical_status($1,$2,$3,$4,$5,$6::jsonb)`, &out, owner, id, builtinActor(a))
	return out, e
}

func (*ProviderBuiltinVoiceRepository) RegisterBuiltinReviewer(ctx context.Context, a domain.ProviderBuiltinVoiceActor, q domain.ProviderBuiltinVoiceReviewerRegistration, fp string) (domain.ProviderBuiltinVoiceReviewerReceipt, error) {
	var out domain.ProviderBuiltinVoiceReviewerReceipt
	e := builtinCall(ctx, a, `SELECT dreamecho_asset.register_provider_builtin_reviewer($1,$2,$3,$4::jsonb,$5::jsonb,$6)`, &out, string(raw(q)), builtinActor(a), fp)
	return out, e
}
func (*ProviderBuiltinVoiceRepository) InspectBuiltinReviewer(ctx context.Context, a domain.ProviderBuiltinVoiceActor, q domain.ProviderBuiltinVoiceCommandQuery) (domain.ProviderBuiltinVoiceReviewerReceipt, error) {
	var out domain.ProviderBuiltinVoiceReviewerReceipt
	e := builtinCall(ctx, a, `SELECT dreamecho_asset.inspect_provider_builtin_reviewer($1,$2,$3,$4::jsonb,$5::jsonb)`, &out, string(raw(q)), builtinActor(a))
	return out, e
}
func (*ProviderBuiltinVoiceRepository) ListBuiltinReviewers(ctx context.Context, a domain.ProviderBuiltinVoiceActor) ([]domain.ProviderBuiltinVoiceReviewer, error) {
	out := []domain.ProviderBuiltinVoiceReviewer{}
	e := builtinCall(ctx, a, `SELECT dreamecho_asset.list_provider_builtin_reviewers($1,$2,$3,$4::jsonb)`, &out, builtinActor(a))
	return out, e
}
func builtinActor(a domain.ProviderBuiltinVoiceActor) string {
	return string(raw(map[string]any{"role": a.Role, "sessionEpoch": a.SessionEpoch, "authorizationVersion": a.AuthorizationVersion, "subjectExpiresAt": a.SubjectExpiresAt.UTC()}))
}
func builtinCall(ctx context.Context, a domain.ProviderBuiltinVoiceActor, sql string, output any, extra ...any) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var data []byte
	e = tx.QueryRow(ctx, sql, args(a.Scope, extra...)...).Scan(&data)
	if e != nil {
		return storage(e)
	}
	if json.Unmarshal(data, output) != nil {
		return domain.ErrConflict
	}
	return nil
}
func builtinWitnessCurrent(ctx context.Context, a domain.ProviderBuiltinVoiceActor, w domain.ProviderBuiltinVoiceCueWitness) error {
	if w.Scope.TenantID != a.Scope.TenantID || w.Scope.PrincipalID != a.Scope.PrincipalID || w.Scope.Region != a.Scope.Region || !domain.ValidateBuiltinVoiceCue(w.Source) {
		return domain.ErrInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var valid bool
	// Deliberately checked under Core's actual viewer/World RLS, before entering
	// the narrow metadata publisher. No definer bypass of Memory is introduced.
	e = tx.QueryRow(ctx, `SELECT dreamecho_operations.context_matches($1,$2,$3)AND dreamecho_operations.object_matches($4,$5)AND $6::timestamptz>clock_timestamp()AND dreamecho_content.player_media_world_delivery_current($1,$2,$3,$7::jsonb)`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, w.Scope.InstanceID, w.Scope.BranchID, w.ValidUntil, string(w.WorldDelivery)).Scan(&valid)
	if e != nil {
		return storage(e)
	}
	if !valid {
		return domain.ErrRevoked
	}
	return nil
}
func (*ProviderBuiltinVoiceRepository) SubmitBuiltinVoice(ctx context.Context, a domain.ProviderBuiltinVoiceActor, q domain.ProviderBuiltinVoiceSubmission, fp string) (domain.ProviderBuiltinVoiceCommand, error) {
	var out domain.ProviderBuiltinVoiceCommand
	e := builtinCall(ctx, a, `SELECT dreamecho_asset.submit_provider_builtin_voice($1,$2,$3,$4::jsonb,$5::jsonb,$6)`, &out, string(raw(q)), builtinActor(a), fp)
	return out, e
}
func (*ProviderBuiltinVoiceRepository) ListBuiltinSubmissions(ctx context.Context, a domain.ProviderBuiltinVoiceActor, queue bool) ([]domain.ProviderBuiltinVoiceSubmissionSummary, error) {
	out := []domain.ProviderBuiltinVoiceSubmissionSummary{}
	e := builtinCall(ctx, a, `SELECT dreamecho_asset.list_provider_builtin_submissions($1,$2,$3,$4,$5::jsonb)`, &out, queue, builtinActor(a))
	return out, e
}
func (*ProviderBuiltinVoiceRepository) ReadBuiltinReview(ctx context.Context, a domain.ProviderBuiltinVoiceActor, owner, id string) (domain.ProviderBuiltinVoiceReviewRecord, error) {
	var out domain.ProviderBuiltinVoiceReviewRecord
	e := builtinCall(ctx, a, `SELECT dreamecho_asset.read_provider_builtin_review($1,$2,$3,$4,$5,$6::jsonb)`, &out, owner, id, builtinActor(a))
	return out, e
}
func (*ProviderBuiltinVoiceRepository) ListBuiltinReviewBackends(ctx context.Context, a domain.ProviderBuiltinVoiceActor) ([]domain.ProviderBuiltinVoiceReviewBackend, error) {
	out := []domain.ProviderBuiltinVoiceReviewBackend{}
	e := builtinCall(ctx, a, `SELECT dreamecho_asset.list_provider_builtin_review_backends($1,$2,$3,$4::jsonb)`, &out, builtinActor(a))
	return out, e
}
func (*ProviderBuiltinVoiceRepository) ReviewBuiltinVoice(ctx context.Context, a domain.ProviderBuiltinVoiceActor, q domain.ProviderBuiltinVoiceReview, fp string) (domain.ProviderBuiltinVoiceCommand, error) {
	var out domain.ProviderBuiltinVoiceCommand
	e := builtinCall(ctx, a, `SELECT dreamecho_asset.review_provider_builtin_voice($1,$2,$3,$4::jsonb,$5::jsonb,$6)`, &out, string(raw(q)), builtinActor(a), fp)
	return out, e
}
func (*ProviderBuiltinVoiceRepository) ChangeBuiltinVoice(ctx context.Context, a domain.ProviderBuiltinVoiceActor, q domain.ProviderBuiltinVoiceLifecycle, fp string) (domain.ProviderBuiltinVoiceCommand, error) {
	var out domain.ProviderBuiltinVoiceCommand
	e := builtinCall(ctx, a, `SELECT dreamecho_asset.change_provider_builtin_voice($1,$2,$3,$4::jsonb,$5::jsonb,$6)`, &out, string(raw(q)), builtinActor(a), fp)
	return out, e
}
func (*ProviderBuiltinVoiceRepository) InspectBuiltinVoiceCommand(ctx context.Context, a domain.ProviderBuiltinVoiceActor, q domain.ProviderBuiltinVoiceCommandQuery) (domain.ProviderBuiltinVoiceCommand, error) {
	var out domain.ProviderBuiltinVoiceCommand
	e := builtinCall(ctx, a, `SELECT dreamecho_asset.inspect_provider_builtin_voice($1,$2,$3,$4::jsonb,$5::jsonb)`, &out, string(raw(q)), builtinActor(a))
	return out, e
}
func (*ProviderBuiltinVoiceRepository) ListBuiltinCatalog(ctx context.Context, a domain.ProviderBuiltinVoiceActor, w domain.ProviderBuiltinVoiceCueWitness) ([]domain.ProviderBuiltinVoiceCatalogOption, error) {
	if e := builtinWitnessCurrent(ctx, a, w); e != nil {
		return nil, e
	}
	out := []domain.ProviderBuiltinVoiceCatalogOption{}
	e := builtinCall(ctx, a, `SELECT dreamecho_asset.list_provider_builtin_catalog($1,$2,$3,$4::jsonb,$5::jsonb)`, &out, string(raw(w)), builtinActor(a))
	return out, e
}
func (*ProviderBuiltinVoiceRepository) BindBuiltinVoice(ctx context.Context, a domain.ProviderBuiltinVoiceActor, w domain.ProviderBuiltinVoiceCueWitness, q domain.ProviderBuiltinVoiceSelection, fp, grant string) (domain.ProviderBuiltinVoiceBinding, error) {
	if e := builtinWitnessCurrent(ctx, a, w); e != nil {
		return domain.ProviderBuiltinVoiceBinding{}, e
	}
	var out domain.ProviderBuiltinVoiceBinding
	e := builtinCall(ctx, a, `SELECT dreamecho_asset.bind_provider_builtin_voice($1,$2,$3,$4::jsonb,$5::jsonb,$6::jsonb,$7,$8)`, &out, string(raw(w)), string(raw(q)), builtinActor(a), fp, grant)
	return out, e
}
func (*ProviderBuiltinVoiceRepository) InspectBuiltinBinding(ctx context.Context, a domain.ProviderBuiltinVoiceActor, q domain.ProviderBuiltinVoiceCommandQuery) (domain.ProviderBuiltinVoiceBinding, error) {
	var out domain.ProviderBuiltinVoiceBinding
	e := builtinCall(ctx, a, `SELECT dreamecho_asset.inspect_provider_builtin_binding($1,$2,$3,$4::jsonb,$5::jsonb)`, &out, string(raw(q)), builtinActor(a))
	return out, e
}
