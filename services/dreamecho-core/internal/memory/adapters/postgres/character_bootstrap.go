package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

var _ ports.CharacterBootstrapRepository = (*Repository)(nil)

func (r *Repository) verifiedInitialSources(ctx context.Context, s domain.Scope, actor string, refs []domain.SourceRef, g domain.Governance) ([]domain.SourceRef, error) {
	if len(refs) > 64 {
		return nil, domain.ErrBudget
	}
	result := make([]domain.SourceRef, 0, len(refs))
	seen := map[string]bool{}
	tx, err := platform.Session(ctx)
	if err != nil {
		return nil, err
	}
	for _, expected := range refs {
		if seen[expected.SourceID] || r.validator == nil || r.validator.Validate("#/$defs/SourceRef", mustJSON(expected)) != nil {
			return nil, domain.ErrInvalid
		}
		seen[expected.SourceID] = true
		actual, e := r.readSource(ctx, s, expected.SourceID, g.Revision)
		if e != nil {
			return nil, domain.ErrBlocked
		}
		if actual.SourceRevision != expected.SourceRevision || actual.ContentHash != expected.ContentHash {
			return nil, domain.ErrConflict
		}
		var known bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions WHERE `+whereScope+` AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose='character_response' AND acquisition_kind='INITIAL' AND observation_id IS NOT NULL) AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.character_bootstrap_bindings WHERE `+whereScope+` AND configuration_source_id=$6) AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources WHERE `+whereScope+` AND source_id=$6 AND source_kind='content_playtest_projection')`, args(s, actual.SourceID, actual.SourceRevision, actor)...).Scan(&known)
		if err != nil {
			return nil, storageError(err)
		}
		if !known {
			return nil, domain.ErrBlocked
		}
		allowed, e := r.eligible(ctx, s, actual, domain.CompileCommand{Projection: "private", ObserverID: actor, Purpose: "character_response"})
		if e != nil {
			return nil, e
		}
		if !allowed {
			return nil, domain.ErrBlocked
		}
		result = append(result, actual)
	}
	return result, nil
}

func (r *Repository) InstallCharacterBootstrap(ctx context.Context, s domain.Scope, c domain.ApprovedCharacterBootstrap) (domain.CharacterBootstrapProjection, error) {
	var result domain.CharacterBootstrapProjection
	err := withMemoryObserver(ctx, c.CharacterID, func(ctx context.Context) error {
		if original, e := r.readCharacterBootstrapWithin(ctx, s, c.CharacterID); e == nil {
			result = original
			return nil
		} else if !errors.Is(e, domain.ErrNotFound) {
			return e
		}
		if r.validator == nil || len(c.BehaviorJSON) == 0 || len(c.BehaviorJSON) > 122880 || r.validator.Validate("#/$defs/CharacterBehaviorConfigurationV1", c.BehaviorJSON) != nil {
			return domain.ErrInvalid
		}
		canonical, e := jsoncanonicalizer.Transform(c.BehaviorJSON)
		if e != nil {
			return domain.ErrInvalid
		}
		if _, e = r.LockGovernance(ctx, s); e != nil {
			return e
		}
		ingress, e := r.ReadPlaytestIngress(ctx, s)
		if e != nil {
			return e
		}
		var projection ingressProjection
		if json.Unmarshal(ingress.ProjectionJSON, &projection) != nil || projection.SchemaVersion != "5" || projection.CompilerPolicy != "dreamecho.private_playtest.public_projection.v5" {
			return domain.ErrInvalid
		}
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		var member bool
		if e = tx.QueryRow(ctx, `SELECT dreamecho_memory.v5_cast_contains($1,$2,$3,$4,$5,$6,$7)`, args(s, ingress.Source.SourceID, c.CharacterID)...).Scan(&member); e != nil {
			return storageError(e)
		}
		if !member {
			return domain.ErrBlocked
		}
		g, e := r.LockGovernance(ctx, s)
		if e != nil {
			return e
		}
		knowledge, e := r.verifiedInitialSources(ctx, s, c.CharacterID, c.InitialKnowledgeSources, g)
		if e != nil {
			return e
		}
		sum := sha256.Sum256(canonical)
		bodyHash := "sha256:" + hex.EncodeToString(sum[:])
		sourceID := ingressID("source", ingress.Source.SourceID+":"+c.CharacterID+":behavior")
		if _, e = r.CreateInputSource(ctx, s, domain.InputSource{SourceID: sourceID, Kind: "profile", ObserverID: c.CharacterID, BodyHash: bodyHash, Text: string(canonical)}); e != nil {
			return e
		}
		if e = r.AddDependency(ctx, s, ingress.Source.SourceID, sourceID); e != nil {
			return e
		}
		var expires time.Time
		if e = tx.QueryRow(ctx, `SELECT expires_at FROM dreamecho_memory.content_ingress_origins WHERE `+whereScope+` AND source_id=$6`, args(s, ingress.Source.SourceID)...).Scan(&expires); e != nil {
			return storageError(e)
		}
		for _, permission := range []string{"metadata.read", "generation.use", "private_body.read"} {
			g, e = r.LockGovernance(ctx, s)
			if e != nil {
				return e
			}
			if e = r.GrantSource(ctx, s, domain.SourceGrant{GrantID: ingressID("record", sourceID+":"+permission), SourceID: sourceID, SourceRevision: 1, ObserverID: c.CharacterID, Purpose: "character_response", Permission: permission, ValidUntil: expires, PermissionRevision: g.Revision.PermissionRevision}); e != nil {
				return e
			}
		}
		knowledgeJSON, e := json.Marshal(knowledge)
		if e != nil {
			return domain.ErrInvalid
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.character_bootstrap_bindings(tenant_id,principal_id,region,instance_id,branch_id,observer_id,ingress_source_id,configuration_source_id,source_revision,content_hash,initial_knowledge_sources,expires_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,1,$9,$10,$11)`, args(s, c.CharacterID, ingress.Source.SourceID, sourceID, bodyHash, knowledgeJSON, expires)...)
		if e != nil {
			return storageError(e)
		}
		result, e = r.readCharacterBootstrapWithin(ctx, s, c.CharacterID)
		return e
	})
	return result, err
}

