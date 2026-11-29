package composition

import (
	"context"
	"testing"
)

func TestApplicationConnectionCannotSkipIdentityValidation(t *testing.T) {
	if ValidateApplicationConnection(context.Background(), nil) == nil {
		t.Fatal("nil connection accepted")
	}
}
