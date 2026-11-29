package postgres

import (
	"errors"
	"strings"
	"testing"

	"dreamecho.local/core/internal/memory/domain"
)

func TestCommittedExperienceKeepsWholeStatementAndLimitations(t *testing.T) {
	statement := `{"type":"say","text":"I do not trust them. Only if they return tomorrow will I reconsider."}`
	result, err := committedStatement("player_input", statement)
	if err != nil || !strings.HasSuffix(result, statement) || !strings.Contains(result, "not verified account fact") {
		t.Fatalf("full statement or qualification changed: %q %v", result, err)
	}
	for _, kind := range []string{"player_input", "approved_delivery"} {
		if _, err = committedStatement(kind, strings.Repeat("界", 16384)); !errors.Is(err, domain.ErrBudget) {
			t.Fatalf("oversized complete %s statement was truncated/admitted: %v", kind, err)
		}
	}
	if _, err = committedStatement("private_character", statement); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("private statement accepted: %v", err)
	}
}
