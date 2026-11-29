package facade

import (
	"bytes"
	"crypto/sha256"
	content "dreamecho.local/core/internal/content/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	"encoding/hex"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

func canonical(raw []byte) ([]byte, error) {
	b, e := jsoncanonicalizer.Transform(raw)
	if e != nil {
		return nil, ErrInvalid
	}
	return b, nil
}
func hash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}
func canonicalHash(raw []byte) (string, error) {
	b, e := canonical(raw)
	if e != nil {
		return "", e
	}
	return hash(b), nil
}
func jsonHash(v any) string {
	b, e := json.Marshal(v)
	if e != nil {
		return ""
	}
	h, _ := canonicalHash(b)
	return h
}

// RequestFingerprint includes the complete public turn business body and object
// scope. Generated operation identities and transport retry metadata are excluded.
func RequestFingerprint(scope Scope, c AcceptCommand) (string, error) {
	body, e := canonical(c.RequestJSON)
	if e != nil {
		return "", e
	}
	return jsonHash(struct {
		FingerprintVersion string          `json:"fingerprintVersion"`
		OperationType      string          `json:"operationType"`
		TargetID           string          `json:"targetId"`
		Body               json.RawMessage `json:"body"`
	}{"1", "turn.create", scope.BranchID, body}), nil
}

type priceAcceptance struct {
	Kind                    string `json:"kind"`
	QuoteID                 string `json:"acceptedQuoteId,omitempty"`
	RuleVersion             string `json:"ruleVersion,omitempty"`
	SpendingAuthorizationID string `json:"spendingAuthorizationId,omitempty"`
	RetailQuoteID           string `json:"quoteId,omitempty"`
	QuoteTag                string `json:"quoteTag,omitempty"`
	PriceVersion            string `json:"priceVersion,omitempty"`
	TaskHash                string `json:"taskHash,omitempty"`
}

func (p *priceAcceptance) UnmarshalJSON(raw []byte) error {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return ErrPricePolicy
	}
	var kind string
	if json.Unmarshal(fields["kind"], &kind) != nil {
		return ErrPricePolicy
	}
	var expected []string
	switch kind {
	case "quote":
		expected = []string{"kind", "acceptedQuoteId"}
	case "server_free_rule":
		expected = []string{"kind", "ruleVersion"}
	case "performance_quote":
		expected = []string{"kind", "quoteId", "quoteTag", "priceVersion", "taskHash"}
	default:
		return ErrPricePolicy
	}
	if len(fields) != len(expected) {
		return ErrPricePolicy
	}
	for _, key := range expected {
		var value string
		if len(fields[key]) == 0 || bytes.Equal(fields[key], []byte("null")) || json.Unmarshal(fields[key], &value) != nil || value == "" {
			return ErrPricePolicy
		}
	}
	type plain priceAcceptance
	var decoded plain
	if json.Unmarshal(raw, &decoded) != nil {
		return ErrPricePolicy
	}
	*p = priceAcceptance(decoded)
	return nil
}

