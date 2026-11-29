//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func TestCoreRoutingServiceConstructorUsesActualAssignedSessionAndStoredOriginal(t *testing.T) {
	parentDSN := os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL")
	store, err := adapter.NewPerformanceRoutingStore(adapter.PerformanceRoutingStoreConfig{Validator: loadHTTPValidator(t), FixtureAdapter: core.NewDevelopmentRoutingFixtureFactory().Describe()})
	if err != nil || store == nil {
		t.Fatal("explicit installed development adapter", err)
	}
	f := newRoutingServiceFixture(t, "0")
	if _, err := store.ReadRoutingClock(context.Background()); err == nil {
		t.Fatal("routing store accepted a context without the actual caller session")
	}
	first := f.admit(t)
	if !first.CreatedInThisTransaction {
		t.Fatal("actual stored creation XID missing")
	}
	again := f.admit(t)
	if again.CreatedInThisTransaction || !routingServiceSameJSON(t, first.Original, again.Original) {
		t.Fatal("exact original replay changed persisted fact")
	}
	changed := routingCopy(t, f.actual.request)
	changed["providerIdempotencyKey"] = "routing_conflicting_provider_key_01"
	v, e := f.service.Admit(context.Background(), f.authority, []byte(performanceCanonical(t, changed)))
	if e == nil || v.Knowledge != domain.KnownNotCommitted || v.Original != nil || v.CreatedInThisTransaction {
		t.Fatal("same command with a different exact fingerprint escaped", v.Knowledge, e)
	}
	read, e := f.service.InspectOriginal(context.Background(), f.authority, first.OriginalQuery)
	if e != nil || read.Knowledge != domain.Committed || read.Result == nil || read.Result.Kind != "located" || !routingServiceSameJSON(t, first.Original, read.Result.Original) {
		t.Fatal("explicit readonly original", read.Knowledge, e)
	}
	f.assertRoutingRows(t, 1, 1)
	t.Run("same_xid_append_audit", func(t *testing.T) {
		t.Setenv("DREAMECHO_CORE_TEST_DATABASE_URL", parentDSN)
		g := newRoutingServiceFixture(t, "0")
		prepared := domain.PreparedRoutingAttempt{Authority: domain.RoutingAdmissionAuthority{RoutingOriginalAuthority: g.authority, Request: g.request}, CanonicalRequestJSON: g.raw}
		var first, second domain.StoredRoutingAttempt
		k, e := g.actual.x.f.within(func(ctx context.Context) error {
			var e error
			first, e = g.store.AppendRoutingAttempt(ctx, prepared)
			if e != nil {
				return e
			}
			second, e = g.store.AppendRoutingAttempt(ctx, prepared)
			return e
		})
		if e != nil || k != platform.Committed || !first.CreatedInThisTransaction || !second.CreatedInThisTransaction || !routingServiceSameJSON(t, first.Original, second.Original) {
			t.Fatal("same actual creation XID is an audit fact on both appends, not insertion permission", k, e)
		}
		k, e = g.actual.x.f.within(func(ctx context.Context) error {
			var e error
			second, e = g.store.AppendRoutingAttempt(ctx, prepared)
			return e
		})
		if e != nil || k != platform.Committed || second.CreatedInThisTransaction {
			t.Fatal("later actual transaction inherited creation XID audit", k, e)
		}
		g.assertRoutingRows(t, 1, 1)
	})
}

func TestCoreRoutingServiceConcurrentSameCommandHasOneOriginal(t *testing.T) {
	f := newRoutingServiceFixture(t, "0")
	type answer struct {
		out core.RoutingAdmissionOutcome
		err error
	}
	start := make(chan struct{})
	done := make(chan answer, 2)
	for range 2 {
		go func() {
			<-start
			out, e := f.service.Admit(context.Background(), f.authority, f.raw)
			done <- answer{out, e}
		}()
	}
	close(start)
	created := 0
	var hash string
	for range 2 {
		select {
		case a := <-done:
			if a.err != nil || a.out.Knowledge != domain.Committed || a.out.Original == nil {
				t.Fatal("same actual command race", a.out.Knowledge, a.err)
			}
			if a.out.CreatedInThisTransaction {
				created++
			}
			if hash != "" && hash != a.out.Original.ContentHash {
				t.Fatal("race split immutable original")
			}
			hash = a.out.Original.ContentHash
		case <-time.After(10 * time.Second):
			t.Fatal("same-key lock order stalled")
		}
	}
	if created != 1 {
		t.Fatal("creation XID must belong to exactly one of the two actual transactions", created)
	}
	f.assertRoutingRows(t, 1, 1)
}

