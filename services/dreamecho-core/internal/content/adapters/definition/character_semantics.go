package definition

import (
	"encoding/json"
	"math/big"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"dreamecho.local/core/internal/content/domain"
)

// These structures inspect relationships in an already schema-validated original
// JSON body. The complete original body, rather than this partial view, is kept
// and hashed. No material declaration is fetched or admitted as an asset.
type characterVoiceBinding struct{ Kind, MaterialKey string }
type characterScenario struct {
	Key, Scenario        string
	OpeningKey           *string
	Binding              *characterVoiceBinding
	CandidateMaterialKey *string
}
type characterCardSemantics struct {
	SchemaVersion string
	Tags          []string
	Extensions    []struct{ Namespace, Key string }
	Portrayal     struct {
		Openings          []struct{ Key string }
		DefaultOpeningKey *string
		DialogueExamples  []struct{ Key string }
	}
	Knowledge struct{ Entries []struct{ Key string } }
	Media     struct {
		Materials []struct {
			Key, Kind string
			Locator   struct{ Kind, URL string }
		}
		PortraitMaterialKey, MotionMaterialKey *string
		Voice                                  struct {
			Binding *characterVoiceBinding
			Samples []struct {
				Key, Scenario, MaterialKey string
				OpeningKey                 *string
			}
			DefaultSampleKey *string
			DynamicSpeed     *struct{ Minimum, Maximum json.Number }
		}
	}
	Creation struct {
		Image struct {
			InputMaterialKey                             *string
			ReferenceMaterialKeys, CandidateMaterialKeys []string
			StylePromptVariants                          []struct{ StyleKey string }
		}
		Motion struct {
			FirstFrameMaterialKey                        *string
			ReferenceMaterialKeys, CandidateMaterialKeys []string
		}
		VoiceClone struct {
			SourceMaterialKeys []string
			Candidates         []struct {
				Key               string
				Binding           characterVoiceBinding
				SampleMaterialKey *string
			}
		}
		Auditions []characterScenario
	}
}

// validateCharacterSemantics runs before JCS so an original decimal interval
// cannot become valid merely because its endpoints round to the same float.
func validateCharacterSemantics(raw []byte) error {
	var card characterCardSemantics
	if json.Unmarshal(raw, &card) != nil {
		return domain.ErrInvalid
	}
	tags := map[string]bool{}
	for _, tag := range card.Tags {
		if tags[tag] {
			return domain.ErrInvalid
		}
		tags[tag] = true
	}
	extensions := map[string]bool{}
	for _, ext := range card.Extensions {
		k := ext.Namespace + "\x00" + ext.Key
		if extensions[k] {
			return domain.ErrInvalid
		}
		extensions[k] = true
	}
	if card.SchemaVersion == "" {
		return nil
	}
	if card.SchemaVersion != "2" && card.SchemaVersion != "3" && card.SchemaVersion != "4" && card.SchemaVersion != "5" {
		return domain.ErrInvalid
	}
	if card.SchemaVersion == "3" || card.SchemaVersion == "4" || card.SchemaVersion == "5" {
		styleKeys := make(map[string]bool, len(card.Creation.Image.StylePromptVariants))
		for _, variant := range card.Creation.Image.StylePromptVariants {
			// Empty and canonically equivalent Unicode keys remain literal author
			// values. Only the exact same decoded string is a duplicate.
			if styleKeys[variant.StyleKey] {
				return domain.ErrInvalid
			}
			styleKeys[variant.StyleKey] = true
		}
	}
	materials := make(map[string]string, len(card.Media.Materials))
	for _, material := range card.Media.Materials {
		if _, exists := materials[material.Key]; exists {
			return domain.ErrInvalid
		}
		materials[material.Key] = material.Kind
		if material.Locator.Kind == "https_url" && !validCharacterMaterialURL(material.Locator.URL) {
			return domain.ErrInvalid
		}
	}
	check := func(key *string, kind string) bool { return key == nil || materials[*key] == kind }
	checkMany := func(keys []string, kind string) bool {
		for _, key := range keys {
			if materials[key] != kind {
				return false
			}
		}
		return true
	}
	checkBinding := func(binding *characterVoiceBinding) bool {
		return binding == nil || binding.Kind != "clone_material" || materials[binding.MaterialKey] == "audio"
	}
	openings := map[string]bool{}
	for _, v := range card.Portrayal.Openings {
		if openings[v.Key] {
			return domain.ErrInvalid
		}
		openings[v.Key] = true
	}
	if !validCharacterDefault(openings, card.Portrayal.DefaultOpeningKey) {
		return domain.ErrInvalid
	}
	checkOpening := func(scenario string, key *string) bool {
		if key == nil {
			return true
		}
		return scenario == "opening" && openings[*key]
	}
	keys := map[string]bool{}
	for _, v := range card.Portrayal.DialogueExamples {
		if keys[v.Key] {
			return domain.ErrInvalid
		}
		keys[v.Key] = true
	}
	keys = map[string]bool{}
	for _, v := range card.Knowledge.Entries {
		if keys[v.Key] {
			return domain.ErrInvalid
		}
		keys[v.Key] = true
	}
	if !check(card.Media.PortraitMaterialKey, "image") || !check(card.Media.MotionMaterialKey, "video") || !checkBinding(card.Media.Voice.Binding) {
		return domain.ErrInvalid
	}
	samples := map[string]bool{}
	for _, sample := range card.Media.Voice.Samples {
		if samples[sample.Key] || materials[sample.MaterialKey] != "audio" || !checkOpening(sample.Scenario, sample.OpeningKey) {
			return domain.ErrInvalid
		}
		samples[sample.Key] = true
	}
	if !validCharacterDefault(samples, card.Media.Voice.DefaultSampleKey) {
		return domain.ErrInvalid
	}
	if speed := card.Media.Voice.DynamicSpeed; speed != nil {
		minimum, minOK := new(big.Rat).SetString(string(speed.Minimum))
		maximum, maxOK := new(big.Rat).SetString(string(speed.Maximum))
		if !minOK || !maxOK || minimum.Cmp(maximum) > 0 {
			return domain.ErrInvalid
		}
	}
	image, motion, clone := card.Creation.Image, card.Creation.Motion, card.Creation.VoiceClone
	if !check(image.InputMaterialKey, "image") || !checkMany(image.ReferenceMaterialKeys, "image") || !checkMany(image.CandidateMaterialKeys, "image") || !check(motion.FirstFrameMaterialKey, "image") || !checkMany(motion.ReferenceMaterialKeys, "image") || !checkMany(motion.CandidateMaterialKeys, "video") || !checkMany(clone.SourceMaterialKeys, "audio") {
		return domain.ErrInvalid
	}
	keys = map[string]bool{}
	for _, candidate := range clone.Candidates {
		if keys[candidate.Key] || !checkBinding(&candidate.Binding) || !check(candidate.SampleMaterialKey, "audio") {
			return domain.ErrInvalid
		}
		keys[candidate.Key] = true
	}
	keys = map[string]bool{}
	for _, audition := range card.Creation.Auditions {
		if keys[audition.Key] || !checkBinding(audition.Binding) || !check(audition.CandidateMaterialKey, "audio") || !checkOpening(audition.Scenario, audition.OpeningKey) {
			return domain.ErrInvalid
		}
		keys[audition.Key] = true
	}
	return nil
}

