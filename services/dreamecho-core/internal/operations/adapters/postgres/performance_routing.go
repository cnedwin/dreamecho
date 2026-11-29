package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type RoutingCanonicalValidator interface{ Validate(string, []byte) error }

type PerformanceRoutingStoreConfig struct {
	Validator      RoutingCanonicalValidator
	FixtureAdapter domain.RoutingFixtureAdapterDescriptor
}

// PerformanceRoutingStore has no pool, sender or financial transition port.
// Every call uses the transaction session already installed by its caller.
type PerformanceRoutingStore struct {
	validator RoutingCanonicalValidator
	fixture   domain.RoutingFixtureAdapterDescriptor
}

var _ ports.PerformanceRoutingStore = (*PerformanceRoutingStore)(nil)

const routingFixtureKey = "dreamecho_routing_protocol_fixture_v1"
const routingFixtureVersion = "sha256:9c0adc5f4a3666910cecb3ab26be47cf3040fc8a1f5c6bbfd6456adf88f5e6f9"
const routingOwnerWhere = "tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4"
const routingSQLTime = `to_char(evaluated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`

func NewPerformanceRoutingStore(c PerformanceRoutingStoreConfig) (*PerformanceRoutingStore, error) {
	if c.Validator == nil || routingNil(c.Validator) || c.FixtureAdapter.AdapterKey != routingFixtureKey || c.FixtureAdapter.AdapterVersion != routingFixtureVersion {
		return nil, domain.ErrRoutingNotConfigured
	}
	return &PerformanceRoutingStore{validator: c.Validator, fixture: c.FixtureAdapter}, nil
}

func routingNil(v any) bool {
	r := reflect.ValueOf(v)
	switch r.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return r.IsNil()
	}
	return false
}

func routingDBError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	var p *pgconn.PgError
	if errors.As(err, &p) {
		var kind error
		switch p.Code {
		case "23505":
			kind = domain.ErrRoutingOriginalConflict
		case "40001", "55P03", "55000":
			kind = domain.ErrRoutingHealthBusy
		case "42501":
			kind = domain.ErrRoutingAuthorityLost
		case "23514", "22P02", "22003":
			kind = domain.ErrRoutingInvalid
		}
		if kind != nil {
			return routingStoreError{kind, err}
		}
	}
	return routingStoreError{domain.ErrRoutingNotConfigured, err}
}

// Preserve the cause for internal inspection without rendering raw database
// diagnostics as a caller-visible outcome message.
type routingStoreError struct{ kind, cause error }

func (e routingStoreError) Error() string   { return e.kind.Error() }
func (e routingStoreError) Unwrap() []error { return []error{e.kind, e.cause} }

func routingEvidenceError(err error) error {
	var p *pgconn.PgError
	if errors.As(err, &p) && p.Code == "23505" {
		return routingStoreError{domain.ErrRoutingEvidenceConflict, err}
	}
	return routingDBError(err)
}

func routingArgs(a domain.RoutingOriginalAuthority, more ...any) []any {
	return append([]any{a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, a.Anchor.OperationID}, more...)
}

func routingCanonical(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, domain.ErrRoutingInvalid
	}
	out, err := jsoncanonicalizer.Transform(raw)
	if err != nil {
		return nil, domain.ErrRoutingInvalid
	}
	return out, nil
}

func routingRawHash(raw []byte) string {
	h := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(h[:])
}
func routingHash(v any) (string, error) {
	raw, e := routingCanonical(v)
	if e != nil {
		return "", e
	}
	return routingRawHash(raw), nil
}
func routingEqual(a, b any) bool {
	x, e := routingCanonical(a)
	if e != nil {
		return false
	}
	y, e := routingCanonical(b)
	return e == nil && bytes.Equal(x, y)
}

func (s *PerformanceRoutingStore) decode(raw []byte, def string, limit int, dst any) error {
	if s == nil || s.validator == nil {
		return domain.ErrRoutingNotConfigured
	}
	if len(raw) < 2 || len(raw) > limit {
		return domain.ErrRoutingBudget
	}
	// Concrete Routing decoders bound depth/value count and reject duplicate keys
	// before the schema validator or canonicalizer traverses metadata.
	if json.Unmarshal(raw, dst) != nil {
		return domain.ErrRoutingInvalid
	}
	if s.validator.Validate("#/$defs/"+def, raw) != nil {
		return domain.ErrRoutingInvalid
	}
	canonical, e := jsoncanonicalizer.Transform(raw)
	if e != nil || !bytes.Equal(raw, canonical) {
		return domain.ErrRoutingInvalid
	}
	return nil
}

