package domain

type WorldItem struct {
	ItemID          string `json:"itemId"`
	DisplayName     string `json:"displayName"`
	Description     string `json:"description"`
	InitialQuantity uint64 `json:"initialQuantity"`
}
type WorldHotspot struct {
	HotspotID   string `json:"hotspotId"`
	SceneID     string `json:"sceneId"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Visible     bool   `json:"visible"`
}
type WorldRelationshipRule struct {
	RuleID       string `json:"ruleId"`
	Trigger      string `json:"trigger"`
	ObjectID     string `json:"objectId"`
	CharacterID  string `json:"characterId"`
	Metric       string `json:"metric"`
	Delta        int64  `json:"delta"`
	Minimum      int64  `json:"minimum"`
	Maximum      int64  `json:"maximum"`
	InitialValue int64  `json:"initialValue"`
}
type WorldGameplay struct {
	Items             []WorldItem             `json:"items"`
	Hotspots          []WorldHotspot          `json:"hotspots"`
	RelationshipRules []WorldRelationshipRule `json:"relationshipRules"`
}

func (g WorldGameplay) Validate(actors []string, scenes []AuthoredPublicScene) error {
	if len(g.Items) > 64 || len(g.Hotspots) > 64 || len(g.RelationshipRules) > 64 {
		return ErrInvalid
	}
	cast := map[string]bool{}
	sceneActors := map[string]map[string]bool{}
	optionScenes := map[string]string{}
	for _, a := range actors {
		cast[a] = true
	}
	totalRules := len(g.RelationshipRules)
	for _, s := range scenes {
		present := map[string]bool{}
		for _, a := range s.CharacterIDs {
			present[a] = true
		}
		sceneActors[s.SceneID] = present
		for _, c := range s.Choices {
			for _, o := range c.Options {
				optionScenes[o.OptionID] = s.SceneID
			}
		}
		for _, c := range s.Consequences {
			totalRules += len(c.OptionEffects)
		}
	}
	if totalRules > 128 {
		return ErrInvalid
	}
	items := map[string]bool{}
	for _, i := range g.Items {
		if !TypedID(i.ItemID, "item") || items[i.ItemID] || !worldText(i.DisplayName, 128) || i.DisplayName == "" || !worldText(i.Description, 2000) || i.InitialQuantity > 999 {
			return ErrInvalid
		}
		items[i.ItemID] = true
	}
	hotspots := map[string]string{}
	for _, h := range g.Hotspots {
		if !TypedID(h.HotspotID, "item") || items[h.HotspotID] || hotspots[h.HotspotID] != "" || sceneActors[h.SceneID] == nil || !worldText(h.Title, 128) || h.Title == "" || !worldText(h.Description, 2000) {
			return ErrInvalid
		}
		hotspots[h.HotspotID] = h.SceneID
	}
	rules := map[string]bool{}
	for _, r := range g.RelationshipRules {
		if !TypedID(r.RuleID, "rule") || rules[r.RuleID] || !cast[r.CharacterID] || r.Metric != "trust" && r.Metric != "affinity" && r.Metric != "tension" || r.Delta < -10 || r.Delta > 10 || r.Minimum != 0 || r.Maximum != 100 || r.InitialValue != 50 {
			return ErrInvalid
		}
		rules[r.RuleID] = true
		switch r.Trigger {
		case "choose":
			scene := optionScenes[r.ObjectID]
			if scene == "" || !sceneActors[scene][r.CharacterID] {
				return ErrInvalid
			}
		case "use_item":
			if !items[r.ObjectID] {
				return ErrInvalid
			}
		case "explore":
			scene := hotspots[r.ObjectID]
			if scene == "" || !sceneActors[scene][r.CharacterID] {
				return ErrInvalid
			}
		default:
			return ErrInvalid
		}
	}
	return nil
}
