package facade

import (
	"context"
	"dreamecho.local/core/internal/asset/domain"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"encoding/json"
	"strings"
)

type AuthoringMutationQuery = domain.AuthoringMutationQuery

func (s *Service) ReadAuthoringMutationOriginal(ctx context.Context, sub identity.Subject, q AuthoringMutationQuery) (json.RawMessage, error) {
	r, e := s.authoringRepository()
	if e != nil {
		return nil, e
	}
	if !hashPattern.MatchString(q.Fingerprint) || len(q.OriginalKey) < 1 || len(q.OriginalKey) > 256 || strings.ContainsAny(q.OriginalKey, "\r\n\x00") {
		return nil, ErrInvalid
	}
	role := "AUTHOR"
	switch q.MutationKind {
	case "binding", "share", "review_ticket":
	case "review_decision":
		role = "OPERATOR"
		if !s.config.AuthoringReviewEnabled {
			return nil, ErrUnavailable
		}
	default:
		return nil, ErrInvalid
	}
	var original domain.AuthoringMutationOriginal
	e = s.transactAs(ctx, scope(sub), sub, role, func(tx context.Context) error {
		if _, e := s.authorize(tx, sub, role); e != nil {
			return e
		}
		var e error
		original, e = r.InspectAuthoringMutation(tx, owner(sub), q)
		return e
	})
	if e != nil {
		return nil, e
	}
	if !original.Located {
		return json.RawMessage(`{"kind":"not_located"}`), nil
	}
	return json.Marshal(map[string]any{"kind": "located", "mutationKind": original.MutationKind, "originalKey": original.OriginalKey, "requestFingerprint": original.Fingerprint, "createdAt": original.CreatedAt.UTC(), "receipt": map[string]string{"kind": "recorded"}})
}
