package facade

import (
	"encoding/json"
	"time"

	content "dreamecho.local/core/internal/content/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
)

// ApprovedPublicChoice is display input assembled from current Core admission,
// the immutable entry binding and governed ingress. It cannot resolve a choice.
type ApprovedPublicChoice struct {
	DecisionPointID, SceneID string
	Options                  []ApprovedPublicChoiceOption
	ValidUntil               time.Time
	Source                   memory.SourceRef
}

type ApprovedPublicChoiceOption struct{ OptionID, Label string }

func privateChoicePolicy(policy string) bool {
	return policy == content.PlaytestProjectionPolicyV2 || policy == content.PlaytestProjectionPolicyV3 || policy == content.PlaytestProjectionPolicyV4 || policy == content.PlaytestProjectionPolicyV5
}

func checkPrivateChoicePolicy(a EntryAdmission, declared string) error {
	if declared != "" && declared != content.PlaytestProjectionPolicy && declared != content.PlaytestProjectionPolicyV2 && declared != content.PlaytestProjectionPolicyV3 && declared != content.PlaytestProjectionPolicyV4 && declared != content.PlaytestProjectionPolicyV5 {
		return ErrInvalid
	}
	p := a.proof
	if p == nil || p.binding.Kind == "development_fixture" {
		if privateChoicePolicy(declared) {
			return playtestUnsupported("fallback")
		}
		return nil
	}
	if p.binding.Kind == "approved_experiment" {
		if declared != "" {
			return ErrInvalid
		}
		return nil
	}
	if p.binding.Kind != "private_playtest" {
		return ErrInconsistent
	}
	switch p.grant.Metadata.Version.CompilerPolicy {
	case content.PlaytestProjectionPolicy:
		if privateChoicePolicy(declared) {
			return playtestUnsupported("fallback")
		}
	case content.PlaytestProjectionPolicyV2, content.PlaytestProjectionPolicyV3, content.PlaytestProjectionPolicyV4, content.PlaytestProjectionPolicyV5:
		if declared != p.grant.Metadata.Version.CompilerPolicy {
			return playtestUnsupported("fallback")
		}
	default:
		return ErrInconsistent
	}
	return nil
}

// This checks the policy feature only. The caller must separately validate the
// entire actual ClientCapabilities object and ordinary presentation admission.
func requirePrivatePlaytestPolicyCapability(raw []byte, policy string) error {
	if policy != content.PlaytestProjectionPolicy && policy != content.PlaytestProjectionPolicyV2 && policy != content.PlaytestProjectionPolicyV3 && policy != content.PlaytestProjectionPolicyV4 && policy != content.PlaytestProjectionPolicyV5 {
		return ErrInvalid
	}
	var members map[string]json.RawMessage
	if json.Unmarshal(raw, &members) != nil || members == nil {
		return ErrInvalid
	}
	value, present := members["supportedPrivatePlaytestPolicies"]
	if !present {
		if policy != content.PlaytestProjectionPolicy {
			return playtestUnsupported("fallback")
		}
		return nil
	}
	var policies []string
	if json.Unmarshal(value, &policies) != nil || len(policies) < 1 || len(policies) > 5 {
		return ErrInvalid
	}
	seen := make(map[string]bool, 2)
	for _, candidate := range policies {
		if seen[candidate] || candidate != content.PlaytestProjectionPolicy && candidate != content.PlaytestProjectionPolicyV2 && candidate != content.PlaytestProjectionPolicyV3 && candidate != content.PlaytestProjectionPolicyV4 && candidate != content.PlaytestProjectionPolicyV5 {
			return ErrInvalid
		}
		seen[candidate] = true
	}
	if !seen[policy] {
		return playtestUnsupported("fallback")
	}
	return nil
}
