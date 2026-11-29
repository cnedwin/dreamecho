package domain

// ApprovedCharacterBootstrap comes only from the installed, trusted saved-
// Content authority. It is not a request DTO or a claim of acquired knowledge.
type ApprovedCharacterBootstrap struct {
	CharacterID             string
	BehaviorJSON            []byte
	InitialKnowledgeSources []SourceRef
}

type CharacterBootstrapProjection struct {
	CharacterID             string
	Source                  SourceRef
	BehaviorJSON            []byte
	InitialKnowledgeSources []SourceRef
}