func routingEnvelope(raw []byte, kind string) error {
	var v struct {
		Body        json.RawMessage `json:"body"`
		ContentHash string          `json:"contentHash"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return domain.ErrRoutingInvalid
	}
	h, e := routingHash(map[string]any{"kind": kind, "body": v.Body})
	if e != nil || h != v.ContentHash {
		return domain.ErrRoutingInvalid
	}
	return nil
}

func routingQuery(a domain.RoutingAdmissionAuthority) (domain.RoutingAttemptOriginalQuery, error) {
	raw, e := routingCanonical(a.Request)
	if e != nil {
		return domain.RoutingAttemptOriginalQuery{}, e
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return domain.RoutingAttemptOriginalQuery{}, domain.ErrRoutingInvalid
	}
	delete(obj, "commandIdempotencyKey")
	fp, e := routingHash(map[string]any{"kind": "dreamecho.operations.routing_attempt.admit.v1", "request": obj})
	if e != nil {
		return domain.RoutingAttemptOriginalQuery{}, e
	}
	return domain.RoutingAttemptOriginalQuery{SchemaVersion: "1", OwnerScopeHash: a.Request.Anchor.OwnerScopeHash, OperationID: a.Request.Anchor.OperationID, CommandIdempotencyKey: a.Request.CommandIdempotencyKey, AttemptID: a.Request.AttemptID, RequestFingerprint: fp}, nil
}

func routingAdmissionMatches(a domain.RoutingAdmissionAuthority) error {
	if a.Request.Validate() != nil || !routingEqual(a.Scope, a.Request.Scope) || !routingEqual(a.Anchor, a.Request.Anchor) || !routingEqual(a.Authority, a.Request.ExpectedAuthority) {
		return domain.ErrRoutingInvalid
	}
	return nil
}

func routingReader(ctx context.Context, a domain.RoutingOriginalAuthority) (platform.Executor, error) {
	if a.Scope.Validate() != nil || !domain.ValidPerformancePolicyID(a.Anchor.OperationID, "perfop") {
		return nil, domain.ErrRoutingInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.routing_require_reader($1,$2,$3,$4)`, routingArgs(a)...)
	return tx, routingDBError(e)
}

func (s *PerformanceRoutingStore) ReadRoutingClock(ctx context.Context) (time.Time, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return time.Time{}, e
	}
	var now time.Time
	e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now)
	return now, routingDBError(e)
}

func (s *PerformanceRoutingStore) LockRoutingAttemptPrefix(ctx context.Context, a domain.RoutingAdmissionAuthority) (domain.LockedRoutingOperation, error) {
	var out domain.LockedRoutingOperation
	// A peer original may appear while the operation barrier is awaited. Only
	// reader scope/target and the captured request are required before its lookup.
	if a.Request.Validate() != nil || !routingEqual(a.Scope, a.Request.Scope) || a.Anchor.OperationID != a.Request.Anchor.OperationID {
		return out, domain.ErrRoutingInvalid
	}
	tx, e := routingReader(ctx, a.RoutingOriginalAuthority)
	if e != nil {
		return out, e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_commerce.lock_performance_operation_funding($1,$2,$3,$4)`, routingArgs(a.RoutingOriginalAuthority)...)
	if e != nil {
		return out, routingDBError(e)
	}
	q, e := routingQuery(a)
	if e != nil {
		return out, e
	}
	out.Original, e = s.InspectRoutingAttemptOriginal(ctx, a.RoutingOriginalAuthority, q)
	if e != nil {
		return out, e
	}
	if out.Original.Kind == "located" {
		return out, nil
	}
	if e = routingAdmissionMatches(a); e != nil {
		return out, e
	}
	authority, e := routingCanonical(a.Authority)
	if e != nil {
		return out, e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.routing_require_worker($1,$2,$3,$4,$5::jsonb)`, routingArgs(a.RoutingOriginalAuthority, string(authority))...)
	if e != nil {
		return out, routingDBError(e)
	}
	out.Anchor = domain.CloneRoutingOperationAnchor(a.Anchor)
	out.Authority = a.Authority
	e = tx.QueryRow(ctx, `SELECT count(*) FILTER(WHERE budget_kind='normal'),count(*) FILTER(WHERE budget_kind='extra') FROM dreamecho_operations.performance_route_attempts WHERE `+routingOwnerWhere, routingArgs(a.RoutingOriginalAuthority)...).Scan(&out.Budget.NormalUsed, &out.Budget.ExtraUsed)
	if e != nil {
		return out, routingDBError(e)
	}
	out.Budget.NormalLimit = 4
	out.Budget.ExtraLimit = 1
	out.Budget.BudgetVersion, e = routingHash(map[string]any{"kind": "dreamecho.operations.routing_budget.v1", "anchor": out.Anchor, "normalLimit": 4, "extraLimit": 1, "normalUsed": out.Budget.NormalUsed, "extraUsed": out.Budget.ExtraUsed})
	if e != nil || out.Budget.Validate() != nil {
		return domain.LockedRoutingOperation{}, domain.ErrRoutingInvalid
	}
	return out, nil
}

