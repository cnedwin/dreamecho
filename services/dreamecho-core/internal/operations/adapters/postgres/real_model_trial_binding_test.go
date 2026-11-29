//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	core "dreamecho.local/core/internal/operations/application/facade"
	"github.com/jackc/pgx/v5/pgxpool"
)

// realTrialBinding contains only immutable identity and hashes. It never holds
// request payloads, source text, credentials, signed grants or model output.
type realTrialBinding struct {
	SchemaVersion           string            `json:"schemaVersion"`
	Scope                   core.Scope        `json:"scope"`
	Spec                    core.DispatchSpec `json:"dispatch"`
	ProviderIdentity        string            `json:"providerIdentity"`
	ConfigurationHash       string            `json:"configurationHash,omitempty"`
	PhysicalBindingHash     string            `json:"physicalBindingHash,omitempty"`
	FactoryRouteHash        string            `json:"factoryRouteHash"`
	AuthorizationID         string            `json:"authorizationId,omitempty"`
	AuthorizationRevision   uint64            `json:"authorizationRevision,omitempty"`
	ProviderProfileKey      string            `json:"providerProfileKey"`
	ProviderModelKey        string            `json:"providerModelKey"`
	SupplierCurrency        string            `json:"supplierCurrency"`
	SupplierUpperBoundMinor uint64            `json:"supplierUpperBoundMinor"`
	Unavailable             []string          `json:"unavailable,omitempty"`
}

var trialDispatchID = regexp.MustCompile(`^de_dispatch_[a-z0-9]{26}$`)
var trialProviderID = regexp.MustCompile(`^de_providercall_[a-z0-9]{26}$`)
var trialHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
var trialProviderIdentity = regexp.MustCompile(`^http-text:[0-9a-f]{64}$`)
var errTrialSupplierBound = errors.New("trial supplier ceiling differs")

func validateRealTrialBinding(b realTrialBinding) error {
	s := b.Spec
	if b.SchemaVersion != "1" || b.Scope.TenantID == "" || b.Scope.PrincipalID == "" || b.Scope.Region == "" || b.Scope.InstanceID == "" || b.Scope.BranchID == "" || s.Identity.TurnID == "" || s.Identity.RunID == "" || s.Identity.CommitKey == "" || s.Identity.InputFingerprint == "" || !trialDispatchID.MatchString(s.DispatchID) || !trialProviderID.MatchString(s.ProviderCallID) || !trialHash.MatchString(s.RequestHash) || !trialHash.MatchString(s.RouteHash) || !trialProviderIdentity.MatchString(b.ProviderIdentity) || s.Fence == 0 || s.AuthorityGeneration == 0 || s.CallAttempt != 1 {
		return errors.New("invalid trial binding")
	}
	if !trialHash.MatchString(b.ConfigurationHash) || !trialHash.MatchString(b.PhysicalBindingHash) || !trialHash.MatchString(b.FactoryRouteHash) || b.AuthorizationID == "" || b.AuthorizationRevision == 0 || b.ProviderProfileKey == "" || b.ProviderModelKey == "" || b.SupplierCurrency != "USD" {
		return errors.New("invalid trial binding hash")
	}
	if b.SupplierUpperBoundMinor != 4 {
		return errTrialSupplierBound
	}
	return nil
}

// The caller must obtain the record from the committed original, never from
// a consumed permit or guessed identities. Any error must prevent the send.
func writeRealTrialBinding(control string, binding realTrialBinding) error {
	if err := validateRealTrialBinding(binding); err != nil {
		return err
	}
	root, err := os.Lstat(control)
	if err != nil || !root.IsDir() || root.Mode()&os.ModeSymlink != 0 {
		return errors.New("invalid trial control")
	}
	dir := filepath.Join(control, "bindings")
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("invalid binding directory")
	}
	raw, err := json.Marshal(binding)
	if err != nil || len(raw) > 16384 {
		return errors.New("invalid trial binding size")
	}
	path := filepath.Join(dir, binding.Spec.DispatchID+".json")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(raw)
	if writeErr == nil {
		writeErr = f.Sync()
	}
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, raw) {
		return errors.New("trial binding readback failed")
	}
	return nil
}

