package postgres

import (
	"dreamecho.local/core/internal/world/domain"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
)

// 104 deterministic hash bits fit the existing opaque RuleID alphabet. A
// collision rejects the whole transaction through existing scoped unique keys.
func publicChoiceRuleID(projectionHash, optionID string) (string, error) {
	raw, err := json.Marshal(map[string]any{"kind": "dreamecho.private_playtest.public_choice_rule.v1", "projectionHash": projectionHash, "optionId": optionID})
	if err != nil {
		return "", domain.ErrInvalid
	}
	digest, err := wire.CanonicalHash(raw)
	if err != nil || len(digest) != 71 {
		return "", domain.ErrInvalid
	}
	return "de_rule_" + digest[7:33], nil
}
