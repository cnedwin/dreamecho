//go:build integration

package postgres_test

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestCorePrivateAuthoredChoiceSQLRawProjectionMustMatchSavedAuthorSource(t *testing.T) {
	f := newAuthoredChoiceSQLFixture(t)
	sentinel := errors.New("raw SQL immediate source guard accepted; deliberately stop before grant-operation closure")
	raw := f.sealedGrant(t, nil)
	k, e := f.base.manager.Within(context.Background(), f.base.author, func(ctx context.Context) error {
		if e := choiceRawGrantInsert(ctx, raw); e != nil {
			return e
		}
		return sentinel
	})
	if k != platform.KnownNotCommitted || !errors.Is(e, sentinel) {
		t.Fatal("exact real saved V2 source must pass independent immediate SQL projection reconstruction", k, e)
	}
	for _, name := range []string{"changed_label", "reordered_options", "extra_template_field", "duplicate_option", "missing_option", "changed_decision", "wrong_policy", "changed_cues", "noncanonical_bytes"} {
		t.Run(name, func(t *testing.T) {
			raw := f.sealedGrant(t, func(row map[string]any) {
				var p map[string]any
				if json.Unmarshal([]byte(row["projection_json"].(string)), &p) != nil {
					t.Fatal("real projection")
				}
				choice := p["scene"].(map[string]any)["authoredChoices"].([]any)[0].(map[string]any)
				options := choice["options"].([]any)
				switch name {
				case "changed_label":
					options[0].(map[string]any)["label"] = "unapproved public text"
				case "reordered_options":
					options[0], options[1] = options[1], options[0]
				case "extra_template_field":
					choice["prompt"] = "hidden instruction"
				case "duplicate_option":
					options[1].(map[string]any)["optionId"] = options[0].(map[string]any)["optionId"]
				case "missing_option":
					choice["options"] = options[:1]
				case "changed_decision":
					choice["decisionPointId"] = f.base.id("decisionpoint", "different")
				case "wrong_policy":
					row["compiler_policy"] = "dreamecho.private_playtest.public_projection.v1"
					p["compilerPolicy"] = row["compiler_policy"]
					p["schemaVersion"] = "1"
				case "changed_cues":
					p["compatibilityRequirements"].(map[string]any)["requiredCueKinds"] = []string{"scene", "dialogue", "interaction"}
				}
				projection := choiceCanonical(t, p)
				if name == "noncanonical_bytes" {
					projection = append([]byte(" "), projection...)
				}
				row["projection_json"] = string(projection)
				var ph, ch, cap string
				if e := f.base.admin.QueryRow(context.Background(), `SELECT 'sha256:'||encode(sha256(convert_to($1,'UTF8')),'hex'),dreamecho_content.playtest_digest($1::jsonb->'characters'),dreamecho_content.playtest_digest($1::jsonb->'compatibilityRequirements')`, string(projection)).Scan(&ph, &ch, &cap); e != nil {
					t.Fatal(e)
				}
				row["projection_hash"], row["cast_hash"], row["capability_hash"] = ph, ch, cap
			})
			bodyReturned := false
			k, e := f.base.manager.Within(context.Background(), f.base.author, func(ctx context.Context) error {
				e := choiceRawGrantInsert(ctx, raw)
				bodyReturned = e == nil
				return e
			})
			var pe *pgconn.PgError
			if bodyReturned || k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "23514" {
				t.Fatal("raw freshly resealed projection must fail the immediate saved-source guard, not unrelated grant receipt closure", bodyReturned, k, e)
			}
		})
	}
	for _, field := range []string{"template_schema", "source_protocol", "source_presentation", "source_extra", "source_missing", "caps_schema_array_numeric", "caps_boolean_string", "caps_counter_string"} {
		t.Run("strict_kind_"+field, func(t *testing.T) {
			var projection map[string]any
			_ = json.Unmarshal(f.projection, &projection)
			var value any
			query := `SELECT dreamecho_content.private_choice_source_requirements_valid($1::jsonb)`
			if field == "template_schema" {
				choices := projection["scene"].(map[string]any)["authoredChoices"].([]any)
				choices[0].(map[string]any)["schemaVersion"] = 1
				value = choices
				query = `SELECT dreamecho_content.private_choice_template_valid($1::jsonb)`
			} else if field == "caps_schema_array_numeric" || field == "caps_boolean_string" || field == "caps_counter_string" {
				var request map[string]any
				_ = json.Unmarshal(f.base.example("CreatePrivatePlaytestWorldRequest"), &request)
				caps := request["clientCapabilities"].(map[string]any)
				caps["inputModes"] = []string{"text", "choice"}
				caps["supportedCueKinds"] = []string{"scene", "dialogue", "interaction"}
				caps["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v2"}
				switch field {
				case "caps_schema_array_numeric":
					caps["presentationSchemaVersions"] = []int{1}
				case "caps_boolean_string":
					caps["reducedMotion"] = "true"
				case "caps_counter_string":
					caps["maxAssetBytes"] = "0"
				}
				query = `SELECT dreamecho_world.private_choice_caps_valid($1::jsonb)`
				value = caps
			} else {
				requirements := projection["compatibilityRequirements"].(map[string]any)
				key := "minReaderProtocol"
				if field == "source_presentation" {
					key = "presentationSchemaVersion"
				}
				if field == "source_extra" {
					requirements["prompt"] = "forbidden"
				} else if field == "source_missing" {
					delete(requirements, "minReaderProtocol")
				} else {
					requirements[key] = 1
				}
				value = requirements
			}
			f.base.tx(f.base.author, func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				var valid bool
				if e := tx.QueryRow(ctx, query, string(choiceCanonical(t, value))).Scan(&valid); e != nil {
					return e
				}
				if valid {
					t.Fatal("new V2 SQL helper cannot coerce a numeric schema constant into a string", field)
				}
				return nil
			})
		})
	}
	t.Run("helpers_null_fail_closed", func(t *testing.T) {
		f.base.tx(f.base.author, func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			var array, template, source, caps bool
			if e := tx.QueryRow(ctx, `SELECT dreamecho_content.private_choice_array_valid(NULL,1,1,ARRAY['1']),dreamecho_content.private_choice_template_valid(NULL),dreamecho_content.private_choice_source_requirements_valid(NULL),dreamecho_world.private_choice_caps_valid(NULL)`).Scan(&array, &template, &source, &caps); e != nil {
				return e
			}
			if array || template || source || caps {
				t.Fatal("new helpers must return false for SQL NULL", array, template, source, caps)
			}
			return nil
		})
	})
}

