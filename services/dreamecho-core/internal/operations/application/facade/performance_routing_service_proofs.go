package facade

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

func routingDependencyPresent(v any) bool {
	if v == nil {
		return false
	}
	r := reflect.ValueOf(v)
	switch r.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice, reflect.UnsafePointer:
		return !r.IsNil()
	}
	return true
}
func routingJSON(v any) ([]byte, error) {
	raw, e := json.Marshal(v)
	if e != nil {
		return nil, domain.ErrRoutingInvalid
	}
	raw, e = canonical(raw)
	if e != nil {
		return nil, domain.ErrRoutingInvalid
	}
	return raw, nil
}
func routingScope(a domain.RoutingOriginalAuthority) domain.Scope {
	return domain.Scope{TenantID: a.Scope.TenantID, PrincipalID: a.Scope.PrincipalID, Region: a.Scope.Region}
}
func routingReadBinding(a domain.RoutingOriginalAuthority, q domain.RoutingAttemptOriginalQuery) error {
	if a.Scope.Validate() != nil || q.Validate() != nil {
		return domain.ErrRoutingInvalid
	}
	raw, e := routingJSON(a.Scope)
	if e != nil {
		return e
	}
	owner := domain.PerformancePolicyRawHash(raw)
	if q.OwnerScopeHash != owner || q.OperationID != a.Anchor.OperationID {
		return domain.ErrRoutingInvalid
	}
	return nil
}
func routingOutcomeError(k domain.Knowledge, e error) error {
	if k == domain.Reconciling {
		return ErrReconciliationRequired
	}
	if e == nil && k == domain.Committed {
		return nil
	}
	for _, known := range []error{domain.ErrRoutingInvalid, domain.ErrRoutingBudget, domain.ErrRoutingOriginalConflict, domain.ErrRoutingNotConfigured, domain.ErrRoutingHealthBusy, domain.ErrRoutingBudgetExhausted, domain.ErrRoutingDeadlineElapsed, domain.ErrRoutingFallbackUnsafe, domain.ErrRoutingProbeResolutionPending, domain.ErrRoutingEvidenceConflict, domain.ErrRoutingSourceErased, domain.ErrRoutingAuthorityLost} {
		if errors.Is(e, known) {
			return known
		}
	}
	return domain.ErrRoutingNotConfigured
}
func routingBudgetValid(anchor domain.RoutingOperationAnchor, b domain.RoutingBudgetSnapshot) bool {
	if b.Validate() != nil {
		return false
	}
	hash, e := canonicalHash(mustPolicyJSON(map[string]any{"kind": "dreamecho.operations.routing_budget.v1", "anchor": anchor, "normalLimit": b.NormalLimit, "extraLimit": b.ExtraLimit, "normalUsed": b.NormalUsed, "extraUsed": b.ExtraUsed}))
	return e == nil && b.BudgetVersion == hash
}
func (s *PerformanceRoutingService) routingOriginal(a domain.RoutingOriginalAuthority, q domain.RoutingAttemptOriginalQuery, v domain.RoutingAttemptOriginalResult) (domain.RoutingAttemptOriginalResult, error) {
	raw, e := routingJSON(v)
	if e != nil {
		return domain.RoutingAttemptOriginalResult{}, e
	}
	decoded, e := s.codec.DecodeOriginal(raw)
	if e != nil {
		return domain.RoutingAttemptOriginalResult{}, e
	}
	if decoded.Result.Kind == "located" {
		b := decoded.Result.Original.Body.Binding
		if b.Scope != a.Scope || b.Anchor.OperationID != q.OperationID || b.Anchor.OwnerScopeHash != q.OwnerScopeHash || b.CommandIdempotencyKey != q.CommandIdempotencyKey || b.AttemptID != q.AttemptID || b.RequestFingerprint != q.RequestFingerprint {
			return domain.RoutingAttemptOriginalResult{}, domain.ErrRoutingOriginalConflict
		}
	}
	return domain.CloneRoutingAttemptOriginalResult(decoded.Result), nil
}
func (s *PerformanceRoutingService) routingCurrent(a domain.RoutingOriginalAuthority, q domain.RoutingAttemptOriginalQuery, v domain.RoutingAttemptCurrent) (domain.RoutingAttemptCurrent, error) {
	raw, e := routingJSON(v)
	if e != nil || len(raw) > 65536 || s.config.Validator.Validate("#/$defs/RoutingAttemptCurrentV1", raw) != nil {
		return domain.RoutingAttemptCurrent{}, domain.ErrRoutingInvalid
	}
	if _, e = s.routingOriginal(a, q, domain.RoutingAttemptOriginalResult{Kind: "located", Original: &v.Original}); e != nil {
		return domain.RoutingAttemptCurrent{}, e
	}
	if v.Cost.State != "unknown" || v.Cost.ActualUnits != nil || v.Cost.FinalityReceiptHash != nil {
		return domain.RoutingAttemptCurrent{}, domain.ErrRoutingInvalid
	}
	state := "awaiting_dispatch_or_evidence"
	if v.ExecutionObservation.Kind == "observed" {
		r := v.ExecutionObservation.LatestEvidence
		raw, e = routingJSON(r)
		if e != nil {
			return domain.RoutingAttemptCurrent{}, e
		}
		d, e := s.codec.DecodeEvidence(raw)
		if e != nil {
			return domain.RoutingAttemptCurrent{}, e
		}
		b := v.Original.Body.Binding
		if d.Receipt.Body.AttemptID != b.AttemptID || d.Receipt.Body.AttemptContentHash != v.Original.ContentHash || d.Receipt.Body.ProviderCallID != b.ProviderCallID || d.Receipt.Body.RequestFingerprint != b.RequestFingerprint {
			return domain.RoutingAttemptCurrent{}, domain.ErrRoutingInvalid
		}
		obs := d.Receipt.Body.Evidence
		switch {
		case obs.Kind == "unknown":
			state = "provider_reconciling"
		case (obs.Kind == "not_sent" || obs.Kind == "rejected_not_executed") && obs.OutputState == "none":
			state = "fallback_proof_ready"
		case obs.Kind == "executed" && obs.OutputState == "complete":
			state = "output_ready"
		default:
			state = "closed"
		}
	}
	if v.RecoveryState != state {
		return domain.RoutingAttemptCurrent{}, domain.ErrRoutingInvalid
	}
	return domain.CloneRoutingAttemptCurrent(v), nil
}
func (s *PerformanceRoutingService) routingWriter(ctx context.Context, scope domain.Scope, lock bool) (domain.AuthorityEvidence, time.Time, error) {
	a, e := s.config.AuthorityStore.Authority(ctx, scope, lock)
	if e != nil {
		return domain.AuthorityEvidence{}, time.Time{}, domain.ErrRoutingAuthorityLost
	}
	return s.routingVerifyWriter(ctx, scope, a)
}
func (s *PerformanceRoutingService) routingVerifyWriter(ctx context.Context, scope domain.Scope, a domain.Authority) (domain.AuthorityEvidence, time.Time, error) {
	now, e := s.config.Store.ReadRoutingClock(ctx)
	if e != nil {
		return domain.AuthorityEvidence{}, time.Time{}, e
	}
	if now.IsZero() || !a.Ready || !a.OldWriterFenced || a.Attachment.InRecovery || a.Generation == 0 || !a.ProofExpiresAt.After(now) {
		return domain.AuthorityEvidence{}, time.Time{}, domain.ErrRoutingAuthorityLost
	}
	p, e := s.config.AuthorityVerifier.Verify(ctx, scope, a)
	if e != nil || p.Generation != a.Generation || !p.HistoryVerified || p.EvidenceHash != a.ProofHash || p.EvidenceHash != a.HistoryScopeHash || p.EvidenceHash != a.DispatchBudgetScopeHash {
		return domain.AuthorityEvidence{}, time.Time{}, domain.ErrRoutingAuthorityLost
	}
	return p, now.UTC(), nil
}
func routingSameJSON(a, b any) bool {
	x, e := routingJSON(a)
	if e != nil {
		return false
	}
	y, e := routingJSON(b)
	return e == nil && bytes.Equal(x, y)
}

