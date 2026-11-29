package postgres

import (
	"context"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
)

// The existing execution/funding/dispatch adapter is preserved. Only voice
// reads gain a closed real-origin projection and exact model/profile matching.
type ProviderBuiltinVoiceExecutionStore struct {
	ports.PlayerMediaExecutionStore
	workerID string
}

func NewProviderBuiltinVoiceExecutionStore(base *PlayerMediaExecutionStore) *ProviderBuiltinVoiceExecutionStore {
	return &ProviderBuiltinVoiceExecutionStore{PlayerMediaExecutionStore: base, workerID: base.workerID}
}

var _ ports.PlayerMediaExecutionStore = (*ProviderBuiltinVoiceExecutionStore)(nil)

func (s *ProviderBuiltinVoiceExecutionStore) PendingBuiltinVoiceErasures(ctx context.Context, limit uint32) ([]domain.ProviderBuiltinVoiceErasure, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT tenant_id,principal_id,region,instance_id,branch_id,operation_id FROM dreamecho_operations.pending_provider_builtin_voice_erasure($1,$2)`, s.workerID, limit)
	if e != nil {
		return nil, mediaExecutionError(e)
	}
	defer rows.Close()
	out := []domain.ProviderBuiltinVoiceErasure{}
	for rows.Next() {
		var v domain.ProviderBuiltinVoiceErasure
		if e = rows.Scan(&v.Scope.TenantID, &v.Scope.PrincipalID, &v.Scope.Region, &v.Scope.InstanceID, &v.Scope.BranchID, &v.OperationID); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (*ProviderBuiltinVoiceExecutionStore) CheckBuiltinVoiceErasure(ctx context.Context, scope domain.Scope, operation string) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.require_provider_builtin_voice_erasure($1,$2,$3,$4,$5,$6)`, mediaExecutionArgs(scope, operation)...)
	return mediaExecutionError(e)
}
func (*ProviderBuiltinVoiceExecutionStore) AcknowledgeBuiltinVoiceErasure(ctx context.Context, scope domain.Scope, operation, digest string) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.ack_provider_builtin_voice_erasure($1,$2,$3,$4,$5,$6,$7)`, mediaExecutionArgs(scope, operation, digest)...)
	return mediaExecutionError(e)
}

func (s *ProviderBuiltinVoiceExecutionStore) ReadVoice(ctx context.Context, v domain.Scope, grant, character string) (domain.PlayerMediaVoice, error) {
	var out domain.PlayerMediaVoice
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT voice_grant_id,licensor_principal_id,character_id,provider_voice_key,provider_profile_key,license_id,license_version,provenance_hash,valid_until FROM dreamecho_operations.player_media_voice_record($1,$2,$3,$4,$5,$6) WHERE character_id=$7`, mediaExecutionArgs(v, grant, character)...).Scan(&out.GrantID, &out.OwnerPrincipalID, &out.CharacterID, &out.ProviderVoiceKey, &out.ProviderProfileKey, &out.LicenseID, &out.LicenseVersion, &out.ProvenanceHash, &out.ValidUntil)
	return out, mediaExecutionError(e)
}
func (s *ProviderBuiltinVoiceExecutionStore) ListVoices(ctx context.Context, v domain.Scope, character string) ([]domain.PlayerMediaVoiceOption, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT voice_grant_id,character_id,provenance_hash,valid_until FROM dreamecho_operations.player_media_voice_records($1,$2,$3,$4,$5,$6)`, mediaExecutionArgs(v, character)...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.PlayerMediaVoiceOption{}
	for rows.Next() {
		var value domain.PlayerMediaVoiceOption
		if e = rows.Scan(&value.VoiceGrantID, &value.CharacterID, &value.ProvenanceHash, &value.ValidUntil); e != nil {
			return nil, e
		}
		out = append(out, value)
		if len(out) > 64 {
			return nil, domain.ErrPlayerMediaUnavailable
		}
	}
	return out, rows.Err()
}
func (s *ProviderBuiltinVoiceExecutionStore) CheckPlayerMediaVoiceRegistry(ctx context.Context, v domain.Scope, grant string, a domain.PlayerMediaRegistry) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.require_player_media_voice_registry($1,$2,$3,$4,$5,$6,$7,$8)`, mediaExecutionArgs(v, grant, a.AuthorizationID, a.Revision)...)
	return mediaExecutionError(e)
}