func TestCorePrivateAuthoredChoiceSQLCommitClosesExactBootstrap(t *testing.T) {
	f := newAuthoredChoiceRuntimeFixture(t)
	scope, command := f.launchCommand(t)
	rows := f.captureRawWorld(t, scope, command)
	for _, name := range []string{"missing_binding", "missing_decision_and_options", "missing_one_option", "wrong_scene", "resolved_at_creation", "unavailable_option", "missing_caps", "v1_caps_only", "missing_choice_input", "missing_interaction", "extra_cap_field", "duplicate_policy", "caps_fingerprint_mismatch", "numeric_schema_array", "string_reduced_motion", "string_max_asset_bytes", "numeric_protocol_coherent_fingerprint"} {
		t.Run(name, func(t *testing.T) {
			optionSkipped, bodyReturned := false, false
			k, e := f.base.manager.Within(context.Background(), scope, func(ctx context.Context) error {
				e := f.replayRawWorld(ctx, t, scope, command, rows, func(table string, value map[string]any) bool {
					switch name {
					case "missing_binding":
						return table != "private_playtest_choice_bindings"
					case "missing_decision_and_options":
						return table != "runtime_decisions" && table != "runtime_options"
					case "missing_one_option":
						if table == "runtime_options" && !optionSkipped {
							optionSkipped = true
							return false
						}
					case "wrong_scene":
						if table == "private_playtest_choice_bindings" {
							value["scene_id"] = f.base.id("scene", "unrelated")
						}
					case "resolved_at_creation":
						if table == "runtime_decisions" {
							value["resolved"] = true
						}
					case "unavailable_option":
						if table == "runtime_options" {
							value["available"] = false
						}
					default:
						if table == "creation_receipts" {
							if name == "missing_caps" {
								value["client_capabilities_json"] = nil
								return true
							}
							raw, e := hex.DecodeString(value["client_capabilities_json"].(string)[2:])
							if e != nil {
								t.Fatal(e)
							}
							var caps map[string]any
							if json.Unmarshal(raw, &caps) != nil {
								t.Fatal("captured raw capabilities")
							}
							switch name {
							case "v1_caps_only":
								caps["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v1"}
							case "missing_choice_input":
								caps["inputModes"] = []string{"text"}
							case "missing_interaction":
								caps["supportedCueKinds"] = []string{"scene", "dialogue", "expression", "gesture"}
							case "extra_cap_field":
								caps["admitted"] = true
							case "duplicate_policy":
								caps["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v2", "dreamecho.private_playtest.public_projection.v2"}
							case "caps_fingerprint_mismatch":
								caps["appVersion"] = "another valid app"
							case "numeric_protocol_coherent_fingerprint":
								caps["protocolVersion"] = 1
							case "numeric_schema_array":
								caps["presentationSchemaVersions"] = []int{1}
							case "string_reduced_motion":
								caps["reducedMotion"] = "true"
							case "string_max_asset_bytes":
								caps["maxAssetBytes"] = "0"
							}
							value["client_capabilities_json"] = `\x` + hex.EncodeToString(choiceCanonical(t, caps))
							if name == "numeric_protocol_coherent_fingerprint" {
								request := choiceCanonical(t, map[string]any{"locale": value["locale"], "clientCapabilities": caps})
								fp, e := world.PlaytestCreationFingerprint(command.GrantID, request)
								if e != nil {
									t.Fatal(e)
								}
								value["request_fingerprint"] = fp
								bodyRaw, e := hex.DecodeString(value["private_receipt_json"].(string)[2:])
								if e != nil {
									t.Fatal(e)
								}
								var body map[string]any
								if json.Unmarshal(bodyRaw, &body) != nil {
									t.Fatal("actual receipt body")
								}
								body["requestFingerprint"] = fp
								value["private_receipt_json"] = `\x` + hex.EncodeToString(choiceCanonical(t, body))
							}
						}
					}
					return true
				})
				bodyReturned = e == nil
				return e
			})
			var pe *pgconn.PgError
			if !bodyReturned || k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "23514" {
				t.Fatal("raw SQL bootstrap must fail at deferred actual COMMIT closure", bodyReturned, k, e)
			}
			var count int
			if e = f.base.admin.QueryRow(context.Background(), `SELECT count(*)FROM dreamecho_world.instances WHERE instance_id=$1`, scope.InstanceID).Scan(&count); e != nil || count != 0 {
				t.Fatal("failed closure leaked partial world", count, e)
			}
		})
	}
	if t.Failed() {
		return
	}
	f.base.tx(scope, func(ctx context.Context) error { return f.replayRawWorld(ctx, t, scope, command, rows, nil) })
}