func validateRequest(c AcceptCommand) (priceAcceptance, error) {
	var request struct {
		ClientMessageID                  string          `json:"clientMessageId"`
		ExpectedRevision                 uint64          `json:"expectedWorldRevision"`
		Price                            priceAcceptance `json:"priceAcceptance"`
		Intent                           json.RawMessage `json:"intent"`
		Locale                           string          `json:"locale"`
		PrivatePlaytestCompilerPolicy    json.RawMessage `json:"privatePlaytestCompilerPolicy"`
		ApprovedExperimentCompilerPolicy json.RawMessage `json:"approvedExperimentCompilerPolicy"`
		ActorPrivateCastPlanHash json.RawMessage `json:"actorPrivateCastPlanHash"`
	}
	d := json.NewDecoder(bytes.NewReader(c.RequestJSON))
	d.DisallowUnknownFields()
	if d.Decode(&request) != nil {
		return priceAcceptance{}, ErrInvalid
	}
	if _, e := actorPrivateTurnPlanHash(c); e != nil {
		return priceAcceptance{}, e
	}
	if _, e := decodePrivatePlaytestPolicy(request.PrivatePlaytestCompilerPolicy); e != nil {
		return priceAcceptance{}, e
	}
	if _, e := decodeApprovedExperimentPolicy(request.ApprovedExperimentCompilerPolicy); e != nil {
		return priceAcceptance{}, e
	}
	if len(request.ApprovedExperimentCompilerPolicy) != 0 && len(request.PrivatePlaytestCompilerPolicy) != 0 {
		return priceAcceptance{}, ErrInvalid
	}
	actual, e := canonical(request.Intent)
	if e != nil {
		return priceAcceptance{}, e
	}
	expected, e := canonical(c.IntentJSON)
	if e != nil {
		return priceAcceptance{}, e
	}
	if request.ClientMessageID != c.ClientMessageID || request.ExpectedRevision != c.ExpectedRevision || request.Locale != c.Locale || !bytes.Equal(actual, expected) {
		return priceAcceptance{}, ErrInvalid
	}
	p := request.Price
	retailFields := p.RetailQuoteID != "" || p.QuoteTag != "" || p.PriceVersion != "" || p.TaskHash != ""
	if p.Kind != "performance_quote" && retailFields {
		return p, ErrPricePolicy
	}
	if p.Kind == "performance_quote" {
		if c.QuoteID != "" || p.QuoteID != "" || p.RuleVersion != "" || p.SpendingAuthorizationID != "" || p.RetailQuoteID == "" || p.QuoteTag == "" || p.PriceVersion == "" || p.TaskHash == "" {
			return p, ErrPricePolicy
		}
	} else if p.Kind == "quote" {
		if p.QuoteID == "" || p.QuoteID != c.QuoteID || p.RuleVersion != "" || p.SpendingAuthorizationID != "" {
			return p, ErrPricePolicy
		}
	} else if p.Kind == "server_free_rule" {
		if c.QuoteID != "" || p.QuoteID != "" || p.RuleVersion == "" || p.SpendingAuthorizationID != "" {
			return p, ErrPricePolicy
		}
	} else {
		return p, ErrPricePolicy
	}
	return p, nil
}
func quoteAction(v Scope, c AcceptCommand) []byte {
	var request struct {
		PrivatePlaytestCompilerPolicy    json.RawMessage `json:"privatePlaytestCompilerPolicy"`
		ApprovedExperimentCompilerPolicy json.RawMessage `json:"approvedExperimentCompilerPolicy"`
	}
	if json.Unmarshal(c.RequestJSON, &request) != nil {
		return nil
	}
	policy, e := decodePrivatePlaytestPolicy(request.PrivatePlaytestCompilerPolicy)
	if e != nil {
		return nil
	}
	approved, e := decodeApprovedExperimentPolicy(request.ApprovedExperimentCompilerPolicy)
	if e != nil || approved != "" && policy != "" {
		return nil
	}
	b, _ := json.Marshal(struct {
		BranchID                         string          `json:"branchId"`
		Intent                           json.RawMessage `json:"intent"`
		ExpectedRevision                 uint64          `json:"expectedWorldRevision"`
		PrivatePlaytestCompilerPolicy    string          `json:"privatePlaytestCompilerPolicy,omitempty"`
		ApprovedExperimentCompilerPolicy string          `json:"approvedExperimentCompilerPolicy,omitempty"`
	}{v.BranchID, c.IntentJSON, c.ExpectedRevision, policy, approved})
	b, _ = canonical(b)
	return b
}

// A policy acknowledgement is compatibility data, never admission authority.
// Absence is preserved for historical V1 requests. Explicit null and unknown
// values are rejected rather than normalized to absence.
func decodePrivatePlaytestPolicy(raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		return "", nil
	}
	var policy string
	if json.Unmarshal(raw, &policy) != nil {
		return "", ErrInvalid
	}
	switch policy {
	case content.PlaytestProjectionPolicy, content.PlaytestProjectionPolicyV2, content.PlaytestProjectionPolicyV3, content.PlaytestProjectionPolicyV4, "dreamecho.private_playtest.public_projection.v5":
		return policy, nil
	default:
		return "", ErrInvalid
	}
}
func proposalSelfDigest(raw []byte) (string, error) {
	if _, e := canonical(raw); e != nil {
		return "", e
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil || obj == nil {
		return "", ErrInvalid
	}
	delete(obj, "proposalDigest")
	return jsonHash(obj), nil
}
func decodeIntent(raw []byte) (world.Intent, error) {
	var v struct {
		Kind              string `json:"type"`
		Text              string `json:"text,omitempty"`
		DecisionPointID   string `json:"decisionPointId,omitempty"`
		OptionID          string `json:"optionId,omitempty"`
		ItemID            string `json:"itemId,omitempty"`
		TargetCharacterID string `json:"targetCharacterId,omitempty"`
		SceneID           string `json:"sceneId,omitempty"`
		HotspotID         string `json:"hotspotId,omitempty"`
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(&v); e != nil {
		return world.Intent{}, ErrInvalid
	}
	return world.Intent{Kind: v.Kind, Text: v.Text, DecisionPointID: v.DecisionPointID, OptionID: v.OptionID, ItemID: v.ItemID, TargetCharacterID: v.TargetCharacterID, SceneID: v.SceneID, HotspotID: v.HotspotID}, nil
}
