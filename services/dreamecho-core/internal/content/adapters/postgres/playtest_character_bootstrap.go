package postgres

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	platform "dreamecho.local/core/platform/postgres"
)

var _ ports.PlaytestCharacterBootstrapStore = (*Store)(nil)

func (st *Store) ReadPrivatePlaytestCharacterBootstraps(ctx context.Context, s domain.Scope, id string, b domain.PlaytestViewerBinding) ([]domain.PlaytestCharacterBootstrap, error) {
	grant, e := st.ReadPrivatePlaytestMetadata(ctx, s, id, b)
	if e != nil || grant.Metadata.Version.CompilerPolicy != domain.PlaytestProjectionPolicyV5 {
		return nil, domain.ErrPlaytestUnavailable
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT character_id,behavior_json,behavior_hash FROM dreamecho_content.private_playtest_character_bootstraps WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND grant_id=$4 AND behavior_json IS NOT NULL ORDER BY character_id LIMIT 11`, s.TenantID, b.Pairing.IssuerPrincipalID, s.Region, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.PlaytestCharacterBootstrap{}
	for rows.Next() {
		var entry domain.PlaytestCharacterBootstrap
		var raw, hash string
		if e = rows.Scan(&entry.CharacterID, &raw, &hash); e != nil {
			return nil, e
		}
		if domain.WorldSourceRawHash(raw) != hash {
			return nil, domain.ErrInvalid
		}
		entry.BehaviorJSON = []byte(raw)
		out = append(out, entry)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	return out, nil
}
