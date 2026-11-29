package runtimebridge

import (
	"dreamecho.local/core/platform/wire"
	"encoding/json"
)

const personaResultProtocol = "persona-learning-v1"

func personaContext(raw []byte) (json.RawMessage, bool, error) {
	var request struct {
		Steps []struct {
			ContextPack json.RawMessage `json:"contextPack"`
		} `json:"steps"`
	}
	if json.Unmarshal(raw, &request) != nil || len(request.Steps) != 1 {
		return nil, false, ErrBoundary
	}
	var context map[string]json.RawMessage
	if json.Unmarshal(request.Steps[0].ContextPack, &context) != nil {
		return nil, false, ErrBoundary
	}
	_, ok := context["personaLearning"]
	return request.Steps[0].ContextPack, ok, nil
}

// The schema rejects duplicate/unknown fields; authority fields are compared to
// the original admitted context, never to supplier-supplied claims.
func (c *Client) decodePersonaResult(raw, context json.RawMessage, status string) (json.RawMessage, []json.RawMessage, error) {
	if c.validator.Validate("#/$defs/RuntimePersonaTextExecutionResultV1", raw) != nil {
		return nil, nil, ErrUnknown
	}
	var envelope struct {
		TextResult json.RawMessage   `json:"textResult"`
		Private    []json.RawMessage `json:"privatePersonaResults"`
	}
	if json.Unmarshal(raw, &envelope) != nil || (status == "proposed" && len(envelope.Private) != 1) || (status != "proposed" && len(envelope.Private) != 0) {
		return nil, nil, ErrUnknown
	}
	if len(envelope.Private) == 0 {
		return envelope.TextResult, envelope.Private, nil
	}
	var ctx struct {
		ContextID, TurnID, RunID string
		ContextReceipt           struct{ ContextHash string }
		GovernanceRevision       json.RawMessage
		PersonaLearning          struct {
			PolicyVersion, ObserverCharacterID, SubjectID string
			OutputAudience                                json.RawMessage
			GovernanceRevision                            json.RawMessage
		}
	}
	var result struct {
		ContextID, ContextHash, TurnID, RunID, PolicyVersion, ObserverCharacterID, SubjectID string
		OutputAudience, GovernanceRevision                                                   json.RawMessage
	}
	if json.Unmarshal(context, &ctx) != nil || json.Unmarshal(envelope.Private[0], &result) != nil {
		return nil, nil, ErrUnknown
	}
	same := func(a, b json.RawMessage) bool {
		x, e := wire.CanonicalHash(a)
		if e != nil {
			return false
		}
		y, e := wire.CanonicalHash(b)
		return e == nil && x == y
	}
	if result.ContextID != ctx.ContextID || result.ContextHash != ctx.ContextReceipt.ContextHash || result.TurnID != ctx.TurnID || result.RunID != ctx.RunID || result.PolicyVersion != ctx.PersonaLearning.PolicyVersion || result.ObserverCharacterID != ctx.PersonaLearning.ObserverCharacterID || result.SubjectID != ctx.PersonaLearning.SubjectID || !same(result.OutputAudience, ctx.PersonaLearning.OutputAudience) || !same(result.GovernanceRevision, ctx.GovernanceRevision) || !same(result.GovernanceRevision, ctx.PersonaLearning.GovernanceRevision) {
		return nil, nil, ErrUnknown
	}
	return envelope.TextResult, envelope.Private, nil
}

func (c *Client) supportsPersonaResults() bool {
	const probe = `{"schemaVersion":"1","textResult":{"schemaVersion":"1","result":{"status":"rejected","proposals":[],"attemptedProviderCallIds":[],"fixtureOnly":false,"errorCode":"text_protocol_configuration_check"},"observations":[]},"privatePersonaResults":[]}`
	return c != nil && c.validator != nil && c.validator.Validate("#/$defs/RuntimePersonaTextExecutionResultV1", []byte(probe)) == nil
}