func (s *PerformanceRoutingStore) ReadRegisteredRoutingDeployment(ctx context.Context, q domain.RoutingDeploymentLookup) (domain.RoutingDeploymentWitness, error) {
	var out domain.RoutingDeploymentWitness
	if s == nil {
		return out, domain.ErrRoutingNotConfigured
	}
	if q.Identity.Validate() != nil || q.Reference.Validate() != nil || q.Identity.DeploymentID != q.Reference.DeploymentID || q.AdapterKey != s.fixture.AdapterKey || q.AdapterVersion != s.fixture.AdapterVersion {
		return out, domain.ErrRoutingNotConfigured
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var tenant, region, login, raw string
	e = tx.QueryRow(ctx, `SELECT current_setting('dreamecho.tenant_id',true),current_setting('dreamecho.region',true),session_user::text`).Scan(&tenant, &region, &login)
	if e != nil {
		return out, routingDBError(e)
	}
	if tenant != q.Identity.TenantID || region != q.Identity.Region {
		return out, domain.ErrRoutingAuthorityLost
	}
	e = tx.QueryRow(ctx, `SELECT registry_json FROM dreamecho_operations.performance_provider_deployments WHERE tenant_id=$1 AND region=$2 AND deployment_id=$3 AND revision=$4 AND configuration_hash=$5`, tenant, region, q.Reference.DeploymentID, q.Reference.Revision, q.Reference.ConfigurationHash).Scan(&raw)
	if e != nil {
		if errors.Is(e, pgx.ErrNoRows) {
			return out, domain.ErrRoutingNotConfigured
		}
		return out, routingDBError(e)
	}
	if e = s.decode([]byte(raw), "RoutingProviderDeploymentV1", 32768, &out.Deployment); e != nil {
		return out, e
	}
	d := out.Deployment
	if !routingEqual(d.Reference, q.Reference) || d.TenantID != tenant || d.Region != region || d.ExecutionLogin != login {
		return out, domain.ErrRoutingAuthorityLost
	}
	found := false
	for _, capability := range d.Capabilities {
		found = found || capability == q.Identity.Capability
	}
	if !found {
		return out, domain.ErrRoutingNotConfigured
	}
	if e = routingRegistryHashes([]byte(raw), d); e != nil {
		return out, e
	}
	out.Identity = q.Identity
	out.AdapterKey = s.fixture.AdapterKey
	out.AdapterVersion = s.fixture.AdapterVersion
	return out, nil
}

func routingRegistryHashes(raw []byte, d domain.RoutingProviderDeployment) error {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return domain.ErrRoutingInvalid
	}
	physical := map[string]any{"kind": "dreamecho.operations.routing_physical_binding.v1"}
	for _, key := range []string{"tenantId", "region", "endpointBindingHash", "providerProfileKey", "providerProfileVersion", "providerModelKey", "credentialReferenceKey", "credentialReferenceGeneration", "runtimeServiceKey", "runtimeDeploymentKey", "runtimeDeploymentRevision", "runtimeAuthenticationKey", "runtimeAuthenticationKeyVersion", "runtimeProtocolKey", "runtimeProtocolVersion"} {
		physical[key] = obj[key]
	}
	h, e := routingHash(physical)
	if e != nil || h != d.PhysicalBindingHash {
		return domain.ErrRoutingInvalid
	}
	for _, key := range []string{"reference", "authorizationVersion", "isCurrent", "active", "auditOperationId", "auditHash"} {
		delete(obj, key)
	}
	config := map[string]any{"kind": "dreamecho.operations.routing_deployment.configuration.v1", "deploymentId": d.Reference.DeploymentID, "revision": d.Reference.Revision}
	for key, value := range obj {
		config[key] = value
	}
	h, e = routingHash(config)
	if e != nil || h != d.Reference.ConfigurationHash {
		return domain.ErrRoutingInvalid
	}
	return nil
}