func TestCorePrivateAuthoredChoiceSQLCannotAddLateFactsOrConsumeWithoutCommit(t *testing.T) {
	f := newAuthoredChoiceRuntimeFixture(t)
	scope, c := f.launchCommand(t)
	f.base.tx(scope, func(ctx context.Context) error { _, e := f.createWithin(ctx, scope, c); return e })
	for _, name := range []string{"late_option", "late_decision", "consume_without_actual_commit", "delete_decision", "change_option"} {
		t.Run(name, func(t *testing.T) {
			k, e := f.base.manager.Within(context.Background(), scope, func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				var query string
				switch name {
				case "late_option":
					query = `INSERT INTO dreamecho_world.runtime_options(tenant_id,principal_id,region,instance_id,branch_id,option_id,decision_id,available)SELECT tenant_id,principal_id,region,instance_id,branch_id,$1,decision_id,true FROM dreamecho_world.private_playtest_choice_bindings`
				case "late_decision":
					query = `INSERT INTO dreamecho_world.runtime_decisions(tenant_id,principal_id,region,instance_id,branch_id,decision_id,resolved)SELECT tenant_id,principal_id,region,instance_id,branch_id,$1,false FROM dreamecho_world.private_playtest_choice_bindings`
				case "consume_without_actual_commit":
					query = `UPDATE dreamecho_world.runtime_decisions SET resolved=true WHERE $1::text<>''`
				case "delete_decision":
					query = `DELETE FROM dreamecho_world.runtime_decisions WHERE $1::text<>''`
				case "change_option":
					query = `UPDATE dreamecho_world.runtime_options SET available=false WHERE $1::text<>''`
				}
				id := f.base.id("option", name)
				if name == "late_decision" {
					id = f.base.id("decisionpoint", name)
				}
				_, e := tx.Exec(ctx, query, id)
				return e
			})
			var pe *pgconn.PgError
			if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "23514" {
				t.Fatal("new choice lane raw mutations must fail closed", k, e)
			}
		})
	}
}