// Replaying metadata never requires current authorization, but its complete
// captured command must still bind the original rather than just its query IDs.
func routingReplay(r domain.RoutingAdmissionRequest, o domain.RoutingAttempt) error {
	b := o.Body.Binding
	hash, e := canonicalHash(mustPolicyJSON(r.FrozenSelection))
	if e != nil {
		return domain.ErrRoutingInvalid
	}
	if b.Scope != r.Scope || !routingSameJSON(b.Anchor, r.Anchor) || b.Authority != r.ExpectedAuthority || b.CommandIdempotencyKey != r.CommandIdempotencyKey || b.AttemptID != r.AttemptID || b.LogicalStepID != r.LogicalStepID || b.DispatchID != r.DispatchID || b.ProviderCallID != r.ProviderCallID || b.ConsumptionOperationID != r.ConsumptionOperationID || b.ProviderIdempotencyKey != r.ProviderIdempotencyKey || b.BudgetKind != r.BudgetKind || b.FrozenSelectionHash != hash {
		return domain.ErrRoutingOriginalConflict
	}
	for _, m := range r.FrozenSelection.OrderedModels {
		if b.SelectedModelKey == m.Model.Key && routingSameJSON(b.SelectedDeployment, m.Deployment) {
			return nil
		}
	}
	return domain.ErrRoutingOriginalConflict
}