func (s *PerformanceRoutingStore) readHealth(ctx context.Context, id domain.RoutingHealthIdentity) (domain.RoutingHealthRecord, error) {
	out := domain.RoutingHealthRecord{Identity: id}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var samples, incident, probe []byte
	e = tx.QueryRow(ctx, `SELECT revision,circuit_generation,`+routingSQLTime+`,failure_samples,coalesce(incident,'null'::jsonb),coalesce(probe,'null'::jsonb),state FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=$1 AND region=$2 AND capability=$3 AND deployment_id=$4`, id.TenantID, id.Region, id.Capability, id.DeploymentID).Scan(&out.Revision, &out.CircuitGeneration, &out.EvaluatedAt, &samples, &incident, &probe, &out.State)
	if e != nil {
		if errors.Is(e, pgx.ErrNoRows) {
			return out, domain.ErrRoutingNotConfigured
		}
		return out, routingDBError(e)
	}
	if json.Unmarshal(samples, &out.FailureSamples) != nil || json.Unmarshal(incident, &out.Incident) != nil || json.Unmarshal(probe, &out.Probe) != nil || out.Validate() != nil {
		return out, domain.ErrRoutingInvalid
	}
	return out, nil
}

func (s *PerformanceRoutingStore) ReadLockedRoutingCandidates(ctx context.Context, a domain.RoutingAdmissionAuthority, f domain.RoutingFrozenSelection, locks domain.RoutingHealthLockSet) (domain.LockedRoutingCandidates, error) {
	out := domain.LockedRoutingCandidates{Candidates: []domain.LockedRoutingCandidate{}}
	if routingAdmissionMatches(a) != nil || !routingEqual(f, a.Request.FrozenSelection) || !routingEqual(locks, a.Request.HealthLocks) {
		return out, domain.ErrRoutingInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	raw, e := routingCanonical(a.Request)
	if e != nil {
		return out, e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.routing_lock_request($1::jsonb)`, string(raw))
	if e != nil {
		return out, routingDBError(e)
	}
	for _, model := range f.OrderedModels {
		w := model.Deployment
		actual, e := s.ReadRegisteredRoutingDeployment(ctx, domain.RoutingDeploymentLookup{Identity: w.Identity, Reference: w.Deployment.Reference, AdapterKey: w.AdapterKey, AdapterVersion: w.AdapterVersion})
		if e != nil {
			return out, e
		}
		if !routingEqual(actual, w) {
			return out, domain.ErrRoutingInvalid
		}
		c := domain.LockedRoutingCandidate{Deployment: actual}
		c.Health, e = s.readHealth(ctx, w.Identity)
		if e != nil {
			return out, e
		}
		e = tx.QueryRow(ctx, `SELECT dreamecho_operations.routing_deployment_in_flight($1,$2,$3)`, w.Identity.TenantID, w.Identity.Region, w.Identity.DeploymentID).Scan(&c.UnresolvedInFlight)
		if e != nil {
			return out, routingDBError(e)
		}
		out.Candidates = append(out.Candidates, c)
	}
	out.ClockAt, e = s.ReadRoutingClock(ctx)
	if e != nil {
		return out, e
	}
	if e = domain.ValidateRoutingCandidateSet(f, locks, out); e != nil {
		return domain.LockedRoutingCandidates{}, e
	}
	return out, nil
}
