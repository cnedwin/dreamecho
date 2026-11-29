package facade

import (
	"bytes"
	"dreamecho.local/core/internal/commerce/domain"
	"encoding/json"
	"reflect"
)

func (s *PerformanceOperationService) operationSchema(name string, raw []byte, max int) bool {
	if s == nil || s.validator == nil || accountRawBudget(raw, max) != nil {
		return false
	}
	if s.validator.Validate("#/$defs/"+name, raw) == nil {
		return true
	}
	variant:=playerMediaOperationSchema(name,raw); if variant!="" && s.validator.Validate("#/$defs/"+variant,raw)==nil { return true }; for _, visual := range imageVideoOperationSchemas(name) { if s.validator.Validate("#/$defs/"+visual,raw)==nil { return true } }; return false
}
func (s *PerformanceOperationService) operationDecode(raw []byte, name string, max int, out any) ([]byte, error) {
	if !s.operationSchema(name, raw, max) || json.Unmarshal(raw, out) != nil {
		return nil, ErrPerformanceOperationInvalid
	}
	v, e := accountCanonicalRaw(raw)
	if e != nil {
		return nil, ErrPerformanceOperationInvalid
	}
	return v, nil
}
func (s *PerformanceOperationService) DecodeAccept(raw []byte, key string) (CreateAuthoringPerformanceCommand, error) {
	c := CreateAuthoringPerformanceCommand{IdempotencyKey: key}
	if !accountOriginalKey.MatchString(key) {
		return c, ErrPerformanceOperationInvalid
	}
	canonical, e := s.operationDecode(raw, "CreateAuthoringPerformanceOperationRequestV1", 278528, &c.Request)
	if e != nil || len(canonical) > 270336 {
		return c, ErrPerformanceOperationInvalid
	}
	input, e := accountCanonical(c.Request.Input)
	if e != nil || len(input) > 262144 || !s.operationSchema("PerformanceAuthorInputV1", input, 262144) {
		return c, ErrPerformanceOperationInvalid
	}
	if c.Request.Input.ReferenceSources == nil {
		return c, ErrPerformanceOperationInvalid
	}
	seen := map[string]bool{}
	for _, ref := range c.Request.Input.ReferenceSources {
		if ref.OwnerScopeHash != c.Request.OwnerScopeHash {
			return c, ErrPerformanceOperationInvalid
		}
		k := string(accountJSON(ref))
		if seen[k] {
			return c, ErrPerformanceOperationInvalid
		}
		seen[k] = true
	}
	c.CanonicalRequestJSON = append([]byte{}, canonical...)
	c.CanonicalInputJSON = append([]byte{}, input...)
	c.InputHash = accountHashBytes(input)
	c.InputCanonicalBytes = uint64(len(input))
	return c, nil
}
func (s *PerformanceOperationService) operationCommand(c CreateAuthoringPerformanceCommand) (CreateAuthoringPerformanceCommand, error) {
	next, e := s.DecodeAccept(c.CanonicalRequestJSON, c.IdempotencyKey)
	if e != nil || next.InputHash != c.InputHash || next.InputCanonicalBytes != c.InputCanonicalBytes || !bytes.Equal(next.CanonicalInputJSON, c.CanonicalInputJSON) || !accountTypedResponseMatches(c.Request, next.CanonicalRequestJSON) {
		return CreateAuthoringPerformanceCommand{}, ErrPerformanceOperationInvalid
	}
	return next, nil
}
func (s *PerformanceOperationService) DecodeAdmissionOriginal(raw []byte) (PerformanceAdmissionOriginalQuery, error) {
	var q PerformanceAdmissionOriginalQuery
	_, e := s.operationDecode(raw, "PerformanceAdmissionOriginalReadQueryV1", 4096, &q)
	return q, e
}
func (s *PerformanceOperationService) DecodeTerminalOriginal(raw []byte) (PerformanceTerminalOriginalQuery, error) {
	var q PerformanceTerminalOriginalQuery
	_, e := s.operationDecode(raw, "PerformanceTerminalOriginalReadQueryV1", 4096, &q)
	return q, e
}
func (s *PerformanceOperationService) DecodeCancellation(raw []byte, operationID, key string) (PerformanceCancellationCommand, error) {
	c := PerformanceCancellationCommand{OperationID: operationID, IdempotencyKey: key}
	if !accountValidID(operationID, "perfop") || !accountOriginalKey.MatchString(key) {
		return c, ErrPerformanceOperationInvalid
	}
	v, e := s.operationDecode(raw, "RequestAuthoringPerformanceCancellationV1", 4096, &c.Request)
	if e != nil {
		return c, e
	}
	c.CanonicalRequestJSON = v
	b, e := accountCanonical(map[string]any{"kind": "dreamecho.authoring_performance_operation.cancel.v1", "operationId": operationID, "request": c.Request})
	if e != nil {
		return c, ErrPerformanceOperationInvalid
	}
	c.RequestFingerprint = accountHashBytes(b)
	return c, nil
}
func (s *PerformanceOperationService) DecodeCancellationOriginal(raw []byte) (PerformanceCancellationOriginalQuery, error) {
	var q PerformanceCancellationOriginalQuery
	_, e := s.operationDecode(raw, "PerformanceCancellationOriginalReadQueryV1", 4096, &q)
	return q, e
}
func PerformanceOperationScopeHash(a PerformanceOperationActor) (string, error) {
	v, e := accountCanonical(map[string]any{"tenantId": a.TenantID, "principalId": a.PrincipalID, "region": a.Region})
	if e != nil {
		return "", ErrPerformanceOperationInvalid
	}
	return accountHashBytes(v), nil
}
func operationBindingEnvelope(b PerformanceAdmissionBinding) ([]byte, error) {
	kind := "dreamecho.authoring_performance_operation.create.v1"
	if b.OperationType == "player_media_operation.create" && b.TargetID == "player-media-operations" {
		kind = "dreamecho.player_media_operation.create.v1"
	}
	return accountCanonical(map[string]any{"kind": kind, "targetId": b.TargetID, "request": map[string]any{"ownerScopeHash": b.OwnerScopeHash, "clientMessageId": b.ClientMessageID, "acceptance": b.Acceptance, "task": b.Task}})
}
func PerformanceAdmissionFingerprint(b PerformanceAdmissionBinding) (string, error) {
	v, e := operationBindingEnvelope(b)
	if e != nil {
		return "", ErrPerformanceOperationInvalid
	}
	return accountHashBytes(v), nil
}
func operationBinding(c CreateAuthoringPerformanceCommand, q PerformanceQuoteRecord) (PerformanceAdmissionBinding, error) {
	task := q.Result.Quote.Terms.Task
	visual:=imageVideoOperationTask(c,q); media:=playerMediaOperationTask(c,q) || (visual && q.Actor.RequiredRole=="PLAYER")
	if !media && !visual && (q.Actor.RequiredRole != "AUTHOR" || c.Request.Input.Kind != "author_instruction" || domain.ValidatePerformanceQuoteTask(task, "AUTHOR") != nil || task.Selection.ModeKey != nil || (task.Selection.Capability != "ugc_text" && task.Selection.Capability != "ugc_tags")) {
		return PerformanceAdmissionBinding{}, ErrPerformanceOperationInvalid
	}
	if task.InputHash != c.InputHash || task.InputCanonicalBytes != c.InputCanonicalBytes || c.Request.Acceptance.QuoteID != q.Result.Quote.Metadata.QuoteID || c.Request.Acceptance.QuoteTag != q.Result.Quote.Metadata.ETag || c.Request.Acceptance.PriceVersion != q.Result.Quote.Terms.Price.PriceVersion {
		return PerformanceAdmissionBinding{}, ErrPerformanceOperationInvalid
	}
	raw, e := accountCanonical(task)
	if e != nil || c.Request.Acceptance.TaskHash != accountHashBytes(raw) {
		return PerformanceAdmissionBinding{}, ErrPerformanceOperationInvalid
	}
	operation, target := "authoring_performance_operation.create", "authoring-performance-operations"
	if media {
		operation, target = "player_media_operation.create", "player-media-operations"
	}
	return PerformanceAdmissionBinding{OperationType: operation, TargetID: target, OwnerScopeHash: c.Request.OwnerScopeHash, Acceptance: c.Request.Acceptance, Task: task, ClientMessageID: nil}, nil
}
func (s *PerformanceOperationService) AdmissionQuery(c CreateAuthoringPerformanceCommand, q PerformanceQuoteRecord) (PerformanceAdmissionOriginalQuery, error) {
	c, e := s.operationCommand(c)
	if e != nil {
		return PerformanceAdmissionOriginalQuery{}, e
	}
	b, e := operationBinding(c, q)
	if e != nil {
		return PerformanceAdmissionOriginalQuery{}, e
	}
	fp, e := PerformanceAdmissionFingerprint(b)
	return PerformanceAdmissionOriginalQuery{OperationType: b.OperationType, TargetID: b.TargetID, OwnerScopeHash: b.OwnerScopeHash, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: fp}, e
}
func operationTag(kind string, v any) (string, string, []byte, error) {
	raw, e := accountCanonical(v)
	if e != nil {
		return "", "", nil, ErrPerformanceOperationInvalid
	}
	h := accountHashBytes(raw)
	return h, `"de-` + kind + `-v1-` + h[7:] + `"`, raw, nil
}
func operationClone[T any](v T) (T, error) {
	var out T
	if !quoteTypedScalars(reflect.ValueOf(v), 0) {
		return out, ErrPerformanceOperationInvalid
	}
	raw, e := json.Marshal(v)
	if e != nil || len(raw) > 2097152 || json.Unmarshal(raw, &out) != nil {
		return out, ErrPerformanceOperationInvalid
	}
	return out, nil
}