func routingTerminalActor(a domain.RoutingOriginalAuthority) commerce.PerformanceTerminalActor {
	w := a.Authority
	return commerce.PerformanceTerminalActor{TenantID: a.Scope.TenantID, PrincipalID: a.Scope.PrincipalID, Region: a.Scope.Region, OperationID: a.Anchor.OperationID, WorkerID: w.WorkerID, AssignmentID: w.AssignmentID, WriterID: w.WriterID, AssignedServiceLogin: w.AssignedServiceLogin, ControlVersion: w.OperationControlVersion, Fence: w.OperationFence, AuthorityGeneration: w.AuthorityGeneration, WriterEvidenceHash: w.WriterEvidenceHash}
}
func routingClosedObject(raw []byte, keys ...string) bool {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil || len(obj) != len(keys) {
		return false
	}
	for _, k := range keys {
		if _, ok := obj[k]; !ok {
			return false
		}
	}
	return true
}

type routingAcceptedConfiguration struct {
	SchemaVersion string                           `json:"schemaVersion"`
	Kind          string                           `json:"kind"`
	SourcePolicy  domain.PerformancePolicyMetadata `json:"sourcePolicy"`
	Handler       struct {
		HandlerKey     string `json:"handlerKey"`
		HandlerVersion string `json:"handlerVersion"`
		RecipeVersion  string `json:"recipeVersion"`
	} `json:"handler"`
	Offers []struct {
		Offer  domain.PerformanceOfferV1   `json:"offer"`
		Route  domain.PerformanceRouteV1   `json:"route"`
		Models []domain.PerformanceModelV1 `json:"models"`
	} `json:"offers"`
}

