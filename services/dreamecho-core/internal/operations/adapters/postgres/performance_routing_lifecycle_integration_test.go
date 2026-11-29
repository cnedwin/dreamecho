//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"testing"
	"time"

	definitionDecoder "dreamecho.local/core/internal/content/adapters/definition"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

type routingActual struct {
	x                 *actualAuthorExecution
	registry, request map[string]any
}

func newRoutingActual(t *testing.T) *routingActual {
	t.Helper()
	x := newActualAuthorExecution(t)
	x.admit(t)
	return routingRequestFor(t, x, nil, "ugc_text", "")
}

func routingRequestFor(t *testing.T, x *actualAuthorExecution, reg map[string]any, capability, label string) *routingActual {
	t.Helper()
	var cfg map[string]any
	if json.Unmarshal(x.f.registration.CanonicalConfigurationJSON, &cfg) != nil {
		t.Fatal("accepted configuration")
	}
	var chosen map[string]any
	for _, v := range cfg["offers"].([]any) {
		a := v.(map[string]any)
		if a["offer"].(map[string]any)["capability"] == capability {
			chosen = a
			break
		}
	}
	if chosen == nil {
		t.Fatal("actual accepted route missing")
	}
	route := chosen["route"].(map[string]any)
	models := chosen["models"].([]any)
	primary := models[0].(map[string]any)
	if reg == nil {
		reg = routingRegistry(t, x.f, "actual_routing")
		reg["providerProfileKey"], reg["providerModelKey"] = primary["providerProfileKey"], primary["providerModelKey"]
		routingRegistryHash(t, reg)
		if e := routingInsertRegistry(t, x.f, reg); e != nil {
			t.Fatal("actual metadata deployment", e)
		}
	}
	ref := reg["reference"].(map[string]any)
	if _, e := x.f.admin.Exec(context.Background(), `INSERT INTO dreamecho_operations.performance_circuit_controls(tenant_id,region,capability,deployment_id,revision,circuit_generation,state)VALUES($1,$2,$3,$4,1,1,'closed')ON CONFLICT DO NOTHING`, x.f.scope.TenantID, x.f.scope.Region, capability, ref["deploymentId"]); e != nil {
		t.Fatal("explicit audited known health", e)
	}
	var contextHash, inputHash, manifestHash, acceptedAt, deadline, admissionFingerprint string
	var contextBytes int
	if e := x.f.admin.QueryRow(context.Background(), `SELECT j.context_hash,j.context_canonical_bytes,ad.input_hash,g.dependency_manifest_hash,ad.accepted_at_text,c.deadline_text,ad.request_fingerprint FROM dreamecho_commerce.performance_admissions ad JOIN dreamecho_commerce.performance_operation_controls c USING(tenant_id,principal_id,region,operation_id)JOIN dreamecho_operations.author_execution_tasks j USING(tenant_id,principal_id,region,operation_id)JOIN dreamecho_content.generation_sources g ON g.tenant_id=ad.tenant_id AND g.principal_id=ad.principal_id AND g.region=ad.region AND g.source_id=ad.input_source_id WHERE ad.tenant_id=$1 AND ad.principal_id=$2 AND ad.region=$3 AND ad.operation_id=$4`, x.f.scope.TenantID, x.f.scope.PrincipalID, x.f.scope.Region, x.locator.OperationID).Scan(&contextHash, &contextBytes, &inputHash, &manifestHash, &acceptedAt, &deadline, &admissionFingerprint); e != nil {
		t.Fatal(e)
	}
	ad := x.write["admission"].(map[string]any)["body"].(map[string]any)
	witness := map[string]any{"identity": map[string]any{"tenantId": x.f.scope.TenantID, "region": x.f.scope.Region, "capability": capability, "deploymentId": ref["deploymentId"]}, "deployment": reg, "adapterKey": "routing_protocol_fixture", "adapterVersion": digest("sealed protocol fixture, never real I/O")}
	ordered := []any{map[string]any{"model": primary, "deployment": witness}}
	if len(models) != 1 {
		t.Fatal("foundation fixture expects actual one-model author route", len(models))
	}
	meta := cfg["sourcePolicy"].(map[string]any)
	source := map[string]any{"policyId": meta["policyId"], "revision": meta["revision"], "contentHash": meta["contentHash"]}
	selection := map[string]any{"schemaVersion": "1", "sourcePolicy": source, "capability": capability, "offerKey": chosen["offer"].(map[string]any)["key"], "modeKey": nil, "route": route, "orderedModels": ordered, "configurationHash": x.f.registration.ConfigurationHash, "originalStartedAt": acceptedAt, "originalDeadlineAt": deadline, "inputHash": inputHash, "contextHash": contextHash, "contextCanonicalBytes": contextBytes, "manifestHash": manifestHash, "governedExtraGrantHash": nil}
	var aw map[string]any
	k, e := x.f.within(func(ctx context.Context) error {
		c, e := x.f.store.ReadTask(ctx, x.locator)
		if e != nil {
			return e
		}
		aw = map[string]any{"workerId": c.WorkerID, "assignmentId": c.AssignmentID, "writerId": c.WriterID, "assignedServiceLogin": c.AssignedServiceLogin, "operationControlVersion": c.ControlVersion, "operationFence": c.Fence, "authorityGeneration": c.AuthorityGeneration, "writerEvidenceHash": c.WriterEvidenceHash}
		return nil
	})
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	req := map[string]any{"schemaVersion": "1", "scope": map[string]any{"tenantId": x.f.scope.TenantID, "principalId": x.f.scope.PrincipalID, "region": x.f.scope.Region}, "anchor": map[string]any{"kind": "author_performance_operation", "ownerScopeHash": ad["ownerScopeHash"], "operationId": x.locator.OperationID, "admissionContentHash": x.write["admission"].(map[string]any)["metadata"].(map[string]any)["contentHash"], "admissionRequestFingerprint": admissionFingerprint, "inputSource": ad["inputSource"]}, "commandIdempotencyKey": "routing_actual_attempt_command_01", "frozenSelection": selection, "expectedAuthority": aw, "logicalStepId": typed("step", t.Name()), "attemptId": typed("routeattempt", t.Name()), "dispatchId": typed("dispatch", t.Name()), "providerCallId": typed("providercall", t.Name()), "consumptionOperationId": typed("operation", t.Name()+"consume"), "providerIdempotencyKey": "routing_actual_provider_command_01", "budgetKind": "normal", "healthLocks": []any{map[string]any{"identity": witness["identity"], "expectedRevision": 1, "expectedCircuitGeneration": 1}}, "priorAttempt": nil, "priorExecutionEvidence": nil}
	if label != "" {
		for field, kind := range map[string]string{"logicalStepId": "step", "attemptId": "routeattempt", "dispatchId": "dispatch", "providerCallId": "providercall", "consumptionOperationId": "operation"} {
			req[field] = typed(kind, t.Name()+label)
		}
		req["commandIdempotencyKey"] = "routing_actual_command_" + label
		req["providerIdempotencyKey"] = "routing_actual_provider_" + label
	}
	return &routingActual{x: x, registry: reg, request: req}
}

