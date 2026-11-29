package domain

// Violation is a finite public capability reason, never author source text.
type PlaytestUnsupportedError struct{ Violation string }

func (e PlaytestUnsupportedError) Error() string {
	return "unsupported private playtest capability: " + e.Violation
}
func (e PlaytestUnsupportedError) Unwrap() error { return ErrUnsupportedDraft }

// PlaytestProjection is a deterministic public candidate, not authorization.
// Content still resolves its exact owner revision and live dependencies before
// granting it; World and Memory require an actual admitted source.
type PlaytestProjection struct {
	JSON                    []byte
	ProjectionHash, SceneID string
	CharacterIDs            []string
	CompatibilityJSON       []byte
}

const MaxPlaytestProjectionBytes = 65536
const PlaytestProjectionPolicy = "dreamecho.private_playtest.public_projection.v1"
const PlaytestProjectionPolicyV2 = "dreamecho.private_playtest.public_projection.v2"
const PlaytestProjectionPolicyV3 = "dreamecho.private_playtest.public_projection.v3"
const PlaytestProjectionPolicyV4 = "dreamecho.private_playtest.public_projection.v4"
