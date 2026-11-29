package postgres

import (
	"bytes"
	"context"
	"dreamecho.local/core/internal/world/application/facade"
	"dreamecho.local/core/internal/world/domain"
	"dreamecho.local/core/internal/world/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"errors"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"time"
)

var _ ports.PlaytestRepository = (*Repository)(nil)

func scanPlaytestCreation(row pgx.Row, grant, key, fp string) (domain.PlaytestCreationReceipt, error) {
	var got domain.PlaytestCreationReceipt
	var raw []byte
	var kind, operationID string
	if e := row.Scan(&kind, &operationID, &raw); e != nil {
		return got, storageError(e)
	}
	if kind != "playtest.world.create" {
		return got, ports.ErrConflict
	}
	var body struct {
		OperationID, OperationType, TargetID, IdempotencyKey, RequestFingerprint string
		Instance                                                                 domain.PlaytestInstance
		EntryBinding                                                             json.RawMessage
		CreatedAt                                                                time.Time
	}
	if json.Unmarshal(raw, &body) != nil || body.OperationType != "playtest.world.create" {
		return got, domain.ErrInvalid
	}
	if body.OperationID != operationID || body.IdempotencyKey != key || body.TargetID != grant || body.RequestFingerprint != fp {
		return got, ports.ErrConflict
	}
	return domain.PlaytestCreationReceipt{OperationID: body.OperationID, GrantID: body.TargetID, IdempotencyKey: body.IdempotencyKey, RequestFingerprint: body.RequestFingerprint, Instance: body.Instance, EntryBindingJSON: bytes.Clone(body.EntryBinding), JSON: bytes.Clone(raw), CreatedAt: body.CreatedAt, Replayed: true}, nil
}
func (r *Repository) InspectPlaytestCreation(ctx context.Context, s ports.OwnerScope, grant, key, fp string) (domain.PlaytestCreationReceipt, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.PlaytestCreationReceipt{}, e
	}
	return scanPlaytestCreation(tx.QueryRow(ctx, `SELECT operation_type,coalesce(operation_id,''),private_receipt_json FROM dreamecho_world.creation_receipts WHERE `+ownerWhere+` AND idempotency_key=$4`, ownerArgs(s, key)...), grant, key, fp)
}
func (r *Repository) ReadEntryBinding(ctx context.Context, s ports.Scope) (domain.EntryBinding, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.EntryBinding{}, e
	}
	var got domain.EntryBinding
	e = tx.QueryRow(ctx, `SELECT entry_kind,content_version,coalesce(binding_hash,''),coalesce(origin_json::text,''),coalesce(ingress_source_id,''),coalesce(projection_hash,''),coalesce(binding_json,''::bytea) FROM dreamecho_world.instance_entry_bindings WHERE `+scopeWhere, scopeArgs(s)...).Scan(&got.Kind, &got.ContentVersion, &got.BindingHash, &got.OriginJSON, &got.IngressSourceID, &got.IngressContentHash, &got.JSON)
	if errors.Is(e, pgx.ErrNoRows) {
		return r.readApprovedExperimentOrForkEntry(ctx, s)
	}
	if len(got.OriginJSON) == 0 {
		got.OriginJSON = nil
	}
	return got, storageError(e)
}
func (r *Repository) CreatePlaytestWorld(ctx context.Context, s ports.Scope, c domain.PlaytestWorldCommand) (domain.PlaytestCreationReceipt, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.PlaytestCreationReceipt{}, e
	}
	previous, e := r.InspectPlaytestCreation(ctx, ports.OwnerScope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}, c.GrantID, c.IdempotencyKey, c.RequestFingerprint)
	if e == nil {
		return previous, nil
	}
	if !errors.Is(e, ports.ErrNotFound) {
		return domain.PlaytestCreationReceipt{}, e
	}
	var origin struct {
		Kind, GrantID       string
		IssuedGrantRevision uint64
		ContentOwner        struct{ TenantID, PrincipalID, Region string }
		Version             struct {
			WorldVersionID, ProjectionHash, ContentVersion string
			ContentRevision                                struct{ Locale string }
		}
	}
	var projection struct {
		SchemaVersion, CompilerPolicy string
		Scene                         struct {
			SceneID                    string
			AuthoredChoiceConsequences []struct {
				SchemaVersion, DecisionPointID, CharacterID, Metric string
				InitialValue, Minimum, Maximum                      int64
				OptionEffects                                       []struct {
					OptionID string
					Delta    int64
				}
			}
			AuthoredSceneTransitions []struct {
				SchemaVersion, DecisionPointID string
				OptionTargets                  []struct{ OptionID, TargetSceneID string }
			}
			AuthoredChoices []struct {
				SchemaVersion, DecisionPointID string
				Options                        []struct{ OptionID string }
			}
		}
		NextScene  struct{ SceneID string }
		Characters []struct{ CharacterID string }
	}
	var request struct {
		Locale             string
		ClientCapabilities json.RawMessage
	}
	isV5 := false
	var policy struct{ CompilerPolicy string }
	if json.Unmarshal(c.ProjectionJSON, &policy) == nil {
		isV5 = policy.CompilerPolicy == storyPolicyV5
	}
	if json.Unmarshal(c.OriginJSON, &origin) != nil || json.Unmarshal(c.ProjectionJSON, &projection) != nil || json.Unmarshal(c.RequestJSON, &request) != nil || origin.Kind != "private_playtest_content" || origin.IssuedGrantRevision != 1 || origin.GrantID != c.GrantID || origin.ContentOwner.TenantID != s.TenantID || origin.ContentOwner.Region != s.Region || origin.ContentOwner.PrincipalID == s.PrincipalID || request.Locale != origin.Version.ContentRevision.Locale || ((!isV5 && len(projection.Characters) != 2) || (isV5 && (len(projection.Characters) < 2 || len(projection.Characters) > 10))) || projection.Characters[0].CharacterID == projection.Characters[1].CharacterID {
		return domain.PlaytestCreationReceipt{}, domain.ErrInvalid
	}
	canonical, e := jsoncanonicalizer.Transform(c.ProjectionJSON)
	if e != nil || !bytes.Equal(canonical, c.ProjectionJSON) {
		return domain.PlaytestCreationReceipt{}, domain.ErrInvalid
	}
	h, e := wire.CanonicalHash(canonical)
	if e != nil || h != origin.Version.ProjectionHash {
		return domain.PlaytestCreationReceipt{}, domain.ErrInvalid
	}
	fp, e := facade.PlaytestCreationFingerprint(c.GrantID, c.RequestJSON)
	if e != nil || fp != c.RequestFingerprint {
		return domain.PlaytestCreationReceipt{}, domain.ErrInvalid
	}
	state := domain.WorldState{SceneID: projection.Scene.SceneID, PresentCharacterIDs: []string{projection.Characters[0].CharacterID, projection.Characters[1].CharacterID}}
	var capturedCapabilities []byte
	var rules []domain.RelationshipRule

	var v5Actors []string
	if isV5 {
		state, rules, v5Actors, e = prepareStoryStateV5(c.ProjectionJSON, h)
		if e != nil {
			return domain.PlaytestCreationReceipt{}, e
		}
		capturedCapabilities, e = jsoncanonicalizer.Transform(request.ClientCapabilities)
		if e != nil || len(capturedCapabilities) > 16384 {
			return domain.PlaytestCreationReceipt{}, domain.ErrInvalid
		}
	} else {
		switch projection.CompilerPolicy {
		case "dreamecho.private_playtest.public_projection.v1":
			if projection.SchemaVersion != "1" || len(projection.Scene.AuthoredChoices) != 0 {
				return domain.PlaytestCreationReceipt{}, domain.ErrInvalid
			}
		case "dreamecho.private_playtest.public_projection.v2", "dreamecho.private_playtest.public_projection.v3", "dreamecho.private_playtest.public_projection.v4":
			expectedVersion := "2"
			if projection.CompilerPolicy == "dreamecho.private_playtest.public_projection.v3" {
				expectedVersion = "3"
			}
			if projection.CompilerPolicy == "dreamecho.private_playtest.public_projection.v4" {
				expectedVersion = "4"
			}
			if projection.SchemaVersion != expectedVersion || len(projection.Scene.AuthoredChoices) != 1 {
				return domain.PlaytestCreationReceipt{}, domain.ErrInvalid
			}
			choice := projection.Scene.AuthoredChoices[0]
			if choice.SchemaVersion != "1" || len(choice.Options) < 2 || len(choice.Options) > 4 {
				return domain.PlaytestCreationReceipt{}, domain.ErrInvalid
			}
			decision := domain.DecisionPoint{ID: choice.DecisionPointID}
			for _, option := range choice.Options {
				decision.Options = append(decision.Options, domain.ChoiceOption{ID: option.OptionID, Available: true})
			}
			state.Decisions = []domain.DecisionPoint{decision}
			capturedCapabilities, e = jsoncanonicalizer.Transform(request.ClientCapabilities)
			if e != nil || len(capturedCapabilities) > 16384 {
				return domain.PlaytestCreationReceipt{}, domain.ErrInvalid
			}
		default:
			return domain.PlaytestCreationReceipt{}, domain.ErrInvalid
		}
		if projection.CompilerPolicy == "dreamecho.private_playtest.public_projection.v3" || projection.CompilerPolicy == "dreamecho.private_playtest.public_projection.v4" {
			if len(projection.Scene.AuthoredChoiceConsequences) != 1 {
				return domain.PlaytestCreationReceipt{}, domain.ErrInvalid
			}
			c := projection.Scene.AuthoredChoiceConsequences[0]
			if c.SchemaVersion != "1" || c.Metric != "trust" {
				return domain.PlaytestCreationReceipt{}, domain.ErrInvalid
			}
			declaration := domain.PublicChoiceConsequence{DecisionPointID: c.DecisionPointID, CharacterID: c.CharacterID, InitialValue: c.InitialValue, Minimum: c.Minimum, Maximum: c.Maximum}
			for _, effect := range c.OptionEffects {
				ruleID, err := publicChoiceRuleID(h, effect.OptionID)
				if err != nil {
					return domain.PlaytestCreationReceipt{}, err
				}
				declaration.Options = append(declaration.Options, domain.PublicChoiceOptionEffect{OptionID: effect.OptionID, RuleID: ruleID, Delta: effect.Delta})
			}
			state, rules, e = domain.PreparePublicChoiceRules(state, declaration)
			if e != nil {
				return domain.PlaytestCreationReceipt{}, e
			}
		}
		if projection.CompilerPolicy == "dreamecho.private_playtest.public_projection.v4" {
			if len(projection.Scene.AuthoredSceneTransitions) != 1 {
				return domain.PlaytestCreationReceipt{}, domain.ErrInvalid
			}
			t := projection.Scene.AuthoredSceneTransitions[0]
			if t.SchemaVersion != "1" {
				return domain.PlaytestCreationReceipt{}, domain.ErrInvalid
			}
			decl := domain.PublicSceneTransitions{DecisionPointID: t.DecisionPointID, EntrySceneID: state.SceneID, NextSceneID: projection.NextScene.SceneID}
			for _, o := range t.OptionTargets {
				decl.Options = append(decl.Options, domain.PublicSceneOptionTarget{OptionID: o.OptionID, TargetSceneID: o.TargetSceneID})
			}
			state, e = domain.PreparePublicSceneTransitions(state, decl)
			if e != nil {
				return domain.PlaytestCreationReceipt{}, e
			}
		}

	}
	if _, e = domain.Evaluate(state, domain.SayIntent{Text: "validate actual public entry"}, domain.Proposal{}, nil); e != nil {
		return domain.PlaytestCreationReceipt{}, e
	}
	binding := map[string]any{"kind": "private_playtest", "scope": map[string]any{"tenantId": s.TenantID, "instanceId": s.InstanceID, "branchId": s.BranchID}, "principalId": s.PrincipalID, "origin": json.RawMessage(c.OriginJSON), "contentVersion": origin.Version.ContentVersion, "ingress": map[string]any{"sourceId": c.IngressSourceID, "sourceRevision": 1, "contentHash": h}}
	bindingRaw, _ := json.Marshal(binding)
	bindingHash, e := facade.PlaytestEntryBindingHash(bindingRaw)
	if e != nil {
		return domain.PlaytestCreationReceipt{}, e
	}
	binding["bindingHash"] = bindingHash
	bindingRaw, _ = json.Marshal(binding)
	var created time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&created); e != nil {
		return domain.PlaytestCreationReceipt{}, e
	}
	created = created.UTC()
	instance := domain.PlaytestInstance{InstanceID: s.InstanceID, ContentVersion: origin.Version.ContentVersion, RootBranchID: s.BranchID, CreatedAt: created}
	receipt := map[string]any{"operationId": c.OperationID, "operationType": "playtest.world.create", "targetId": c.GrantID, "idempotencyKey": c.IdempotencyKey, "requestFingerprint": c.RequestFingerprint, "instance": instance, "entryBinding": binding, "createdAt": created}
	receiptRaw, _ := json.Marshal(receipt)
	tag, e := tx.Exec(ctx, `INSERT INTO dreamecho_world.creation_receipts(tenant_id,principal_id,region,instance_id,branch_id,operation_type,idempotency_key,request_fingerprint,content_version,locale,compatibility_json,created_at,operation_id,target_grant_id,private_receipt_json,client_capabilities_json) VALUES($1,$2,$3,$4,$5,'playtest.world.create',$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) ON CONFLICT DO NOTHING`, args(s, c.IdempotencyKey, c.RequestFingerprint, origin.Version.ContentVersion, request.Locale, c.CompatibilityJSON, created, c.OperationID, c.GrantID, receiptRaw, capturedCapabilities)...)
	if e != nil {
		return domain.PlaytestCreationReceipt{}, storageError(e)
	}
	if tag.RowsAffected() == 0 {
		p, e := r.InspectPlaytestCreation(ctx, ports.OwnerScope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}, c.GrantID, c.IdempotencyKey, c.RequestFingerprint)
		if errors.Is(e, ports.ErrNotFound) {
			return domain.PlaytestCreationReceipt{}, ports.ErrConflict
		}
		return p, e
	}
	setupState := state
	if isV5 {
		setupState.PresentCharacterIDs = append([]string{}, v5Actors...)
	}
	if e = r.CreateInstance(ctx, s, "", setupState, rules); e != nil {
		return domain.PlaytestCreationReceipt{}, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.instance_catalog(tenant_id,principal_id,region,instance_id,branch_id,content_version,created_at,updated_at)VALUES($1,$2,$3,$4,$5,$6,$7,$7)`, args(s, origin.Version.ContentVersion, created)...); e != nil {
		return domain.PlaytestCreationReceipt{}, storageError(e)
	}
	if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.branch_locators(tenant_id,principal_id,region,instance_id,branch_id)VALUES($1,$2,$3,$4,$5)`, scopeArgs(s)...); e != nil {
		return domain.PlaytestCreationReceipt{}, storageError(e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.instance_entry_bindings(tenant_id,principal_id,region,instance_id,branch_id,entry_kind,content_version,binding_hash,grant_author_principal_id,grant_id,world_version_id,projection_hash,ingress_source_id,creation_operation_id,origin_json,binding_json)VALUES($1,$2,$3,$4,$5,'private_playtest',$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`, args(s, origin.Version.ContentVersion, bindingHash, origin.ContentOwner.PrincipalID, c.GrantID, origin.Version.WorldVersionID, h, c.IngressSourceID, c.OperationID, c.OriginJSON, bindingRaw)...)
	if e != nil {
		var conflict *pgconn.PgError
		if errors.As(e, &conflict) && conflict.Code == "23505" && conflict.ConstraintName == "private_playtest_grant_adopted_once" {
			return domain.PlaytestCreationReceipt{}, domain.ErrPlaytestGrantConsumed
		}
		return domain.PlaytestCreationReceipt{}, storageError(e)
	}
	if isV5 {
		if e = r.setupStoryStateV5(ctx, s, state, v5Actors); e != nil {
			return domain.PlaytestCreationReceipt{}, e
		}
	} else if len(state.SceneTransitions) > 0 {
		if e = r.setupPublicSceneState(ctx, s, state); e != nil {
			return domain.PlaytestCreationReceipt{}, e
		}
	}
	if !isV5 && len(state.Decisions) == 1 && len(state.SceneTransitions) == 0 {
		if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.private_playtest_choice_bindings(tenant_id,principal_id,region,instance_id,branch_id,decision_id,scene_id)VALUES($1,$2,$3,$4,$5,$6,$7)`, args(s, state.Decisions[0].ID, state.SceneID)...); e != nil {
			return domain.PlaytestCreationReceipt{}, storageError(e)
		}
	}
	return domain.PlaytestCreationReceipt{OperationID: c.OperationID, GrantID: c.GrantID, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, Instance: instance, EntryBindingJSON: bindingRaw, JSON: receiptRaw, CreatedAt: created}, nil
}