func routingSecondAuthorTags(t *testing.T, r *routingActual) *routingActual {
	return routingAdditionalAuthor(t, r, "second_actual_author", "ugc_tags")
}

func routingAdditionalAuthor(t *testing.T, r *routingActual, label, capability string) *routingActual {
	t.Helper()
	base := *r.x.http.fixture
	base.namespace += "_routing_" + label
	base.scope.PrincipalID = typed("principal", t.Name()+label)
	base.scope.InstanceID = ""
	base.scope.BranchID = ""
	base.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.principals VALUES($1,$2,$3)`, base.scope.TenantID, base.scope.PrincipalID, base.scope.Region); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls VALUES($1,$2,$3,19,1,true)`, base.scope.TenantID, base.scope.PrincipalID, base.scope.Region); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until)VALUES($1,$2,$3,$4,'AUTHOR',1,$5)`, base.scope.TenantID, base.scope.PrincipalID, base.scope.Region, base.id("membership", "author"), time.Now().Add(time.Hour)); e != nil {
			return e
		}
		attachment, e := adapter.PrimaryAttachment(ctx)
		if e != nil {
			return e
		}
		w, e := adapter.NewAttachedPrimaryWitness(attachment, 1, true)
		if e != nil {
			return e
		}
		base.config.Authority = w
		return w.InitializeDevelopmentAuthority(ctx, base.scope, time.Now().Add(time.Hour))
	})
	copyFixture := *r.x.f
	copyFixture.scope = domain.Scope{TenantID: base.scope.TenantID, PrincipalID: base.scope.PrincipalID, Region: base.scope.Region}
	x := &actualAuthorExecution{f: &copyFixture, service: r.x.service}
	x.http = realHTTPUsingRole(t, &base, 19, identityDomain.Author, func(c *core.PublicCoreConfig) {
		ownUOW, ownIdentity, ownCoordinator := c.UnitOfWork, c.Identity, c.Coordinator
		*c = r.x.config
		c.UnitOfWork, c.Identity, c.Coordinator = ownUOW, ownIdentity, ownCoordinator
		c.Content = content.NewService(contentDB.NewStore(), definitionDecoder.NewDecoder(loadHTTPValidator(t)))
		projection := content.NewAuthorEditorProjectionService(contentDB.NewGenerationStore(), loadHTTPValidator(t))
		coordinator, e := core.NewAuthorGenerationCoordinator(core.AuthorGenerationCoordinatorConfig{Base: *c, Execution: x.service, EditorProjection: projection})
		if e != nil {
			t.Fatal(e)
		}
		c.AuthorGenerationAdmitter = coordinator
		c.AuthorGenerationCanceller = coordinator
		c.AuthorGenerationReadinessInspector = coordinator
		c.AuthorGenerationWriteUnitOfWork = observedHTTPUnitOfWork{composition.NewGuardedUnitOfWork(adapter.NewUnitOfWork(x.f.manager), c.Identity, time.Now), t}
		x.config = *c
	})
	x.accept, x.quote = authorGenerationSavedQuote(t, x.http)
	if capability == "ugc_text" {
		x.admit(t)
		return routingRequestFor(t, x, r.registry, capability, label)
	}
	terms := x.quote["quote"].(map[string]any)["terms"].(map[string]any)
	task := routingCopy(t, terms["task"].(map[string]any))
	task["selection"] = map[string]any{"capability": "ugc_tags", "modeKey": nil, "offerKey": "ugc_tags_standard_offer"}
	task["parameters"] = map[string]any{"kind": "tags", "maxOutputTokens": 1024, "maxTags": 3, "maxTagCharacters": 40}
	q := map[string]any{"ownerScopeHash": terms["ownerScopeHash"], "catalogTag": terms["catalogTag"], "preferenceTag": terms["preferenceTag"], "entitlementRevision": terms["entitlement"].(map[string]any)["entitlementRevision"], "task": task}
	raw, _ := json.Marshal(q)
	quoted := decodeContentHTTP(t, x.http.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(raw), "routing_second_tags_quote_01"), 201)
	quote := quoted["quote"].(map[string]any)
	newTerms := quote["terms"].(map[string]any)
	meta := quote["metadata"].(map[string]any)
	var accept map[string]any
	_ = json.Unmarshal(x.accept, &accept)
	accept["acceptance"] = map[string]any{"kind": "performance_quote", "quoteId": meta["quoteId"], "quoteTag": meta["etag"], "priceVersion": newTerms["price"].(map[string]any)["priceVersion"], "taskHash": performanceHash(performanceCanonical(t, newTerms["task"]))}
	x.accept, _ = json.Marshal(accept)
	x.quote = quoted
	x.admit(t)
	return routingRequestFor(t, x, r.registry, capability, label)
}

func TestPerformanceRoutingPhysicalCapacityIsSharedAcrossActualAuthorsAndCapabilities(t *testing.T) {
	r := newRoutingActual(t)
	second := routingSecondAuthorTags(t, r)
	if r.x.f.scope.PrincipalID == second.x.f.scope.PrincipalID {
		t.Fatal("test requires two actual AUTHOR principals")
	}
	start := make(chan struct{})
	done := make(chan platform.CommitKnowledge, 2)
	for _, v := range []*routingActual{r, second} {
		go func(v *routingActual) { <-start; _, k, _ := v.admit(t, v.request); done <- k }(v)
	}
	close(start)
	wins := 0
	for range 2 {
		select {
		case k := <-done:
			if k == platform.Committed {
				wins++
			}
		case <-time.After(8 * time.Second):
			t.Fatal("cross capability physical capacity lock did not complete")
		}
	}
	if wins != 1 {
		t.Fatal("physical capacity1 was spent across different owners/capabilities", wins)
	}
}

func (r *routingActual) admit(t *testing.T, req map[string]any) (map[string]any, platform.CommitKnowledge, error) {
	t.Helper()
	var raw string
	k, e := r.x.f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		return tx.QueryRow(ctx, `SELECT dreamecho_operations.routing_admit_attempt($1)`, performanceCanonical(t, req)).Scan(&raw)
	})
	var result map[string]any
	if e == nil {
		if err := loadHTTPValidator(t).Validate("#/$defs/RoutingAttemptV1", []byte(raw)); err != nil {
			t.Fatal("actual attempt violates canonical wire", err)
		}
		if json.Unmarshal([]byte(raw), &result) != nil {
			t.Fatal("invalid immutable attempt original")
		}
	}
	return result, k, e
}

func TestPerformanceRoutingActualAttemptOriginalConsumesOnceWithoutCustomerFundingMutation(t *testing.T) {
	r := newRoutingActual(t)
	first, k, e := r.admit(t, r.request)
	if k != platform.Committed || e != nil {
		t.Fatal("actual metadata original admission", k, e)
	}
	again, k, e := r.admit(t, r.request)
	if k != platform.Committed || e != nil || performanceCanonical(t, again) != performanceCanonical(t, first) {
		t.Fatal("original replay changed attempt", k, e)
	}
	var attempts, consumes, accounts, ledger, allocations int
	if e := r.x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.performance_attempt_consumptions WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.accounts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.ledger_transactions WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.performance_quota_allocations WHERE tenant_id=$1)`, r.x.f.scope.TenantID).Scan(&attempts, &consumes, &accounts, &ledger, &allocations); e != nil || attempts != 1 || consumes != 1 || accounts+ledger != 0 || allocations != 2 {
		t.Fatal("metadata attempt altered original charge/quota", attempts, consumes, accounts, ledger, allocations, e)
	}
	changed := routingCopy(t, r.request)
	changed["attemptId"] = typed("routeattempt", t.Name()+"different")
	_, k, e = r.admit(t, changed)
	if k != platform.KnownNotCommitted || e == nil {
		t.Fatal("same command key different attempt accepted", k, e)
	}
}

