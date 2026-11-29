package domain

// PrivatePlaytestChoiceBinding is an immutable source-to-runtime identity binding.
// Labels and expiry remain governed by the existing Content grant and Memory ingress.
type PrivatePlaytestChoiceBinding struct {
	DecisionPointID string
	SceneID         string
}