func TestCoreRoutingServiceHistoricalOriginalSurvivesAuthorityAndRegistryRevocation(t *testing.T) {
	f := newRoutingServiceFixture(t, "0")
	first := f.admit(t)
	revoked := routingCopy(t, f.actual.registry)
	revoked["active"], revoked["authorizationVersion"] = false, 2
	if _, e := f.actual.x.f.admin.Exec(context.Background(), `UPDATE dreamecho_operations.performance_provider_deployments SET active=false,authorization_version=2,registry_json=$2 WHERE tenant_id=$1`, f.authority.Scope.TenantID, performanceCanonical(t, revoked)); e != nil {
		t.Fatal(e)
	}
	if k, e := f.actual.x.f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_operations.author_execution_services SET active=false,authorization_version=authorization_version+1 WHERE region=$1`, f.authority.Scope.Region)
		return e
	}); k != platform.Committed || e != nil {
		t.Fatal("actual operator revokes current local configuration", k, e)
	}
	for _, sql := range []string{`UPDATE dreamecho_identity.session_controls SET active=false WHERE region=$1`, `UPDATE dreamecho_operations.authority_continuity SET ready=false WHERE region=$1`} {
		if _, e := f.actual.x.f.admin.Exec(context.Background(), sql, f.authority.Scope.Region); e != nil {
			t.Fatal(e)
		}
	}
	actual := f.authority
	actual.Authority.WriterEvidenceHash = digest("current authority deliberately unavailable")
	again, e := f.service.Admit(context.Background(), actual, f.raw)
	if e != nil || again.Knowledge != domain.Committed || again.Original == nil || again.CreatedInThisTransaction || !routingServiceSameJSON(t, first.Original, again.Original) {
		t.Fatal("historical original was incorrectly gated by fresh writer/configuration/session", again.Knowledge, e)
	}
	current, e := f.service.ReadCurrent(context.Background(), actual, first.OriginalQuery)
	if e != nil || current.Knowledge != domain.Committed || current.Current == nil || current.Current.Cost.State != "unknown" || current.Current.Cost.ActualUnits != nil {
		t.Fatal("historical current metadata read required live writer", current.Knowledge, e)
	}
	reader := domain.RoutingOriginalAuthority{Scope: f.authority.Scope, Anchor: domain.RoutingOperationAnchor{OperationID: f.authority.Anchor.OperationID}}
	minimal, e := f.service.InspectOriginal(context.Background(), reader, first.OriginalQuery)
	if e != nil || minimal.Knowledge != domain.Committed || minimal.Result == nil || minimal.Result.Kind != "located" || !routingServiceSameJSON(t, first.Original, minimal.Result.Original) {
		t.Errorf("assigned reader scope and exact query must recover original without source/admission/current writer metadata: knowledge=%s error=%v", minimal.Knowledge, e)
	}
	minimalCurrent, e := f.service.ReadCurrent(context.Background(), reader, first.OriginalQuery)
	if e != nil || minimalCurrent.Knowledge != domain.Committed || minimalCurrent.Current == nil || !routingServiceSameJSON(t, current.Current.Original, minimalCurrent.Current.Original) || !routingServiceSameJSON(t, current.Current.Cost, minimalCurrent.Current.Cost) || !routingServiceSameJSON(t, current.Current.ExecutionObservation, minimalCurrent.Current.ExecutionObservation) || current.Current.RecoveryState != minimalCurrent.Current.RecoveryState {
		t.Errorf("assigned reader scope and exact query must recover current without source/admission/current writer metadata: knowledge=%s error=%v", minimalCurrent.Knowledge, e)
	}
	for _, kind := range []string{"foreign_scope", "conflicting_query"} {
		denied := reader
		query := first.OriginalQuery
		if kind == "foreign_scope" {
			denied.Scope.PrincipalID = typed("principal", t.Name()+"not_the_owner")
		} else {
			query.RequestFingerprint = digest("different exact original query fingerprint")
		}
		v, e := f.service.InspectOriginal(context.Background(), denied, query)
		if e == nil || v.Knowledge != domain.KnownNotCommitted || v.Result != nil {
			t.Errorf("minimal reader must still reject %s original: knowledge=%s error=%v", kind, v.Knowledge, e)
		}
		c, e := f.service.ReadCurrent(context.Background(), denied, query)
		if e == nil || c.Knowledge != domain.KnownNotCommitted || c.Current != nil {
			t.Errorf("minimal reader must still reject %s current: knowledge=%s error=%v", kind, c.Knowledge, e)
		}
	}
	t.Run("post_lock_peer_original", func(t *testing.T) {
		peer := domain.RoutingAdmissionAuthority{RoutingOriginalAuthority: reader, Request: f.request}
		peer.Authority.WriterEvidenceHash = digest("changed current writer after exact peer commit")
		var locked domain.LockedRoutingOperation
		k, e := f.actual.x.f.within(func(ctx context.Context) error {
			var e error
			locked, e = f.store.LockRoutingAttemptPrefix(ctx, peer)
			return e
		})
		if e != nil || k != platform.Committed || locked.Original.Kind != "located" || locked.Original.Original == nil || !routingServiceSameJSON(t, first.Original, locked.Original.Original) {
			t.Errorf("prefix must return exact peer original before fresh authority/task/config/registry requirements: knowledge=%s error=%v", k, e)
		}
		fresh := peer
		fresh.Request = domain.CloneRoutingAdmissionRequest(peer.Request)
		fresh.Request.CommandIdempotencyKey = "routing_missing_peer_still_requires_fresh_writer_01"
		fresh.Request.AttemptID = domain.RoutingAttemptID(typed("routeattempt", t.Name()+"not_committed"))
		k, e = f.actual.x.f.within(func(ctx context.Context) error { _, e := f.store.LockRoutingAttemptPrefix(ctx, fresh); return e })
		if e == nil || k != platform.KnownNotCommitted {
			t.Errorf("absent peer original must retain complete fresh writer binding: knowledge=%s error=%v", k, e)
		}
	})
	f.assertRoutingRows(t, 1, 1)
}

func TestCoreRoutingServicePhysicalCapacityIsSharedAcrossAuthorsAndCapabilities(t *testing.T) {
	f := newRoutingServiceFixture(t, "0")
	f.admit(t)
	second := routingServiceForActual(t, routingSecondAuthorTags(t, f.actual), nil)
	if second.authority.Scope.PrincipalID == f.authority.Scope.PrincipalID || second.request.FrozenSelection.Capability == f.request.FrozenSelection.Capability {
		t.Fatal("requires two actual authors and capabilities")
	}
	v, e := second.service.Admit(context.Background(), second.authority, second.raw)
	if e == nil || v.Knowledge != domain.KnownNotCommitted || v.Original != nil || v.CreatedInThisTransaction {
		t.Fatal("shared physical unresolved capacity was reset by capability/owner", v.Knowledge, e)
	}
	f.assertRoutingRows(t, 1, 1)
}

func TestCoreRoutingServiceRejectsInvalidThirdCandidateBeforePrimarySelection(t *testing.T) {
	f := newRoutingServiceThreeCandidateFixture(t)
	if len(f.request.FrozenSelection.OrderedModels) != 3 {
		t.Fatal("requires actual accepted three-candidate route")
	}
	third := f.request.FrozenSelection.OrderedModels[2].Deployment.Deployment
	var registry map[string]any
	raw, e := json.Marshal(third)
	if e != nil || json.Unmarshal(raw, &registry) != nil {
		t.Fatal("third actual registry")
	}
	registry["active"], registry["authorizationVersion"] = false, 2
	if _, e := f.actual.x.f.admin.Exec(context.Background(), `UPDATE dreamecho_operations.performance_provider_deployments SET active=false,authorization_version=2,registry_json=$4 WHERE tenant_id=$1 AND region=$2 AND deployment_id=$3`, f.authority.Scope.TenantID, f.authority.Scope.Region, string(third.Reference.DeploymentID), performanceCanonical(t, registry)); e != nil {
		t.Fatal(e)
	}
	// The captured frozen bytes still describe the previously valid third row;
	// a healthy primary cannot short-circuit verification of the actual whole set.
	out, e := f.service.Admit(context.Background(), f.authority, f.raw)
	if e == nil || out.Knowledge != domain.KnownNotCommitted || out.Original != nil || out.CreatedInThisTransaction {
		t.Fatal("invalid actual third candidate bypassed whole-set validation", out.Knowledge, e)
	}
	f.assertRoutingRows(t, 0, 0)
}

func TestCoreRoutingServiceEvidenceAndEventReplayPreserveActualClocksAndProjection(t *testing.T) {
	f := newRoutingServiceFixture(t, "0")
	attempt := f.admit(t)
	first := f.evidence(t, attempt.OriginalQuery, "first", "executed_complete")
	again := f.evidence(t, attempt.OriginalQuery, "first", "executed_complete")
	if !routingServiceSameJSON(t, first.Receipt, again.Receipt) || !routingServiceSameJSON(t, first.Health, again.Health) {
		t.Fatal("evidence/event replay changed immutable timestamp/hash or projected twice")
	}
	var raw, recorded, eventRaw string
	var events, samples int
	e := f.actual.x.f.admin.QueryRow(context.Background(), `SELECT o.evidence_json,o.evidence_json::jsonb->'body'->>'recordedAt',e.event_json,(SELECT count(*) FROM dreamecho_operations.performance_circuit_events WHERE tenant_id=$1),jsonb_array_length(c.failure_samples) FROM dreamecho_operations.performance_attempt_outcomes o JOIN dreamecho_operations.performance_circuit_events e USING(tenant_id,principal_id,region,operation_id,evidence_id) JOIN dreamecho_operations.performance_circuit_controls c ON c.tenant_id=o.tenant_id AND c.region=o.region WHERE o.tenant_id=$1`, f.authority.Scope.TenantID).Scan(&raw, &recorded, &eventRaw, &events, &samples)
	if e != nil || recorded != first.Receipt.Body.RecordedAt || events != 1 || samples != 0 || performanceCanonical(t, first.Receipt) != raw {
		t.Fatal("actual stored evidence/event/health differs from released facts", recorded, events, samples, e)
	}
	var event domain.RoutingHealthEvent
	if e := json.Unmarshal([]byte(eventRaw), &event); e != nil || event.FirstVerifiedAt != recorded {
		t.Fatal("first verified server clock not preserved", e)
	}
	conflict, e := f.service.RecordFixtureEvidence(context.Background(), f.authority, core.RoutingFixtureEvidenceCommand{OriginalQuery: attempt.OriginalQuery, EvidenceID: first.EvidenceID, EventID: first.EventID, Scenario: "rejected_not_executed"})
	if e == nil || conflict.Knowledge != domain.KnownNotCommitted || conflict.Receipt != nil || conflict.Health != nil {
		t.Fatal("same evidence/event was relabelled", conflict.Knowledge, e)
	}
	f.evidence(t, attempt.OriginalQuery, "later_unknown", "unknown_partial")
	current, e := f.service.ReadCurrent(context.Background(), f.authority, attempt.OriginalQuery)
	if e != nil || current.Current == nil || current.Current.ExecutionObservation.LatestEvidence == nil || current.Current.ExecutionObservation.LatestEvidence.ContentHash != first.Receipt.ContentHash || current.Current.Cost.State != "unknown" || current.Current.Cost.Currency != "USD" {
		t.Fatal("later unknown replaced a verified terminal or invented actual supplier cost", e)
	}
	f.assertRoutingRows(t, 1, 1)
}

func TestCoreRoutingServiceZeroAndPaidAcceptedSnapshotsRemainUnchanged(t *testing.T) {
	for _, price := range []string{"0", "7"} {
		t.Run(price, func(t *testing.T) {
			f := newRoutingServiceFixture(t, price)
			before := f.protectedSnapshot(t)
			var accounts int
			if e := f.actual.x.f.admin.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_commerce.accounts WHERE tenant_id=$1`, f.authority.Scope.TenantID).Scan(&accounts); e != nil || (price == "0" && accounts != 0) || (price == "7" && accounts == 0) {
				t.Fatal("real absent-wallet zero / paid hold fixture", price, accounts, e)
			}
			if price == "7" {
				var held, captured string
				if e := f.actual.x.f.admin.QueryRow(context.Background(), `SELECT held_units::text,captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND operation_id=$2`, f.authority.Scope.TenantID, f.authority.Anchor.OperationID).Scan(&held, &captured); e != nil || held != "7" || captured != "0" {
					t.Fatal("actual paid admission must have its original seven-unit hold", held, captured, e)
				}
			}
			out := f.admit(t)
			f.evidence(t, out.OriginalQuery, "zero_send", "zero_send_timeout")
			f.service.ReadCurrent(context.Background(), f.authority, out.OriginalQuery)
			after := f.protectedSnapshot(t)
			if !reflect.DeepEqual(before, after) {
				for table, v := range before {
					if after[table] != v {
						t.Errorf("routing mutated protected money/quota/task/source table %s", table)
					}
				}
			}
			f.assertRoutingRows(t, 1, 1)
		})
	}
}