func TestPerformanceRoutingSameOwnerDifferentActualCoreLoginCannotReadAnyAttemptOriginal(t *testing.T) {
	r := newRoutingActual(t)
	_, k, e := r.admit(t, r.request)
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	t.Run("different_actual_login_same_owner", func(t *testing.T) {
		f := newAuthorExecutionFixture(t)
		f.scope = r.x.f.scope
		k, e := f.within(func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			for _, table := range []string{"performance_route_attempts", "performance_attempt_consumptions", "performance_attempt_outcomes", "performance_circuit_events", "performance_circuit_probe_leases"} {
				var n int
				if e := tx.QueryRow(ctx, "SELECT count(*)FROM dreamecho_operations."+table+" WHERE tenant_id=$1", f.scope.TenantID).Scan(&n); e != nil {
					return e
				}
				if n != 0 {
					t.Fatalf("same owner GUC bypassed assigned actual service RLS: %s count=%d", table, n)
				}
			}
			return nil
		})
		if k != platform.Committed || e != nil {
			t.Fatal(k, e)
		}
	})
}

func (r *routingActual) observe(t *testing.T, evidence, knowledge, output string) (map[string]any, platform.CommitKnowledge, error) {
	t.Helper()
	var raw string
	k, e := r.x.f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		return tx.QueryRow(ctx, `SELECT dreamecho_operations.routing_fixture_observe($1,$2,$3,$4,$5,$6,$7,$8)`, r.x.f.scope.TenantID, r.x.f.scope.PrincipalID, r.x.f.scope.Region, r.x.locator.OperationID, r.request["attemptId"], typed("operation", t.Name()+evidence), knowledge, output).Scan(&raw)
	})
	var v map[string]any
	if e == nil {
		if err := loadHTTPValidator(t).Validate("#/$defs/RoutingExecutionEvidenceReceiptV1", []byte(raw)); err != nil {
			t.Fatal("actual evidence violates canonical wire", err)
		}
		if json.Unmarshal([]byte(raw), &v) != nil {
			t.Fatal("evidence JSON")
		}
	}
	return v, k, e
}

