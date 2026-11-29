package facade

import (
	"context"
	"encoding/json"
	"time"
)

// The compatibility lease is clipped by the independently checked entry grant;
// the immutable plan and its original source certificates are never rewritten.
func (p *PublicCore) admitPrivatePresentationOutput(ctx context.Context, r PublicRequest, scope Scope, raw []byte) ([]byte, error) {
	if p.config.EntryGate == nil {
		return raw, nil
	}
	var output []byte
	k, e := p.config.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		a, e := p.config.EntryGate.Admit(tx, scope)
		if e != nil {
			return e
		}
		if a.proof == nil {
			return ErrAuthority
		}
		if a.proof.binding.Kind == "development_fixture" {
			output = raw
			_, e = p.config.EntryGate.Tail(tx, scope, a)
			return e
		}
		now, e := p.config.EntryGate.Tail(tx, scope, a)
		if e != nil {
			return e
		}
		var admission map[string]json.RawMessage
		if json.Unmarshal(raw, &admission) != nil {
			return ErrInconsistent
		}
		var original string
		if json.Unmarshal(admission["expiresAt"], &original) != nil {
			return ErrInconsistent
		}
		expires, e := time.Parse(time.RFC3339Nano, original)
		if e != nil {
			return ErrInconsistent
		}
		if a.proof.authorizationExpiresAt.IsZero() {
			return ErrAuthority
		}
		for _, limit := range []time.Time{now.Add(15 * time.Second), entryContentDeadline(a.proof), r.Subject.ExpiresAt, a.proof.authorizationExpiresAt} {
			if limit.Before(expires) {
				expires = limit
			}
		}
		if now.IsZero() || !expires.After(now) {
			return privatePlaytestUnavailable()
		}
		admission["expiresAt"], _ = json.Marshal(playtestTimestamp(expires))
		output, e = json.Marshal(admission)
		if e != nil || p.config.Validator.Validate("#/$defs/CompatibilityAccepted", output) != nil {
			return ErrInconsistent
		}
		return nil
	})
	if e != nil {
		return nil, e
	}
	if k != Committed {
		return nil, unavailable()
	}
	return output, nil
}
