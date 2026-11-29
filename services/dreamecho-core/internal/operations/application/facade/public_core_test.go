package facade

import (
	"context"
	"errors"
	"testing"
)

func TestPublicCoreHasNoImplicitFixtureOrSuccessFallback(t *testing.T) {
	service := NewPublicCore(PublicCoreConfig{})
	for _, operation := range []string{"createWorldInstance", "createTurn", "createActionQuote", "getRun", "getCurrentWallet", "publishContentPackage"} {
		_, err := service.Execute(context.Background(), PublicRequest{OperationID: operation})
		var failure PublicFailure
		if !errors.As(err, &failure) || failure.Status != 503 {
			t.Fatalf("%s acquired implicit implementation: %v", operation, err)
		}
	}
}
