package domain

// PublicChoiceConsequence is a primitive source-mapped setup candidate. The
// caller must independently prove saved source, stable RuleIDs, actual scope and
// policy/entry authority. A successful pure return grants no database write.
type PublicChoiceOptionEffect struct {
	OptionID, RuleID string
	Delta            int64
}
type PublicChoiceConsequence struct {
	DecisionPointID, CharacterID   string
	InitialValue, Minimum, Maximum int64
	Options                        []PublicChoiceOptionEffect
}

// PreparePublicChoiceRules initializes the one public story-game trust metric
// and returns ordinary existing RuleKernel chose rules. It cannot reset an
// existing metric or alter historical generic rule semantics.
func PreparePublicChoiceRules(before WorldState, c PublicChoiceConsequence) (WorldState, []RelationshipRule, error) {
	if before.validate() != nil || before.Revision != 0 || len(before.PresentCharacterIDs) != 2 || len(before.Decisions) != 1 || len(before.Relationships) != 0 || !before.hasCharacter(c.CharacterID) || c.InitialValue != 50 || c.Minimum != 0 || c.Maximum != 100 {
		return WorldState{}, nil, ErrInvalid
	}
	choice := before.Decisions[0]
	if choice.ID != c.DecisionPointID || choice.Resolved || len(choice.Options) < 2 || len(choice.Options) > 4 || len(c.Options) != len(choice.Options) {
		return WorldState{}, nil, ErrInvalid
	}
	rules := make([]RelationshipRule, len(c.Options))
	for n, effect := range c.Options {
		if effect.OptionID != choice.Options[n].ID || !choice.Options[n].Available || choice.Options[n].RequiredItemID != "" || effect.Delta < -10 || effect.Delta > 10 {
			return WorldState{}, nil, ErrInvalid
		}
		rules[n] = RelationshipRule{RuleID: effect.RuleID, Trigger: ActionChose, TriggerObjectID: effect.OptionID, CharacterID: c.CharacterID, Metric: Trust, Delta: effect.Delta, Minimum: 0, Maximum: 100}
	}
	if validateRules(rules) != nil {
		return WorldState{}, nil, ErrInvalid
	}
	next := before.clone()
	next.Relationships = []RelationshipState{{CharacterID: c.CharacterID, Metric: Trust, Value: 50, Revision: 0}}
	return next, rules, nil
}
