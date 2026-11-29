package facade

import "encoding/json"

// Derive the optional acknowledgement only from the exact captured public body.
// There is no second mutable AcceptCommand field and no re-encoding of V1 input.
// This is parsing, not quote/source authority; TxA and SQL bind the real sidecar.
func actorPrivateTurnPlanHash(c AcceptCommand) (string, error) {
	if _, e := canonical(c.RequestJSON); e != nil {
		return "", e
	}
	var body struct {
		Plan  json.RawMessage `json:"actorPrivateCastPlanHash"`
		Price struct {
			Kind string `json:"kind"`
		} `json:"priceAcceptance"`
	}
	if json.Unmarshal(c.RequestJSON, &body) != nil {
		return "", ErrInvalid
	}
	if len(body.Plan) == 0 {
		return "", nil
	}
	var value string
	if json.Unmarshal(body.Plan, &value) != nil || !engineHash(value) || body.Price.Kind != "performance_quote" {
		return "", ErrInvalid
	}
	return value, nil
}
