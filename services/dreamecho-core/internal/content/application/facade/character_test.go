package facade

import (
	"context"
	"errors"
	"testing"
)

func TestCharacterAssetUnconfiguredServiceFailsClosedWithoutPanicking(t *testing.T) {
	s := NewCharacterService(nil, nil, nil)
	if _, e := s.GetHead(context.Background(), Scope{}, "de_characterasset_11111111111111111111111111"); !errors.Is(e, ErrCharacterUnavailable) {
		t.Fatal("missing store is not an unavailable service", e)
	}
	if _, e := s.DecodeCreate([]byte(`{}`)); !errors.Is(e, ErrCharacterUnavailable) {
		t.Fatal("missing codec is not an unavailable service", e)
	}
}