func TestCoreRoutingServiceUnknownProbeRemainsConsumedPastTTL(t *testing.T) {
	base := newRoutingServiceFixture(t, "0")
	routingShortProbePolicy(t, base.actual)
	routingCapacityRevision(t, base.actual, 8)
	failed := routingServiceForActual(t, routingAdditionalAuthor(t, base.actual, "short_window_failure", "ugc_text"), nil)
	failed.actual.refreshHealth(t)
	failed = routingServiceForActual(t, failed.actual, nil)
	first := failed.admit(t)
	opened := failed.evidence(t, first.OriginalQuery, "opens", "rejected_not_executed")
	if opened.Health.State != "open" || opened.Health.Incident == nil || len(opened.Health.Incident.TriggerSamples) != 1 || len(opened.Health.FailureSamples) != 0 {
		t.Fatal("actual verified failure did not open its one-sample incident", opened.Health.State, opened.Health.Incident, len(opened.Health.FailureSamples), failed.request.FrozenSelection.Route.FailureThreshold)
	}
	var sqlOpened, sqlUntil string
	if e := base.actual.x.f.admin.QueryRow(context.Background(), `SELECT incident->>'openedAt',incident->>'cooldownUntil' FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=$1 AND capability='ugc_text'`, base.authority.Scope.TenantID).Scan(&sqlOpened, &sqlUntil); e != nil || sqlOpened != opened.Health.Incident.OpenedAt || sqlUntil != opened.Health.Incident.CooldownUntil {
		t.Fatal("derived incident/server clock agreement", sqlOpened, sqlUntil, e)
	}
	time.Sleep(1100 * time.Millisecond)
	probeActual := routingAdditionalAuthor(t, base.actual, "service_probe", "ugc_text")
	probeActual.refreshHealth(t)
	probe := routingServiceForActual(t, probeActual, nil)
	admitted := probe.admit(t)
	if admitted.Original.Body.ProbeLease == nil {
		t.Fatal("elapsed real cooldown did not produce exact probe original")
	}
	unknown := probe.evidence(t, admitted.OriginalQuery, "pending", "unknown_none")
	if unknown.Receipt.Body.Evidence.Kind != "unknown" || unknown.Health.State != "probe_resolution_pending" {
		t.Fatal("UNKNOWN did not preserve consumed probe", unknown.Health.State)
	}
	time.Sleep(1100 * time.Millisecond)
	lateActual := routingAdditionalAuthor(t, base.actual, "service_after_probe_ttl", "ugc_text")
	lateActual.refreshHealth(t)
	late := routingServiceForActual(t, lateActual, nil)
	out, e := late.service.Admit(context.Background(), late.authority, late.raw)
	if out.Knowledge != domain.KnownNotCommitted || out.Original != nil || (!errors.Is(e, domain.ErrRoutingProbeResolutionPending) && !errors.Is(e, domain.ErrRoutingHealthBusy)) {
		t.Fatal("expired unresolved actual probe was reclaimed", out.Knowledge, e)
	}
	var pending, expired int
	if e := base.actual.x.f.admin.QueryRow(context.Background(), `SELECT count(*),count(*) FILTER(WHERE lease_until<clock_timestamp()) FROM dreamecho_operations.performance_circuit_probe_leases WHERE tenant_id=$1 AND state='consumed_pending'`, base.authority.Scope.TenantID).Scan(&pending, &expired); e != nil || pending != 1 || expired != 1 {
		t.Fatal("UNKNOWN actual probe must remain consumed past real TTL", pending, expired, e)
	}
	base.assertRoutingRows(t, 2, 2)
}