func TestPerformanceRoutingUnknownEvidenceNeverFreesCapacityOrCreatesFailureSample(t *testing.T) {
	r := newRoutingActual(t)
	_, k, e := r.admit(t, r.request)
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	first, k, e := r.observe(t, "unknown", "unknown", "unknown")
	if k != platform.Committed || e != nil {
		t.Fatal("actual controlled fixture observation", k, e)
	}
	again, k, e := r.observe(t, "unknown", "unknown", "unknown")
	if k != platform.Committed || e != nil || performanceCanonical(t, first) != performanceCanonical(t, again) {
		t.Fatal("evidence replay changed original verification time", k, e)
	}
	k, e = r.x.f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var count int
		ref := r.registry["reference"].(map[string]any)
		if e := tx.QueryRow(ctx, `SELECT dreamecho_operations.routing_deployment_in_flight($1,$2,$3)`, r.x.f.scope.TenantID, r.x.f.scope.Region, ref["deploymentId"]).Scan(&count); e != nil {
			return e
		}
		if count != 1 {
			t.Fatal("UNKNOWN released physical capacity", count)
		}
		return nil
	})
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	_, k, e = r.observe(t, "unknown", "executed", "complete")
	if k != platform.KnownNotCommitted || e == nil {
		t.Fatal("same evidence ID was relabelled to terminal", k, e)
	}
	var samples int
	var state string
	if e := r.x.f.admin.QueryRow(context.Background(), `SELECT state,jsonb_array_length(failure_samples)FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=$1`, r.x.f.scope.TenantID).Scan(&state, &samples); e != nil || samples != 0 || state != "closed" {
		t.Fatal("unknown promoted to provider failure", state, samples, e)
	}
}

func TestPerformanceRoutingExactOriginalRemainsReadableAfterRegistryRevocation(t *testing.T) {
	r := newRoutingActual(t)
	first, k, e := r.admit(t, r.request)
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	revoked := routingCopy(t, r.registry)
	revoked["active"] = false
	revoked["authorizationVersion"] = 2
	if _, e := r.x.f.admin.Exec(context.Background(), `UPDATE dreamecho_operations.performance_provider_deployments SET active=false,authorization_version=2,registry_json=$2 WHERE tenant_id=$1`, r.x.f.scope.TenantID, performanceCanonical(t, revoked)); e != nil {
		t.Fatal(e)
	}
	again, k, e := r.admit(t, r.request)
	if k != platform.Committed || e != nil || performanceCanonical(t, first) != performanceCanonical(t, again) {
		t.Fatal("fresh registry revocation blocked original-first", k, e)
	}
}

func TestPerformanceRoutingActualRequestRejectsCoherentButWrongTypedMetadataBeforeConsume(t *testing.T) {
	for _, name := range []string{"null_context_hash", "false_manifest_hash", "string_control_counter", "wrong_step_prefix", "null_adapter_key"} {
		t.Run(name, func(t *testing.T) {
			r := newRoutingActual(t)
			req := routingCopy(t, r.request)
			f := req["frozenSelection"].(map[string]any)
			switch name {
			case "null_context_hash":
				f["contextHash"] = nil
			case "false_manifest_hash":
				f["manifestHash"] = false
			case "string_control_counter":
				req["expectedAuthority"].(map[string]any)["operationControlVersion"] = "1"
			case "wrong_step_prefix":
				req["logicalStepId"] = typed("operation", t.Name())
			case "null_adapter_key":
				f["orderedModels"].([]any)[0].(map[string]any)["deployment"].(map[string]any)["adapterKey"] = nil
			}
			_, k, e := r.admit(t, req)
			if k != platform.KnownNotCommitted || e == nil {
				t.Fatal("wrong typed closed metadata consumed an actual attempt", name, k, e)
			}
		})
	}
}

func (r *routingActual) refreshHealth(t *testing.T) {
	t.Helper()
	locks := r.request["healthLocks"].([]any)
	for _, v := range locks {
		h := v.(map[string]any)
		i := h["identity"].(map[string]any)
		var rev, gen int
		if e := r.x.f.admin.QueryRow(context.Background(), `SELECT revision,circuit_generation FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=$1 AND region=$2 AND capability=$3 AND deployment_id=$4`, i["tenantId"], i["region"], i["capability"], i["deploymentId"]).Scan(&rev, &gen); e != nil {
			t.Fatal(e)
		}
		h["expectedRevision"], h["expectedCircuitGeneration"] = rev, gen
	}
}

func (r *routingActual) healthEvent(t *testing.T, evidence, event, classification string) (map[string]any, platform.CommitKnowledge, error) {
	t.Helper()
	var raw string
	k, e := r.x.f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		return tx.QueryRow(ctx, `SELECT dreamecho_operations.routing_fixture_health_event($1,$2,$3,$4,$5,$6,$7)`, r.x.f.scope.TenantID, r.x.f.scope.PrincipalID, r.x.f.scope.Region, r.x.locator.OperationID, typed("operation", t.Name()+evidence), typed("operation", t.Name()+event), classification).Scan(&raw)
	})
	var v map[string]any
	if e == nil {
		if err := loadHTTPValidator(t).Validate("#/$defs/RoutingHealthEventV1", []byte(raw)); err != nil {
			t.Fatal("actual event violates canonical wire", err)
		}
		if json.Unmarshal([]byte(raw), &v) != nil {
			t.Fatal("health event JSON")
		}
	}
	return v, k, e
}