// Read only the committed original identity, after admission and before send.
// Ambiguous or missing dispatches fail closed; this never consumes the permit.
func persistRealTrialBinding(t *testing.T, control string, pool *pgxpool.Pool, scope core.Scope, id core.Identity) error {
	t.Helper()
	if pool == nil {
		return errors.New("trial binding pool unavailable")
	}
	const query = `SELECT d.dispatch_id,d.provider_call_id,d.request_hash,d.route_hash,d.step_id,d.call_attempt,d.budget_kind,d.expected_fence,d.expected_authority_generation,
 b.plan_revision,b.consumption_operation_id,b.manifest_hash,b.context_hash,
 p.physical_binding_hash,p.authorization_id,p.authorization_revision,p.factory_route_hash,
 a.configuration_hash,a.provider_identity,a.provider_profile_key,a.provider_model_key,p.supplier_currency,p.supplier_upper_bound_minor
 FROM dreamecho_operations.dispatch_authorizations d
 JOIN dreamecho_operations.dispatch_bindings b USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)
 JOIN dreamecho_operations.player_text_dispatch_bindings p USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)
 JOIN dreamecho_operations.player_text_runtime_authorizations a ON (a.tenant_id,a.region,a.authorization_id,a.revision)=(p.tenant_id,p.region,p.authorization_id,p.authorization_revision)
 JOIN dreamecho_interaction.turns x ON (x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.turn_id,x.run_id)=(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.turn_id,d.run_id)
 WHERE (d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.turn_id,d.run_id)=($1,$2,$3,$4,$5,$6,$7)
 AND x.commit_key=$8 AND x.input_fingerprint=$9 AND d.status='SENT' AND d.consumed_at IS NOT NULL
 AND d.provider_call_id=p.provider_call_id AND d.step_id=b.step_id AND b.step_id=p.step_id
 AND d.request_hash=p.request_hash AND d.expected_fence=p.expected_fence AND d.expected_authority_generation=p.expected_authority_generation
 AND b.consumption_operation_id=p.consumption_operation_id AND a.physical_binding_hash=p.physical_binding_hash LIMIT 2`
	rows, err := pool.Query(context.Background(), query, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, id.TurnID, id.RunID, id.CommitKey, id.InputFingerprint)
	if err != nil {
		return errors.New("trial original binding query failed")
	}
	defer rows.Close()
	b := realTrialBinding{SchemaVersion: "1", Scope: scope}
	b.Spec.Identity.TurnID, b.Spec.Identity.RunID, b.Spec.Identity.CommitKey, b.Spec.Identity.InputFingerprint = id.TurnID, id.RunID, id.CommitKey, id.InputFingerprint
	count := 0
	for rows.Next() {
		count++
		if count > 1 {
			return errors.New("ambiguous original dispatch")
		}
		s := &b.Spec
		err = rows.Scan(&s.DispatchID, &s.ProviderCallID, &s.RequestHash, &s.RouteHash, &s.StepID, &s.CallAttempt, &s.BudgetKind, &s.Fence, &s.AuthorityGeneration, &s.PlanRevision, &s.ConsumptionOperationID, &s.ManifestHash, &s.ContextHash, &b.PhysicalBindingHash, &b.AuthorizationID, &b.AuthorizationRevision, &b.FactoryRouteHash, &b.ConfigurationHash, &b.ProviderIdentity, &b.ProviderProfileKey, &b.ProviderModelKey, &b.SupplierCurrency, &b.SupplierUpperBoundMinor)
		if err != nil {
			return errors.New("invalid original binding row")
		}
		b.Unavailable = []string{"quoteIdentity", "providerIdempotencyKey"}
	}
	if rows.Err() != nil || count != 1 {
		return errors.New("original dispatch unavailable")
	}
	return writeRealTrialBinding(control, b)
}

func TestRealTrialBindingRejectsMissingIdentity(t *testing.T) {
	if validateRealTrialBinding(realTrialBinding{SchemaVersion: "1"}) == nil {
		t.Fatal("missing original accepted")
	}
}

func TestRealTrialBindingExclusiveAndReadback(t *testing.T) {
	h := "sha256:" + strings.Repeat("a", 64)
	b := realTrialBinding{SchemaVersion: "1", Scope: core.Scope{TenantID: "t", PrincipalID: "p", Region: "r", InstanceID: "i", BranchID: "b"}, ProviderIdentity: "http-text:" + strings.Repeat("a", 64), ConfigurationHash: h, PhysicalBindingHash: h, FactoryRouteHash: h, AuthorizationID: "auth", AuthorizationRevision: 1, ProviderProfileKey: "deepseek_live_local", ProviderModelKey: "deepseek-flash", SupplierCurrency: "USD", SupplierUpperBoundMinor: 4}
	b.Spec.Identity.TurnID, b.Spec.Identity.RunID, b.Spec.Identity.CommitKey, b.Spec.Identity.InputFingerprint = "turn", "run", "commit", h
	b.Spec.DispatchID, b.Spec.ProviderCallID = "de_dispatch_"+strings.Repeat("a", 26), "de_providercall_"+strings.Repeat("b", 26)
	b.Spec.RequestHash, b.Spec.RouteHash, b.Spec.Fence, b.Spec.AuthorityGeneration, b.Spec.CallAttempt = h, h, 1, 1, 1
	dir := t.TempDir()
	if err := writeRealTrialBinding(dir, b); err != nil {
		t.Fatal(err)
	}
	if err := writeRealTrialBinding(dir, b); err == nil {
		t.Fatal("duplicate binding accepted")
	}
}
