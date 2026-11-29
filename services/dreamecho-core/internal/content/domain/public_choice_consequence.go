package domain

// These are immutable author/public game declarations, not private cognition,
// execution permission or a player/model-supplied World mutation.
type AuthoredChoiceConsequenceOption struct {
	OptionID string `json:"optionId"`
	Delta    int64  `json:"delta"`
}
type AuthoredChoiceConsequences struct {
	SchemaVersion   string                            `json:"schemaVersion"`
	DecisionPointID string                            `json:"decisionPointId"`
	CharacterID     string                            `json:"characterId"`
	Metric          string                            `json:"metric"`
	InitialValue    int64                             `json:"initialValue"`
	Minimum         int64                             `json:"minimum"`
	Maximum         int64                             `json:"maximum"`
	OptionEffects   []AuthoredChoiceConsequenceOption `json:"optionEffects"`
}

// ValidateAuthoredChoiceConsequences rejects the whole scene on any unbound or
// reordered option. It never repairs references or changes source arrays.
func ValidateAuthoredChoiceConsequences(choices []AuthoredChoiceTemplate, consequences []AuthoredChoiceConsequences, presentCharacters []string) error {
	if len(consequences) == 0 {
		return nil
	}
	if len(consequences) != 1 || len(choices) != 1 || choices[0].Validate() != nil {
		return ErrInvalid
	}
	c, choice := consequences[0], choices[0]
	if c.SchemaVersion != "1" || c.DecisionPointID != choice.DecisionPointID || !TypedID(c.CharacterID, "character") || c.Metric != "trust" || c.InitialValue != 50 || c.Minimum != 0 || c.Maximum != 100 || len(c.OptionEffects) != len(choice.Options) {
		return ErrInvalid
	}
	present := false
	for _, id := range presentCharacters {
		if id == c.CharacterID {
			present = true
		}
	}
	if !present {
		return ErrInvalid
	}
	for n, effect := range c.OptionEffects {
		if effect.OptionID != choice.Options[n].OptionID || effect.Delta < -10 || effect.Delta > 10 {
			return ErrInvalid
		}
	}
	return nil
}