func TestPerformanceRoutingVerifiedFailureIsCountedOnceAndOrdinarySuccessRetainsSamples(t *testing.T) {
	r := newRoutingActual(t)
	_, k, e := r.admit(t, r.request)
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	_, k, e = r.observe(t, "rejected", "rejected_not_executed", "none")
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	first, k, e := r.healthEvent(t, "rejected", "health_failure", "provider_transient_failure")
	if k != platform.Committed || e != nil {
		t.Fatal("verified fixture failure projection", k, e)
	}
	again, k, e := r.healthEvent(t, "rejected", "health_failure", "provider_transient_failure")
	if k != platform.Committed || e != nil || performanceCanonical(t, first) != performanceCanonical(t, again) {
		t.Fatal("duplicate projected a new failure/time", k, e)
	}
	success := routingAdditionalAuthor(t, r, "ordinary_success", "ugc_text")
	success.refreshHealth(t)
	_, k, e = success.admit(t, success.request)
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	_, k, e = success.observe(t, "success", "executed", "complete")
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	_, k, e = success.healthEvent(t, "success", "health_success", "provider_success")
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	var samples, events int
	var state string
	if e := r.x.f.admin.QueryRow(context.Background(), `SELECT state,jsonb_array_length(failure_samples),(SELECT count(*)FROM dreamecho_operations.performance_circuit_events WHERE tenant_id=$1)FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=$1`, r.x.f.scope.TenantID).Scan(&state, &samples, &events); e != nil || state != "closed" || samples != 1 || events != 2 {
		t.Fatal("ordinary success erased verified rolling failures", state, samples, events, e)
	}
}

func routingShortProbePolicy(t *testing.T, r *routingActual) {
	t.Helper()
	f := r.x.f
	k, e := f.within(func(ctx context.Context) error {
		current, e := adapter.NewPerformancePolicyCatalogStore().GetCurrent(ctx, f.scope)
		if e != nil {
			return e
		}
		var definition map[string]any
		if json.Unmarshal(current.DefinitionJSON, &definition) != nil {
			t.Fatal("policy")
		}
		for _, v := range definition["routes"].([]any) {
			route := v.(map[string]any)
			if route["capability"] == "ugc_text" {
				route["failureThreshold"] = 1
				route["cooldownSeconds"] = 1
				route["halfOpenLeaseSeconds"] = 1
			}
		}
		raw, _ := json.Marshal(map[string]any{"definition": definition})
		_, e = core.NewPerformancePolicyCatalogService(adapter.NewPerformancePolicyCatalogStore(), loadHTTPValidator(t)).Update(ctx, f.scope, domain.PerformancePolicyCommand{OperationID: typed("operation", t.Name()+"short_policy"), PolicyID: current.Metadata.PolicyID, IdempotencyKey: "routing_probe_policy_update_01", IfMatch: current.Metadata.ETag, RequestJSON: raw, SessionEpoch: 19, AuthorizationVersion: 1})
		if e != nil {
			return e
		}
		current, e = adapter.NewPerformancePolicyCatalogStore().GetCurrent(ctx, f.scope)
		if e != nil {
			return e
		}
		f.registration.CanonicalConfigurationJSON, f.registration.ConfigurationHash, e = core.AuthorExecutionConfiguration(current, core.NewLocalSyntheticAuthorHandler().Describe(), f.registration.Capabilities, f.registration.OfferKeys)
		if e != nil {
			return e
		}
		tx, _ := platform.Session(ctx)
		_, e = tx.Exec(ctx, `UPDATE dreamecho_operations.author_execution_services SET is_current=false WHERE region=$1 AND service_key=$2 AND is_current`, f.scope.Region, f.registration.ServiceKey)
		return e
	})
	if k != platform.Committed || e != nil {
		t.Fatal("actual operator short-window policy", k, e)
	}
	f.registration.Version++
	f.register()
}

func routingCapacityRevision(t *testing.T, r *routingActual, capacity int) {
	t.Helper()
	old := routingCopy(t, r.registry)
	old["authorizationVersion"] = 2
	old["isCurrent"] = false
	if _, e := r.x.f.admin.Exec(context.Background(), `UPDATE dreamecho_operations.performance_provider_deployments SET is_current=false,authorization_version=2,registry_json=$2 WHERE tenant_id=$1 AND is_current`, r.x.f.scope.TenantID, performanceCanonical(t, old)); e != nil {
		t.Fatal(e)
	}
	next := routingCopy(t, r.registry)
	next["reference"].(map[string]any)["revision"] = 2
	next["authorizationVersion"] = 2
	next["maxInFlight"] = capacity
	routingRegistryHash(t, next)
	if e := routingInsertRegistry(t, r.x.f, next); e != nil {
		t.Fatal(e)
	}
	result, e := r.x.f.admin.Exec(context.Background(), `UPDATE dreamecho_operations.provider_physical_roots SET max_in_flight=$4,capacity_revision=capacity_revision+1,audit_operation_id=$5,audit_hash=$6 WHERE tenant_id=$1 AND region=$2 AND physical_binding_hash=$3`, r.x.f.scope.TenantID, r.x.f.scope.Region, next["physicalBindingHash"], capacity, typed("operation", t.Name()+"physical_capacity_revision"), digest("audited physical capacity revision "+t.Name()))
	if e != nil || result.RowsAffected() != 1 {
		t.Fatal("audited physical capacity revision", e)
	}
	r.registry = next
}

