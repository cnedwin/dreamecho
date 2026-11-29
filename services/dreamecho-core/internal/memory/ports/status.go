package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

// GovernanceStatusReader provides bodyless current revocation metadata even
// while generation and governed-body reads are blocked by an erasure barrier.
type GovernanceStatusReader interface {
	GovernanceStatus(context.Context, domain.Scope) (domain.GovernanceRevision, bool, bool, error)
}
