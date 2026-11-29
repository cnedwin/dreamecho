package domain

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var nativeWorldKey = regexp.MustCompile(`^[a-z0-9_-]{1,40}$`)
var nativePositiveID = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)

func nativeWorldID(s string) bool {
	if !nativePositiveID.MatchString(s) {
		return false
	}
	n, e := strconv.ParseInt(s, 10, 64)
	return e == nil && n > 0
}
func worldText(s string, max int) bool { return utf8.ValidString(s) && len([]rune(s)) <= max }

// Shape remains canonical-schema-owned. This validates references and native
// numeric constraints that are not expressible by a field's local shape.
func (a WorldAuthoring) Validate(characterIDs, sceneIDs []string) error {
	if a.SchemaVersion != "1" || !worldText(a.Background, 30000) || !worldText(a.PlayerIdentity, 4000) || !worldText(a.Rules, 20000) {
		return ErrInvalid
	}
	chars := map[string]bool{}
	scenes := map[string]bool{}
	for _, id := range characterIDs {
		chars[id] = true
	}
	for _, id := range sceneIDs {
		scenes[id] = true
	}
	if a.Source != nil {
		s := a.Source
		if !TypedID(s.ArchiveID, "worldsource") || !ValidHash(s.SourceSHA256) || s.SourceUTF8Bytes < 2 || s.SourceUTF8Bytes > MaxWorldSourceBytes || len(s.CastBindings) > 64 || len(s.SceneBindings) > 128 {
			return ErrInvalid
		}
		seen := map[string]bool{}
		native := map[string]bool{}
		for _, b := range s.CastBindings {
			if !chars[b.CharacterID] || seen[b.CharacterID] || native[b.SourceCastID] || !nativeWorldKey.MatchString(b.SourceCastID) || !nativeWorldID(b.SourceRoleID) || !nativeWorldID(b.SourceRoleVersionID) {
				return ErrInvalid
			}
			seen[b.CharacterID] = true
			native[b.SourceCastID] = true
		}
		seen = map[string]bool{}
		native = map[string]bool{}
		for _, b := range s.SceneBindings {
			if !scenes[b.SceneID] || seen[b.SceneID] || native[b.SourceLocationID] || (b.SourceLocationID != "" && !nativeWorldKey.MatchString(b.SourceLocationID)) {
				return ErrInvalid
			}
			seen[b.SceneID] = true
			native[b.SourceLocationID] = true
		}
	}
	if !worldText(a.Opening.Narration, 1500) || len(a.Opening.Lines) > 64 || len(a.Opening.Suggestions) > 16 {
		return ErrInvalid
	}
	for _, s := range a.Opening.Suggestions {
		if !worldText(s, 1000) || s == "" {
			return ErrInvalid
		}
	}
	for _, line := range a.Opening.Lines {
		if !chars[line.CharacterID] || !worldText(line.Action, 600) || !worldText(line.Dialogue, 2000) || !worldText(line.SpeechDirection, 500) {
			return ErrInvalid
		}
	}
	if len(a.StatusItems) > 12 || len(a.LocationDetails) > 128 || len(a.MediaDeclarations) > 128 {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for _, item := range a.StatusItems {
		if !nativeWorldKey.MatchString(item.ID) || seen[item.ID] || !worldText(item.Name, 40) || strings.TrimSpace(item.Name) == "" || !worldText(item.InitialValue, 120) || !worldText(item.Unit, 12) || !worldText(item.Rule, 1000) || item.Minimum < -1000000 || item.Maximum > 1000000 || item.Minimum > item.Maximum {
			return ErrInvalid
		}
		seen[item.ID] = true
		switch item.Kind {
		case "text":
			if strings.TrimSpace(item.InitialValue) == "" {
				return ErrInvalid
			}
		case "number":
			n, e := strconv.ParseInt(item.InitialValue, 10, 64)
			if e != nil || n < item.Minimum || n > item.Maximum {
				return ErrInvalid
			}
		default:
			return ErrInvalid
		}
	}
	seen = map[string]bool{}
	for _, d := range a.LocationDetails {
		if !scenes[d.SceneID] || seen[d.SceneID] || !worldText(d.Description, 6000) {
			return ErrInvalid
		}
		seen[d.SceneID] = true
	}
	for _, m := range a.MediaDeclarations {
		if !worldText(m.SourceKey, 128) || !worldText(m.URI, 2048) || (m.SceneID != nil && !scenes[*m.SceneID]) || (m.CharacterID != nil && !chars[*m.CharacterID]) || (m.SourceRoleID != nil && !nativeWorldID(*m.SourceRoleID)) || (m.SourceRoleVersionID != nil && !nativeWorldID(*m.SourceRoleVersionID)) || (m.DurationMS != nil && *m.DurationMS > 2147483647) || (m.OpeningLineIndex != nil && *m.OpeningLineIndex >= uint64(len(a.Opening.Lines))) {
			return ErrInvalid
		}
		switch m.Kind {
		case "world_cover":
			if m.SceneID != nil || m.CharacterID != nil || m.OpeningLineIndex != nil {
				return ErrInvalid
			}
		case "scene_background":
			if m.SceneID == nil || m.CharacterID != nil || m.OpeningLineIndex != nil {
				return ErrInvalid
			}
		case "opening_voice":
			if m.CharacterID == nil || m.OpeningLineIndex == nil || a.Opening.Lines[*m.OpeningLineIndex].CharacterID != *m.CharacterID {
				return ErrInvalid
			}
		default:
			return ErrInvalid
		}
	}
	return nil
}
