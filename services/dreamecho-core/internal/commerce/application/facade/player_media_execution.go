package facade

import (
	"encoding/json"

	"dreamecho.local/core/internal/commerce/domain"
)

// This is an explicit third accepted capability on the same funding reducer,
// reservation leaf and original-command family. It does not change actor role.
func playerMediaOperationTask(c CreateAuthoringPerformanceCommand, q PerformanceQuoteRecord) bool {
	t := q.Result.Quote.Terms.Task
	var p struct {
		Kind string `json:"kind"`
	}
	return q.Actor.RequiredRole == "PLAYER" && c.Request.Input.Kind == "approved_dialogue" && len(c.Request.Input.ReferenceSources) == 0 &&
		json.Unmarshal(t.Purpose, &p) == nil && p.Kind == "world_derivative" && t.Selection.Capability == "chat_tts" && t.Selection.ModeKey != nil && domain.ValidatePerformanceQuoteTask(t, "PLAYER") == nil
}

func operationChargeActor(a PerformanceOperationActor, intent string) ChargeActor {
	purpose := "account_generation"
	if a.RequiredRole == "PLAYER" {
		purpose = "world_derivative"
	}
	return ChargeActor{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region, InstanceID: a.InstanceID, BranchID: a.BranchID, RequiredRole: a.RequiredRole, SessionEpoch: a.SessionEpoch, AuthorizationVersion: a.AuthorizationVersion, Intent: intent, PurposeKind: purpose}
}

// The old AUTHOR schemas stay closed. Only bodies carrying the explicit media
// discriminators may use the separately released PLAYER schema variants.
func playerMediaOperationSchema(name string, raw []byte) string {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	var has func(any) bool
	has = func(v any) bool {
		switch x := v.(type) {
		case map[string]any:
			if x["operationType"] == "player_media_operation.create" || x["kind"] == "approved_dialogue" || x["kind"] == "media" {
				return true
			}
			for _, item := range x {
				if has(item) {
					return true
				}
			}
		case []any:
			for _, item := range x {
				if has(item) {
					return true
				}
			}
		}
		return false
	}
	if !has(value) {
		return ""
	}
	return map[string]string{
		"CreateAuthoringPerformanceOperationRequestV1": "PlayerMediaFundingRequestV1",
		"PerformanceAuthorInputV1":                     "PlayerMediaApprovedInputV1",
		"PerformanceAdmissionBodyV1":                   "PlayerMediaAdmissionBodyV1",
		"PerformanceAdmissionV1":                       "PlayerMediaAdmissionV1",
		"PerformanceAdmissionReceiptV1":                "PlayerMediaAdmissionReceiptV1",
		"PerformanceAdmissionWriteResultV1":            "PlayerMediaAdmissionWriteResultV1",
		"PerformanceAdmissionOriginalReadQueryV1":      "PlayerMediaFundingOriginalQueryV1",
		"PerformanceGeneratedResultReferenceV1":        "PlayerMediaGeneratedResultReferenceV1",
		"PerformanceAuthorResultPayloadV1":             "PlayerMediaResultPayloadV1",
		"PerformanceAuthorResultBodyV1":                "PlayerMediaResultBodyV1",
		"PerformanceTerminalBodyV1":                    "PlayerMediaFundingTerminalBodyV1",
		"PerformanceTerminalV1":                        "PlayerMediaFundingTerminalV1",
		"PerformanceOperationStateBodyV1":              "PlayerMediaFundingStateBodyV1",
		"PerformanceOperationStateV1":                  "PlayerMediaFundingStateV1",
	}[name]
}
