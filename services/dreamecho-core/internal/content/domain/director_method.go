package domain

const DirectorMethodProtocol = "dreamecho.director_method.v1"

// Public source data only. No prompts, code, secrets, rights, inventory effects
// or provider purchase can be attached to a method declaration.
type DirectorPrompt struct {
	PromptID string `json:"promptId"`
	Category string `json:"category"`
	SceneID  string `json:"sceneId"`
	Title    string `json:"title"`
	Message  string `json:"message"`
}
type DirectorMethodDefinition struct {
	MethodID       string `json:"methodId"`
	Mode           string `json:"mode"`
	Focus          string `json:"focus"`
	MaxSuggestions uint64 `json:"maxSuggestions"`
	MaxDepth       uint64 `json:"maxDepth"`
	DeadlineMS     uint64 `json:"deadlineMs"`
	FailurePolicy  string `json:"failurePolicy"`
	Expression     string `json:"expression"`
	Gesture        string `json:"gesture"`
	Intensity      uint64 `json:"intensity"`
}
type DirectorConfiguration struct {
	SchemaVersion string                   `json:"schemaVersion"`
	Protocol      string                   `json:"protocol"`
	Method        DirectorMethodDefinition `json:"method"`
	Prompts       []DirectorPrompt         `json:"prompts"`
}

func (c DirectorConfiguration) Validate(scenes []string) error {
	if c.SchemaVersion != "1" || c.Protocol != DirectorMethodProtocol || c.Method.MethodID != "builtin.public_scene_guidance" || c.Method.Mode != "deterministic_local" && c.Method.Mode != "requires_model_dispatch" || c.Method.Focus != "dialogue" && c.Method.Focus != "exploration" && c.Method.Focus != "decision" || c.Method.MaxSuggestions < 1 || c.Method.MaxSuggestions > 4 || c.Method.MaxDepth < 1 || c.Method.MaxDepth > 2 || c.Method.DeadlineMS < 1 || c.Method.DeadlineMS > 1000 || c.Method.FailurePolicy != "reject" && c.Method.FailurePolicy != "controlled_fallback" || c.Method.Intensity > 100 || len(c.Prompts) > 16 {
		return ErrInvalid
	}
	allowedExpression := map[string]bool{"neutral": true, "smile": true, "sad": true, "surprised": true, "concerned": true, "angry": true}
	allowedGesture := map[string]bool{"none": true, "nod": true, "shake_head": true, "wave": true, "point": true}
	if !allowedExpression[c.Method.Expression] || !allowedGesture[c.Method.Gesture] {
		return ErrInvalid
	}
	known := map[string]bool{}
	for _, s := range scenes {
		known[s] = true
	}
	seen := map[string]bool{}
	for _, p := range c.Prompts {
		if !TypedID(p.PromptID, "record") || seen[p.PromptID] || !known[p.SceneID] || p.Category != "event_prompt" && p.Category != "campaign_prompt" || p.Title == "" || !worldText(p.Title, 128) || p.Message == "" || !worldText(p.Message, 1000) {
			return ErrInvalid
		}
		seen[p.PromptID] = true
	}
	return nil
}