func (r *Repository) ReadCharacterBootstrap(ctx context.Context, s domain.Scope, actor string) (domain.CharacterBootstrapProjection, error) {
	var result domain.CharacterBootstrapProjection
	err := withMemoryObserver(ctx, actor, func(ctx context.Context) error {
		var err error
		result, err = r.readCharacterBootstrapWithin(ctx, s, actor)
		return err
	})
	return result, err
}
func (r *Repository) readCharacterBootstrapWithin(ctx context.Context, s domain.Scope, actor string) (domain.CharacterBootstrapProjection, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.CharacterBootstrapProjection{}, err
	}
	var sourceID, hash string
	var revision uint64
	var rawKnowledge []byte
	var live bool
	err = tx.QueryRow(ctx, `SELECT configuration_source_id,source_revision,content_hash,initial_knowledge_sources,expires_at>clock_timestamp() FROM dreamecho_memory.character_bootstrap_bindings WHERE `+whereScope+` AND observer_id=$6`, args(s, actor)...).Scan(&sourceID, &revision, &hash, &rawKnowledge, &live)
	if err != nil {
		if errors.Is(storageError(err),domain.ErrNotFound){return r.readForkCharacterBootstrap(ctx,s,actor)}
		return domain.CharacterBootstrapProjection{}, storageError(err)
	}
	if !live {
		return domain.CharacterBootstrapProjection{}, domain.ErrBlocked
	}
	var permissions int
	err = tx.QueryRow(ctx, `SELECT count(DISTINCT permission) FROM dreamecho_memory.source_grants WHERE `+whereScope+` AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose='character_response' AND permission IN('metadata.read','generation.use','private_body.read') AND valid_until>clock_timestamp()`, args(s, sourceID, revision, actor)...).Scan(&permissions)
	if err != nil {
		return domain.CharacterBootstrapProjection{}, storageError(err)
	}
	if permissions != 3 {
		return domain.CharacterBootstrapProjection{}, domain.ErrBlocked
	}
	content, err := r.ReadSourceBody(ctx, s, sourceID)
	if err != nil {
		return domain.CharacterBootstrapProjection{}, domain.ErrBlocked
	}
	if content.Kind != "profile" || content.ObserverID != actor || content.Ref.SourceRevision != revision || content.Ref.ContentHash != hash || r.validator == nil || r.validator.Validate("#/$defs/CharacterBehaviorConfigurationV1", []byte(content.Text)) != nil {
		return domain.CharacterBootstrapProjection{}, domain.ErrConflict
	}
	var knowledge []domain.SourceRef
	if json.Unmarshal(rawKnowledge, &knowledge) != nil {
		return domain.CharacterBootstrapProjection{}, domain.ErrConflict
	}
	g, err := r.governance(ctx, s, false)
	if err != nil {
		return domain.CharacterBootstrapProjection{}, err
	}
	knowledge, err = r.verifiedInitialSources(ctx, s, actor, knowledge, g)
	if err != nil {
		return domain.CharacterBootstrapProjection{}, err
	}
	return domain.CharacterBootstrapProjection{CharacterID: actor, Source: content.Ref, BehaviorJSON: bytes.Clone([]byte(content.Text)), InitialKnowledgeSources: knowledge}, nil
}

func bootstrapWire(value domain.CharacterBootstrapProjection) map[string]any {
	return map[string]any{"schemaVersion": "1", "kind": "authored_character_configuration", "characterId": value.CharacterID, "source": value.Source, "behavior": json.RawMessage(value.BehaviorJSON), "initialKnowledgeSources": append([]domain.SourceRef{}, value.InitialKnowledgeSources...)}
}
func addBootstrapSources(refs map[string]domain.SourceRef, value *domain.CharacterBootstrapProjection) error {
	if value == nil {
		return nil
	}
	for _, ref := range append([]domain.SourceRef{value.Source}, value.InitialKnowledgeSources...) {
		if previous, exists := refs[ref.SourceID]; exists && previous != ref {
			return domain.ErrConflict
		}
		refs[ref.SourceID] = ref
	}
	return nil
}
