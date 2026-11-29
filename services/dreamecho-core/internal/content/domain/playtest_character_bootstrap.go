package domain

// A detached, purpose-specific configuration. It is not a knowledge acquisition
// or authority to read a complete author role/world definition.
type PlaytestCharacterBootstrap struct {
	CharacterID  string
	BehaviorJSON []byte
}