func TestPerformanceRoutingConcurrentProbeUnknownCannotExpireIntoASecondProbe(t *testing.T) {
	r := newRoutingActual(t)
	routingShortProbePolicy(t, r)
	routingCapacityRevision(t, r, 8)
	failed := routingAdditionalAuthor(t, r, "probe_trigger", "ugc_text")
	failed.refreshHealth(t)
	_, k, e := failed.admit(t, failed.request)
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	_, k, e = failed.observe(t, "trigger_failure", "rejected_not_executed", "none")
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	_, k, e = failed.healthEvent(t, "trigger_failure", "trigger_event", "provider_transient_failure")
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	var until time.Time
	var state string
	var triggerCount int
	if e := r.x.f.admin.QueryRow(context.Background(), `SELECT state,(incident->>'cooldownUntil')::timestamptz,jsonb_array_length(incident->'triggerSamples')FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=$1`, r.x.f.scope.TenantID).Scan(&state, &until, &triggerCount); e != nil || state != "open" || triggerCount != 1 {
		t.Fatal("exact triggering samples/incident missing", state, triggerCount, e)
	}
	left := routingAdditionalAuthor(t, r, "probe_left", "ugc_text")
	right := routingAdditionalAuthor(t, r, "probe_right", "ugc_text")
	if delay := time.Until(until) + 20*time.Millisecond; delay > 0 {
		time.Sleep(delay)
	}
	left.refreshHealth(t)
	right.refreshHealth(t)
	type result struct {
		r *routingActual
		k platform.CommitKnowledge
		e error
	}
	start := make(chan struct{})
	done := make(chan result, 2)
	for _, v := range []*routingActual{left, right} {
		go func(v *routingActual) { <-start; _, k, e := v.admit(t, v.request); done <- result{v, k, e} }(v)
	}
	close(start)
	var winner *routingActual
	wins := 0
	for range 2 {
		select {
		case v := <-done:
			if v.k == platform.Committed {
				winner = v.r
				wins++
			}
		case <-time.After(8 * time.Second):
			t.Fatal("concurrent shared probe did not finish")
		}
	}
	if wins != 1 {
		t.Fatal("more than one current-generation shared probe", wins)
	}
	if e := r.x.f.admin.QueryRow(context.Background(), `SELECT state FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=$1`, r.x.f.scope.TenantID).Scan(&state); e != nil || state != "half_open" {
		t.Fatal("probe/health did not commit together", state, e)
	}
	_, k, e = winner.observe(t, "probe_unknown", "unknown", "unknown")
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	_, k, e = winner.healthEvent(t, "probe_unknown", "probe_pending_event", "provider_outcome_unknown")
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	time.Sleep(1100 * time.Millisecond)
	late := routingAdditionalAuthor(t, r, "probe_after_expiry", "ugc_text")
	late.refreshHealth(t)
	_, k, e = late.admit(t, late.request)
	if k != platform.KnownNotCommitted || e == nil {
		t.Fatal("expired consumed UNKNOWN probe was reclaimed", k, e)
	}
	_, k, e = winner.observe(t, "probe_final_success", "executed", "complete")
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	_, k, e = winner.healthEvent(t, "probe_final_success", "probe_success_event", "provider_success")
	if k != platform.Committed || e != nil {
		t.Fatal("exact late original could not close probe", k, e)
	}
	var samples, pending int
	var generation int
	if e := r.x.f.admin.QueryRow(context.Background(), `SELECT state,circuit_generation,jsonb_array_length(failure_samples),(SELECT count(*)FROM dreamecho_operations.performance_circuit_probe_leases WHERE tenant_id=$1 AND state='consumed_pending')FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=$1`, r.x.f.scope.TenantID).Scan(&state, &generation, &samples, &pending); e != nil || state != "closed" || generation != 3 || samples+pending != 0 {
		t.Fatal("exact current probe success did not start clean generation", state, generation, samples, pending, e)
	}
}