func validCharacterDefault(keys map[string]bool, selected *string) bool {
	if len(keys) == 0 {
		return selected == nil
	}
	return selected != nil && keys[*selected]
}

func validCharacterMaterialURL(raw string) bool {
	if strings.Contains(raw, `\`) || strings.IndexFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return false
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] == '%' {
			if i+2 >= len(raw) || !characterHex(raw[i+1]) || !characterHex(raw[i+2]) {
				return false
			}
			i += 2
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || parsed.Opaque != "" {
		return false
	}
	for _, c := range []byte(parsed.Host) {
		if c >= 0x80 || c == '%' {
			return false
		}
	}
	host := parsed.Hostname()
	if strings.HasPrefix(parsed.Host, "[") {
		address, e := netip.ParseAddr(host)
		if e != nil || !address.Is6() || address.Zone() != "" || !strings.HasPrefix(parsed.Host, "[") {
			return false
		}
	} else if strings.Contains(host, ":") || !validCharacterMaterialDNS(host) {
		return false
	}
	if port := parsed.Port(); port != "" {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return false
		}
	}
	return true
}

func characterHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'A' && c <= 'F' || c >= 'a' && c <= 'f'
}
func characterDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range []byte(s) {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
func validCharacterMaterialDNS(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	trimmed := strings.TrimSuffix(host, ".")
	labels := strings.Split(trimmed, ".")
	for _, label := range labels {
		if len(label) < 1 || len(label) > 63 || strings.HasPrefix(strings.ToLower(label), "xn--") || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range []byte(label) {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	last := labels[len(labels)-1]
	hexNumeric := strings.HasPrefix(strings.ToLower(last), "0x")
	if hexNumeric {
		for _, c := range []byte(last[2:]) {
			if !characterHex(c) {
				hexNumeric = false
				break
			}
		}
	}
	if characterDigits(last) || hexNumeric {
		if host != trimmed || len(labels) != 4 {
			return false
		}
		for _, label := range labels {
			if !characterDigits(label) || len(label) > 1 && label[0] == '0' {
				return false
			}
			if _, e := strconv.ParseUint(label, 10, 8); e != nil {
				return false
			}
		}
	}
	return true
}