func TestCorePrivateAuthoredChoiceSQLBindingHasClosedScopedAuthority(t *testing.T) {
	f := newEntryBridgeFixture(t)
	var exists, protected, coreRead, coreInsert, coreUpdate, coreDelete, runtime, discovery bool
	e := f.admin.QueryRow(context.Background(), `SELECT c.oid IS NOT NULL,coalesce(c.relrowsecurity AND c.relforcerowsecurity,false),coalesce(has_table_privilege('dreamecho_core',c.oid,'SELECT'),false),coalesce(has_table_privilege('dreamecho_core',c.oid,'INSERT'),false),coalesce(has_table_privilege('dreamecho_core',c.oid,'UPDATE'),false),coalesce(has_table_privilege('dreamecho_core',c.oid,'DELETE'),false),coalesce(has_table_privilege('dreamecho_runtime',c.oid,'SELECT,INSERT,UPDATE,DELETE'),false),coalesce(has_table_privilege('dreamecho_job_discovery',c.oid,'SELECT,INSERT,UPDATE,DELETE'),false) FROM (SELECT to_regclass('dreamecho_world.private_playtest_choice_bindings') oid) x LEFT JOIN pg_class c ON c.oid=x.oid`).Scan(&exists, &protected, &coreRead, &coreInsert, &coreUpdate, &coreDelete, &runtime, &discovery)
	if e != nil || !exists || !protected || !coreRead || !coreInsert || coreUpdate || coreDelete || runtime || discovery {
		t.Fatal("0039 must install only scoped immutable Core choice-origin metadata", exists, protected, coreRead, coreInsert, coreUpdate, coreDelete, runtime, discovery, e)
	}
	var columns []string
	if e = f.admin.QueryRow(context.Background(), `SELECT array_agg(attname::text ORDER BY attnum) FROM pg_attribute WHERE attrelid='dreamecho_world.private_playtest_choice_bindings'::regclass AND attnum>0 AND NOT attisdropped`).Scan(&columns); e != nil || !reflect.DeepEqual(columns, []string{"tenant_id", "principal_id", "region", "instance_id", "branch_id", "decision_id", "scene_id"}) {
		t.Fatal("binding must not persist author labels, a second consumed state, clocks or option order", columns, e)
	}
	scope, _, _ := f.launch()
	var capsNull bool
	if e = f.admin.QueryRow(context.Background(), `SELECT client_capabilities_json IS NULL FROM dreamecho_world.creation_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID).Scan(&capsNull); e != nil || !capsNull {
		t.Fatal("old V1 receipts keep absent captured-cap metadata and exact legacy body", capsNull, e)
	}
	k, e := f.manager.Within(context.Background(), scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_world.private_playtest_choice_bindings(tenant_id,principal_id,region,instance_id,branch_id,decision_id,scene_id)VALUES($1,$2,$3,$4,$5,$6,$7)`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, f.id("decisionpoint", "forged_on_v1"), f.id("scene", "one"))
		return e
	})
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatal("a V1 entry cannot acquire a choice binding by a later raw write", k, e)
	}
}