func TestPerformanceRoutingPartialAttemptCannotCommitWithoutConsumptionClosure(t *testing.T) {
	r := newRoutingActual(t)
	var row string
	sentinel := errors.New("review-only rollback, no metadata authority escapes")
	k, e := r.x.f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var original string
		if e := tx.QueryRow(ctx, `SELECT dreamecho_operations.routing_admit_attempt($1)`, performanceCanonical(t, r.request)).Scan(&original); e != nil {
			return e
		}
		if e := tx.QueryRow(ctx, `SELECT to_jsonb(a)::text FROM dreamecho_operations.performance_route_attempts a WHERE tenant_id=$1 AND operation_id=$2`, r.x.f.scope.TenantID, r.x.locator.OperationID).Scan(&row); e != nil {
			return e
		}
		return sentinel
	})
	if k != platform.KnownNotCommitted || !errors.Is(e, sentinel) {
		t.Fatal("capture of valid rolled-back metadata", k, e)
	}
	inserted := false
	k, e = r.x.f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `SELECT set_config('dreamecho.routing.request',$1,true)`, performanceCanonical(t, r.request)); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_route_attempts SELECT(jsonb_populate_record(NULL::dreamecho_operations.performance_route_attempts,$1::jsonb||jsonb_build_object('creation_xid',pg_current_xact_id()))).*`, row); e != nil {
			return e
		}
		inserted = true
		return nil
	})
	if !inserted || k != platform.KnownNotCommitted || e == nil {
		t.Fatal("partial immutable attempt committed without exact same-XID consumption", inserted, k, e)
	}
}

func TestPerformanceRoutingDelayedFailureKeepsFirstDBClockAndOldGenerationCannotCloseIncident(t *testing.T) {
	r := newRoutingActual(t)
	_, k, e := r.admit(t, r.request)
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	routingShortProbePolicy(t, r)
	routingCapacityRevision(t, r, 8)
	failure := routingAdditionalAuthor(t, r, "delayed_failure", "ugc_text")
	failure.refreshHealth(t)
	_, k, e = failure.admit(t, failure.request)
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	_, k, e = failure.observe(t, "delayed_evidence", "rejected_not_executed", "none")
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	var first time.Time
	if e := r.x.f.admin.QueryRow(context.Background(), `SELECT first_verified_at FROM dreamecho_operations.performance_attempt_outcomes WHERE tenant_id=$1 AND operation_id=$2`, r.x.f.scope.TenantID, failure.x.locator.OperationID).Scan(&first); e != nil {
		t.Fatal(e)
	}
	time.Sleep(1100 * time.Millisecond)
	before, k, e := failure.healthEvent(t, "delayed_evidence", "delayed_event", "provider_transient_failure")
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	var until, opened time.Time
	var generation, revision int
	if e := r.x.f.admin.QueryRow(context.Background(), `SELECT(incident->>'cooldownUntil')::timestamptz,(incident->>'openedAt')::timestamptz,circuit_generation,revision FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=$1`, r.x.f.scope.TenantID).Scan(&until, &opened, &generation, &revision); e != nil || !until.Equal(first.Add(time.Second)) || until.After(opened) || generation != 2 {
		t.Fatal("delayed projection refreshed immutable failure cooldown", first, until, opened, generation, e)
	}
	_, k, e = r.observe(t, "old_generation_success", "executed", "complete")
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	_, k, e = r.healthEvent(t, "old_generation_success", "late_old_success", "provider_success")
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	after, k, e := failure.healthEvent(t, "delayed_evidence", "delayed_event", "provider_transient_failure")
	if k != platform.Committed || e != nil || performanceCanonical(t, before) != performanceCanonical(t, after) {
		t.Fatal("late replay changed trigger original", k, e)
	}
	var state string
	var gotRevision int
	if e := r.x.f.admin.QueryRow(context.Background(), `SELECT state,revision FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=$1`, r.x.f.scope.TenantID).Scan(&state, &gotRevision); e != nil || state != "open" || gotRevision != revision {
		t.Fatal("old-generation success modified newer shared incident", state, gotRevision, revision, e)
	}
}

func TestPerformanceRoutingActualCommitAcknowledgementLossRetainsOneReadOnlyOriginal(t *testing.T) {
	r := newRoutingActual(t)
	cfg := r.x.f.execution.Config().Copy()
	address, dropped := policyDropCommitReply(t, cfg.ConnConfig.Host, cfg.ConnConfig.Port)
	host, portText, e := net.SplitHostPort(address)
	if e != nil {
		t.Fatal(e)
	}
	port, e := strconv.ParseUint(portText, 10, 16)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.Host = host
	cfg.ConnConfig.Port = uint16(port)
	cfg.MaxConns = 1
	pool, e := pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	manager, e := platform.NewManager(pool, platform.Options{LockTimeout: time.Second, StatementTimeout: 3 * time.Second, TransactionTimeout: 4 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	request := routingCopy(t, r.request)
	delete(request, "commandIdempotencyKey")
	fp := performanceHash(performanceCanonical(t, map[string]any{"kind": "dreamecho.operations.routing_attempt.admit.v1", "request": request}))
	query := map[string]any{"schemaVersion": "1", "ownerScopeHash": r.request["anchor"].(map[string]any)["ownerScopeHash"], "operationId": r.x.locator.OperationID, "commandIdempotencyKey": r.request["commandIdempotencyKey"], "attemptId": r.request["attemptId"], "requestFingerprint": fp}
	calls := 0
	k, e := manager.Within(context.Background(), platform.Scope{TenantID: r.x.f.scope.TenantID, PrincipalID: r.x.f.scope.PrincipalID, Region: r.x.f.scope.Region}, func(ctx context.Context) error {
		calls++
		tx, _ := platform.Session(ctx)
		var raw string
		return tx.QueryRow(ctx, `SELECT dreamecho_operations.routing_admit_attempt($1)`, performanceCanonical(t, r.request)).Scan(&raw)
	})
	if k != platform.UnknownCommit || calls != 1 {
		t.Fatal("actual routing COMMIT loss did not remain unknown without replay", k, calls, e)
	}
	select {
	case <-dropped:
	case <-time.After(time.Second):
		t.Fatal("actual PostgreSQL commit reply not lost")
	}
	var original string
	k, e = r.x.f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		return tx.QueryRow(ctx, `SELECT dreamecho_operations.routing_attempt_original($1,$2,$3,$4::jsonb)`, r.x.f.scope.TenantID, r.x.f.scope.PrincipalID, r.x.f.scope.Region, performanceCanonical(t, query)).Scan(&original)
	})
	if k != platform.Committed || e != nil || original == "" {
		t.Fatal("explicit exact readonly recovery did not locate one original", k, e)
	}
	var attempts, consumes, external, provider int
	if e := r.x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.performance_attempt_consumptions WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1)`, r.x.f.scope.TenantID).Scan(&attempts, &consumes, &external, &provider); e != nil || attempts != 1 || consumes != 1 || external+provider != 0 {
		t.Fatal("unknown reply generated duplicate metadata or external dispatch", attempts, consumes, external, provider, e)
	}
}

