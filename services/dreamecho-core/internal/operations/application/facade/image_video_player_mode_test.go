package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	world "dreamecho.local/core/internal/world/application/facade"
	"errors"
	"strings"
	"testing"
)

var errVisualModeProbe = errors.New("source or unit of work reached")

type visualModeProbe struct{}

func (visualModeProbe) Within(context.Context, domain.Scope, func(context.Context) error) (domain.Knowledge, error) {
	return domain.KnownNotCommitted, errVisualModeProbe
}

type visualModeStore struct{ ports.Store }
type visualModeValidator struct{}

func (visualModeValidator) Validate(string, []byte) error { return nil }
func TestImageVideoQuoteModeRejectedBeforeSourceOrTransaction(t *testing.T) {
	probe := visualModeProbe{}
	coordinator := New(Config{UnitOfWork: probe, Store: visualModeStore{}, World: &world.Service{}, Commerce: &commerce.Service{}, Interaction: &interaction.Service{}, Memory: &memory.Service{}})
	svc := &ImageVideoExecutionService{config: ImageVideoExecutionConfig{Enabled: true, AdmissionUnitOfWork: probe, Source: &ImageVideoExistingSource{Coordinator: coordinator, Validator: visualModeValidator{}}}}
	id := func(kind string) string { return "de_" + kind + "_" + strings.Repeat("0", 26) }
	playerSource := domain.ImageVideoSourceSelector{Kind: "world_committed", World: &domain.PlayerMediaSelector{SourceRunID: id("run"), PlanID: id("plan"), DialogueCueID: id("cue"), SpeakerCharacterID: id("character"), DeliveryHash: "sha256:" + strings.Repeat("0", 64)}}
	authorSource := domain.ImageVideoSourceSelector{Kind: "author_creator", Creator: []byte(`{}`)}
	invalid := "not_a_mode"
	quick := "quick_chat"
	deep := "deep_story"
	soul := "soul_mate"
	for _, tc := range []struct {
		name, role, capability string
		source                 domain.ImageVideoSourceSelector
		mode                   *string
		want                   error
	}{
		{"player_nil", "PLAYER", "story_image", playerSource, nil, domain.ErrImageVideoInvalid},
		{"player_invalid", "PLAYER", "story_image", playerSource, &invalid, domain.ErrImageVideoInvalid},
		{"author_non_nil", "AUTHOR", "ugc_image", authorSource, &quick, domain.ErrImageVideoInvalid},
		{"player_quick", "PLAYER", "story_image", playerSource, &quick, errVisualModeProbe},
		{"player_deep", "PLAYER", "story_image", playerSource, &deep, errVisualModeProbe},
		{"player_soul", "PLAYER", "story_image", playerSource, &soul, errVisualModeProbe},
		{"author_nil", "AUTHOR", "ugc_image", authorSource, nil, errVisualModeProbe},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := domain.ImageVideoQuoteRequest{SchemaVersion: "2", Source: tc.source, Capability: tc.capability, ModeKey: tc.mode, Parameters: domain.ImageVideoParameters{Kind: "image", Width: 512, Height: 512}}
			_, err := svc.Quote(context.Background(), identity.Subject{}, tc.role, q, "unused")
			if !errors.Is(err, tc.want) {
				t.Fatalf("Quote error=%v; expected %v", err, tc.want)
			}
		})
	}
}