func (s *PerformanceRoutingService) routingAccepted(ctx context.Context, a domain.RoutingOriginalAuthority, r domain.RoutingAdmissionRequest) (string, error) {
	v, e := s.config.Commerce.ReadWorkerCurrent(ctx, routingTerminalActor(a), a.Anchor.OperationID)
	if e != nil {
		return "", e
	}
	ad, b, c := v.Admission, v.Admission.Write.Admission.Body, v.Control
	sel := r.FrozenSelection
	want := r.ExpectedAuthority
	if ad.AdmissionHash != r.Anchor.AdmissionContentHash || ad.BindingHash != r.Anchor.AdmissionRequestFingerprint || b.OperationID != r.Anchor.OperationID || b.OwnerScopeHash != r.Anchor.OwnerScopeHash || !routingSameJSON(b.InputSource, r.Anchor.InputSource) || b.AcceptedAt != sel.OriginalStartedAt || c.ExecutionDeadlineAt != sel.OriginalDeadlineAt || b.Binding.Task.Selection.Capability != string(sel.Capability) || b.Binding.Task.Selection.OfferKey != sel.OfferKey || b.Binding.Task.InputHash != sel.InputHash || ad.Approved.Readiness.ConfigurationHash != sel.ConfigurationHash || ad.Approved.Input.DependencyManifestHash != sel.ManifestHash || !routingSameJSON(ad.Approved.Source.SourcePolicy, sel.SourcePolicy) || c.PreparedResult != nil || v.Terminal != nil || c.Status != "accepted" && c.Status != "running" {
		return "", domain.ErrRoutingInvalid
	}
	actual := domain.RoutingAuthorityWitness{WorkerID: c.WorkerID, AssignmentID: c.AssignmentID, WriterID: c.WriterID, AssignedServiceLogin: c.AssignedServiceLogin, OperationControlVersion: c.ControlVersion, OperationFence: c.Fence, AuthorityGeneration: c.AuthorityGeneration, WriterEvidenceHash: c.WriterEvidenceHash}
	if actual != want || a.Authority != want {
		return "", domain.ErrRoutingAuthorityLost
	}
	loc, e := s.config.AuthorTasks.LocateTask(ctx, routingScope(a), a.Anchor.OperationID)
	if e != nil {
		return "", e
	}
	if domain.ValidateAuthorExecutionLocator(loc) != nil || loc.Scope != routingScope(a) || loc.OperationID != a.Anchor.OperationID {
		return "", domain.ErrRoutingInvalid
	}
	task, e := s.config.AuthorTasks.ReadTask(ctx, loc)
	if e != nil {
		return "", e
	}
	taskHash, e := canonicalHash(mustPolicyJSON(b.Binding.Task))
	if e != nil || task.TaskHash != taskHash {
		return "", domain.ErrRoutingInvalid
	}
	if task.AuthorExecutionLocator != loc || task.AdmissionHash != ad.AdmissionHash || task.AdmissionRequestFingerprint != ad.BindingHash || task.ContextHash != sel.ContextHash || task.ContextCanonicalBytes != sel.ContextCanonicalBytes || task.ConfigurationHash != sel.ConfigurationHash || task.WorkerID != want.WorkerID || task.AssignmentID != want.AssignmentID || task.WriterID != want.WriterID || task.AssignedServiceLogin != want.AssignedServiceLogin || task.AuthorityGeneration != want.AuthorityGeneration || task.WriterEvidenceHash != want.WriterEvidenceHash || task.AuthorityIdentityHash != want.WriterEvidenceHash || domain.ValidateAuthorExecutionContextBytes(task.ContextCanonicalBytes) != nil {
		return "", domain.ErrRoutingInvalid
	}
	raw := append([]byte{}, task.CanonicalConfigurationJSON...)
	if len(raw) == 0 || len(raw) > 262144 {
		return "", domain.ErrRoutingInvalid
	}
	canon, e := canonical(raw)
	if e != nil || !bytes.Equal(raw, canon) || domain.PerformancePolicyRawHash(raw) != sel.ConfigurationHash || !routingClosedObject(raw, "schemaVersion", "kind", "sourcePolicy", "handler", "offers") {
		return "", domain.ErrRoutingInvalid
	}
	var config routingAcceptedConfiguration
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&config) != nil || config.SchemaVersion != "1" || !authorCapabilityRoutingConfigurationKind(config.Kind, config.Handler.HandlerKey, config.Handler.HandlerVersion, config.Handler.RecipeVersion) || config.SourcePolicy.Validate() != nil || config.SourcePolicy.PolicyID != sel.SourcePolicy.PolicyID || config.SourcePolicy.Revision != sel.SourcePolicy.Revision || config.SourcePolicy.ContentHash != sel.SourcePolicy.ContentHash || config.Handler.HandlerKey == "" || config.Handler.HandlerVersion != task.HandlerVersion || config.Handler.RecipeVersion != task.RecipeVersion || config.Offers == nil {
		return "", domain.ErrRoutingInvalid
	}
	found := false
	seen := map[string]bool{}
	for _, entry := range config.Offers {
		if seen[entry.Offer.Key] {
			return "", domain.ErrRoutingInvalid
		}
		seen[entry.Offer.Key] = true
		if entry.Offer.Key != sel.OfferKey {
			continue
		}
		if !entry.Offer.Enabled || !entry.Offer.UserSelectable || entry.Offer.Capability != domain.PerformanceCapabilityKey(sel.Capability) || entry.Offer.RouteKey != sel.Route.Key || !routingSameJSON(entry.Route, sel.Route) || len(entry.Models) != len(sel.OrderedModels) {
			return "", domain.ErrRoutingInvalid
		}
		for i, m := range entry.Models {
			if !routingSameJSON(m, sel.OrderedModels[i].Model) {
				return "", domain.ErrRoutingInvalid
			}
		}
		found = true
	}
	if !found {
		return "", domain.ErrRoutingInvalid
	}
	return task.ConfigurationHash, nil
}
func (s *PerformanceRoutingService) routingStored(a domain.RoutingOriginalAuthority, d DecodedRoutingAdmission, decision domain.RoutingDecision, v domain.StoredRoutingAttempt) (domain.RoutingAttempt, error) {
	raw, e := routingJSON(v.Original)
	if e != nil || !bytes.Equal(raw, v.CanonicalOriginalJSON) {
		return domain.RoutingAttempt{}, domain.ErrRoutingInvalid
	}
	q := domain.RoutingAttemptOriginalQuery{SchemaVersion: "1", OwnerScopeHash: d.Request.Anchor.OwnerScopeHash, OperationID: d.Request.Anchor.OperationID, CommandIdempotencyKey: d.Request.CommandIdempotencyKey, AttemptID: d.Request.AttemptID, RequestFingerprint: d.RequestFingerprint}
	result, e := s.routingOriginal(a, q, domain.RoutingAttemptOriginalResult{Kind: "located", Original: &v.Original})
	if e != nil {
		return domain.RoutingAttempt{}, e
	}
	o := *result.Original
	b, r := o.Body.Binding, d.Request
	hash, e := canonicalHash(mustPolicyJSON(r.FrozenSelection))
	if e != nil {
		return domain.RoutingAttempt{}, e
	}
	if !routingSameJSON(b.Anchor, r.Anchor) || b.Authority != r.ExpectedAuthority || b.LogicalStepID != r.LogicalStepID || b.DispatchID != r.DispatchID || b.ProviderCallID != r.ProviderCallID || b.ConsumptionOperationID != r.ConsumptionOperationID || b.ProviderIdempotencyKey != r.ProviderIdempotencyKey || b.BudgetKind != r.BudgetKind || b.FrozenSelectionHash != hash || b.AttemptNumber != decision.AttemptNumber || b.SelectedModelKey != decision.Selected.Model.Key || !routingSameJSON(b.SelectedDeployment, decision.Selected.Deployment) || o.Body.BudgetAfterConsume.NormalUsed != decision.NormalUsedAfter || o.Body.BudgetAfterConsume.ExtraUsed != decision.ExtraUsedAfter {
		return domain.RoutingAttempt{}, domain.ErrRoutingInvalid
	}
	budget := o.Body.BudgetAfterConsume
	budgetHash, e := canonicalHash(mustPolicyJSON(map[string]any{"kind": "dreamecho.operations.routing_budget.v1", "anchor": r.Anchor, "normalLimit": budget.NormalLimit, "extraLimit": budget.ExtraLimit, "normalUsed": budget.NormalUsed, "extraUsed": budget.ExtraUsed}))
	if e != nil || budgetHash != budget.BudgetVersion {
		return domain.RoutingAttempt{}, domain.ErrRoutingInvalid
	}
	deadline, e := domain.ParseRoutingTimestamp(b.EffectiveDeadlineAt)
	want, other := domain.ParseRoutingTimestamp(decision.EffectiveDeadlineAt)
	retry, third := domain.ParseRoutingTimestamp(b.RetryNotBeforeAt)
	wantRetry, fourth := domain.ParseRoutingTimestamp(decision.RetryNotBeforeAt)
	if e != nil || other != nil || third != nil || fourth != nil || !deadline.Equal(want) || !retry.Equal(wantRetry) || (o.Body.ProbeLease != nil) != decision.ProbeRequired {
		return domain.RoutingAttempt{}, domain.ErrRoutingInvalid
	}
	return domain.CloneRoutingAttempt(o), nil
}
func (s *PerformanceRoutingService) routingReceipt(o domain.RoutingAttempt, v domain.RoutingExecutionEvidenceReceipt) (domain.RoutingExecutionEvidenceReceipt, error) {
	raw, e := routingJSON(v)
	if e != nil {
		return domain.RoutingExecutionEvidenceReceipt{}, e
	}
	d, e := s.codec.DecodeEvidence(raw)
	if e != nil {
		return domain.RoutingExecutionEvidenceReceipt{}, e
	}
	b := o.Body.Binding
	r := d.Receipt.Body
	if r.AttemptID != b.AttemptID || r.AttemptContentHash != o.ContentHash || r.ProviderCallID != b.ProviderCallID || r.RequestFingerprint != b.RequestFingerprint {
		return domain.RoutingExecutionEvidenceReceipt{}, domain.ErrRoutingEvidenceConflict
	}
	p := r.Evidence.Proof
	if p != nil && p.CoreZeroSend != nil {
		z := p.CoreZeroSend
		if z.AttemptID != b.AttemptID || z.ClosedAttemptFence != b.AttemptFence || z.ClosedAttemptFence >= domain.MaxRoutingCounter || z.NextAttemptFence != z.ClosedAttemptFence+1 || z.OperationFence != b.Authority.OperationFence || z.AuthorityGeneration != b.Authority.AuthorityGeneration || z.WriterEvidenceHash != b.Authority.WriterEvidenceHash {
			return domain.RoutingExecutionEvidenceReceipt{}, domain.ErrRoutingEvidenceConflict
		}
	}
	if p != nil && p.ProviderReceipt != nil {
		z := p.ProviderReceipt
		w := b.SelectedDeployment
		if z.AdapterKey != w.AdapterKey || z.AdapterVersion != w.AdapterVersion || z.ProviderProfileKey != w.Deployment.ProviderProfileKey || z.ProviderProfileVersion != w.Deployment.ProviderProfileVersion || z.OriginalRequestHash != b.RequestFingerprint || z.ProviderIdempotencyKey != b.ProviderIdempotencyKey {
			return domain.RoutingExecutionEvidenceReceipt{}, domain.ErrRoutingEvidenceConflict
		}
	}
	return domain.CloneRoutingExecutionEvidenceReceipt(d.Receipt), nil
}
func (s *PerformanceRoutingService) routingHealth(v domain.RoutingHealthRecord, id domain.RoutingHealthIdentity) (domain.RoutingHealthRecord, error) {
	raw, e := routingJSON(v)
	if e != nil || v.Identity != id || len(raw) > 65536 || s.config.Validator.Validate("#/$defs/RoutingHealthRecordV1", raw) != nil {
		return domain.RoutingHealthRecord{}, domain.ErrRoutingInvalid
	}
	if i := v.Incident; i != nil {
		hash, e := canonicalHash(mustPolicyJSON(map[string]any{"kind": "dreamecho.operations.routing_incident_trigger.v1", "sourceGeneration": i.SourceGeneration, "triggeringRouteHash": i.TriggeringRouteHash, "triggerSamples": i.TriggerSamples}))
		if e != nil || hash != i.TriggerEvidenceHash {
			return domain.RoutingHealthRecord{}, domain.ErrRoutingInvalid
		}
	}
	return domain.CloneRoutingHealthRecord(v), nil
}