func TestPerformanceRoutingMalformedFixtureProofCannotResolveUnknownCapacity(t *testing.T) {
	for _, field := range []string{"responseHash", "observedAt", "exclusionId"} {
		t.Run(field, func(t *testing.T) {
			r := newRoutingActual(t)
			_, k, e := r.admit(t, r.request)
			if k != platform.Committed || e != nil {
				t.Fatal(k, e)
			}
			_, k, e = r.observe(t, "unknown", "unknown", "unknown")
			if k != platform.Committed || e != nil {
				t.Fatal(k, e)
			}
			kind, output := "executed", "complete"
			if field == "exclusionId" {
				kind, output = "not_sent", "none"
			}
			var rowJSON string
			sentinel := errors.New("rollback controlled terminal fixture")
			k, e = r.x.f.within(func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				var raw string
				if e := tx.QueryRow(ctx, `SELECT dreamecho_operations.routing_fixture_observe($1,$2,$3,$4,$5,$6,$7,$8)`, r.x.f.scope.TenantID, r.x.f.scope.PrincipalID, r.x.f.scope.Region, r.x.locator.OperationID, r.request["attemptId"], typed("operation", t.Name()+"candidate"), kind, output).Scan(&raw); e != nil {
					return e
				}
				if e := tx.QueryRow(ctx, `SELECT to_jsonb(e)::text FROM dreamecho_operations.performance_attempt_outcomes e WHERE tenant_id=$1 AND operation_id=$2 AND evidence_id=$3`, r.x.f.scope.TenantID, r.x.locator.OperationID, typed("operation", t.Name()+"candidate")).Scan(&rowJSON); e != nil {
					return e
				}
				return sentinel
			})
			if k != platform.KnownNotCommitted || !errors.Is(e, sentinel) {
				t.Fatal(k, e)
			}
			var row, receipt map[string]any
			if json.Unmarshal([]byte(rowJSON), &row) != nil || json.Unmarshal([]byte(row["evidence_json"].(string)), &receipt) != nil {
				t.Fatal("fixture proof capture")
			}
			body := receipt["body"].(map[string]any)
			body["evidence"].(map[string]any)["proof"].(map[string]any)[field] = nil
			hash := performanceHash(performanceCanonical(t, map[string]any{"kind": "dreamecho.operations.routing_execution_evidence.v1", "body": body}))
			receipt["contentHash"] = hash
			row["evidence_hash"], row["evidence_json"] = hash, performanceCanonical(t, receipt)
			raw, _ := json.Marshal(row)
			k, e = r.x.f.within(func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				if _, e := tx.Exec(ctx, `SELECT set_config('dreamecho.routing.request',$1,true)`, performanceCanonical(t, r.request)); e != nil {
					return e
				}
				_, e := tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_attempt_outcomes SELECT(jsonb_populate_record(NULL::dreamecho_operations.performance_attempt_outcomes,$1::jsonb||jsonb_build_object('creation_xid',pg_current_xact_id()))).*`, string(raw))
				return e
			})
			if k != platform.KnownNotCommitted || e == nil {
				t.Fatal("malformed typed fixture proof freed unresolved capacity", field, k, e)
			}
		})
	}
}

func TestPerformanceRoutingRepeatedKnownTerminalKeepsFirstEligibleCallClock(t *testing.T) {
	r := newRoutingActual(t)
	if _, k, e := r.admit(t, r.request); k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	unknown, k, e := r.observe(t, "prior_unknown", "unknown", "unknown")
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	unknownClock := unknown["body"].(map[string]any)["recordedAt"].(string)
	first, k, e := r.observe(t, "first_known_failure", "rejected_not_executed", "none")
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	firstClock := first["body"].(map[string]any)["recordedAt"].(string)
	time.Sleep(20 * time.Millisecond)
	second, k, e := r.observe(t, "repeated_known_failure", "rejected_not_executed", "none")
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	secondClock := second["body"].(map[string]any)["recordedAt"].(string)
	if firstClock == secondClock || firstClock == unknownClock {
		t.Fatal("test requires distinct real DB observation clocks")
	}
	event, k, e := r.healthEvent(t, "repeated_known_failure", "project_second_first", "provider_transient_failure")
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	if event["firstVerifiedAt"] != firstClock {
		t.Fatal("same actual call got a new failure clock from later evidence or UNKNOWN", unknownClock, firstClock, secondClock, event["firstVerifiedAt"])
	}
	if _, k, e := r.healthEvent(t, "first_known_failure", "project_first_later", "provider_transient_failure"); k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	var samples int
	var sampleClock string
	if e := r.x.f.admin.QueryRow(context.Background(), `SELECT jsonb_array_length(failure_samples),failure_samples->0->>'firstVerifiedAt'FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=$1`, r.x.f.scope.TenantID).Scan(&samples, &sampleClock); e != nil || samples != 1 || sampleClock != firstClock {
		t.Fatal("duplicate call sample did not retain first eligible verification", samples, sampleClock, firstClock, e)
	}
}

func TestPerformanceRoutingWrongEvidenceIdentityCannotEnterPermanentHealthProof(t *testing.T) {
	r := newRoutingActual(t)
	if _, k, e := r.admit(t, r.request); k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	k, e := r.x.f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var raw string
		return tx.QueryRow(ctx, `SELECT dreamecho_operations.routing_fixture_observe($1,$2,$3,$4,$5,$6,'rejected_not_executed','none')`, r.x.f.scope.TenantID, r.x.f.scope.PrincipalID, r.x.f.scope.Region, r.x.locator.OperationID, r.request["attemptId"], typed("writer", t.Name()+"not_an_evidence_operation")).Scan(&raw)
	})
	if k != platform.KnownNotCommitted || e == nil {
		t.Fatal("wrong typed evidence identity committed permanent metadata", k, e)
	}
	var outcomes, events int
	if e := r.x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_operations.performance_attempt_outcomes WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.performance_circuit_events WHERE tenant_id=$1)`, r.x.f.scope.TenantID).Scan(&outcomes, &events); e != nil || outcomes+events != 0 {
		t.Fatal("invalid evidence left a permanent proof or health sample", outcomes, events, e)
	}
}
