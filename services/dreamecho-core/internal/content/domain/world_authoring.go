package domain

// These values are owned author definitions or explicit public projections.
// They carry no source/body, acquisition, model, or World mutation authority.

const PlaytestProjectionPolicyV5 = "dreamecho.private_playtest.public_projection.v5"
const MaxWorldSourceBytes = 4 * 1024 * 1024
const MaxWorldSourceRequestBytes = 10 * 1024 * 1024

type WorldSourceCastBinding struct {
	CharacterID         string `json:"characterId"`
	SourceCastID        string `json:"sourceCastId"`
	SourceRoleID        string `json:"sourceRoleId"`
	SourceRoleVersionID string `json:"sourceRoleVersionId"`
}
type WorldSourceSceneBinding struct {
	SceneID          string `json:"sceneId"`
	SourceLocationID string `json:"sourceLocationId"`
}
type WorldAuthoringSource struct {
	ArchiveID       string                    `json:"archiveId"`
	SourceSHA256    string                    `json:"sourceSha256"`
	SourceUTF8Bytes uint64                    `json:"sourceUtf8Bytes"`
	CastBindings    []WorldSourceCastBinding  `json:"castBindings"`
	SceneBindings   []WorldSourceSceneBinding `json:"sceneBindings"`
}
type WorldOpeningLine struct {
	CharacterID     string `json:"characterId"`
	Action          string `json:"action"`
	Dialogue        string `json:"dialogue"`
	SpeechDirection string `json:"speechDirection"`
}
type WorldOpening struct {
	Narration   string             `json:"narration"`
	Lines       []WorldOpeningLine `json:"lines"`
	Suggestions []string           `json:"suggestions"`
}
type WorldStatusDefinition struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Minimum      int64  `json:"minimum"`
	Maximum      int64  `json:"maximum"`
	InitialValue string `json:"initialValue"`
	Unit         string `json:"unit"`
	Rule         string `json:"rule"`
}
type WorldLocationDetails struct {
	SceneID     string `json:"sceneId"`
	Description string `json:"description"`
}
type WorldMediaDeclaration struct {
	Kind                string  `json:"kind"`
	SceneID             *string `json:"sceneId"`
	CharacterID         *string `json:"characterId"`
	OpeningLineIndex    *uint64 `json:"openingLineIndex"`
	SourceKey           string  `json:"sourceKey"`
	URI                 string  `json:"uri"`
	DurationMS          *uint64 `json:"durationMs"`
	SourceRoleID        *string `json:"sourceRoleId"`
	SourceRoleVersionID *string `json:"sourceRoleVersionId"`
}
type WorldAuthoring struct {
	Gameplay          *WorldGameplay          `json:"gameplay,omitempty"`
	SchemaVersion     string                  `json:"schemaVersion"`
	Source            *WorldAuthoringSource   `json:"source"`
	Background        string                  `json:"background"`
	PlayerIdentity    string                  `json:"playerIdentity"`
	Rules             string                  `json:"rules"`
	Opening           WorldOpening            `json:"opening"`
	StatusItems       []WorldStatusDefinition `json:"statusItems"`
	LocationDetails   []WorldLocationDetails  `json:"locationDetails"`
	MediaDeclarations []WorldMediaDeclaration `json:"mediaDeclarations"`
}
type PublicWorldOpeningLineV5 struct {
	CharacterID string `json:"characterId"`
	Action      string `json:"action"`
	Dialogue    string `json:"dialogue"`
}
type PublicWorldOpeningV5 struct {
	Narration   string                     `json:"narration"`
	Lines       []PublicWorldOpeningLineV5 `json:"lines"`
	Suggestions []string                   `json:"suggestions"`
}
type PublicWorldStoryV5 struct {
	DirectorConfiguration *DirectorConfiguration  `json:"directorConfiguration,omitempty"`
	Gameplay              *WorldGameplay          `json:"gameplay,omitempty"`
	Background            string                  `json:"background"`
	PlayerIdentity        string                  `json:"playerIdentity"`
	Rules                 string                  `json:"rules"`
	Opening               PublicWorldOpeningV5    `json:"opening"`
	StatusDefinitions     []WorldStatusDefinition `json:"statusDefinitions"`
}
type PublicWorldSceneV5 struct {
	SceneID                    string                       `json:"sceneId"`
	Title                      string                       `json:"title"`
	Description                string                       `json:"description"`
	CharacterIDs               []string                     `json:"characterIds"`
	AuthoredChoices            []AuthoredChoiceTemplate     `json:"authoredChoices"`
	AuthoredChoiceConsequences []AuthoredChoiceConsequences `json:"authoredChoiceConsequences"`
	AuthoredSceneTransitions   []AuthoredSceneTransitions   `json:"authoredSceneTransitions"`
}
type PublicWorldCharacterV5 struct {
	CharacterID       string `json:"characterId"`
	DisplayName       string `json:"displayName"`
	PublicDescription string `json:"publicDescription"`
}
type PublicWorldCompatibilityV5 struct {
	MinReaderProtocol                string   `json:"minReaderProtocol"`
	PresentationSchemaVersion        string   `json:"presentationSchemaVersion"`
	RequiredCueKinds                 []string `json:"requiredCueKinds"`
	DecisionSemantics                string   `json:"decisionSemantics"`
	ApprovedFallbackSemanticIdentity string   `json:"approvedFallbackSemanticIdentity"`
}
type PublicWorldProjectionV5 struct {
	SchemaVersion             string                     `json:"schemaVersion"`
	CompilerPolicy            string                     `json:"compilerPolicy"`
	Title                     string                     `json:"title"`
	Synopsis                  string                     `json:"synopsis"`
	Scene                     PublicWorldSceneV5         `json:"scene"`
	Scenes                    []PublicWorldSceneV5       `json:"scenes"`
	Characters                []PublicWorldCharacterV5   `json:"characters"`
	WorldStory                PublicWorldStoryV5         `json:"worldStory"`
	CompatibilityRequirements PublicWorldCompatibilityV5 `json:"compatibilityRequirements"`
}
