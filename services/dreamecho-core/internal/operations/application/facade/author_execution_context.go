package facade

import (
	"bytes"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

var authorLocale = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$`)
var authorContextHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func authorCanonical(raw []byte, max int) ([]byte, error) {
	if len(raw) == 0 || len(raw) > max || !utf8.Valid(raw) {
		return nil, domain.ErrAuthorExecutionInvalid
	}
	out, e := canonical(raw)
	if e != nil || !bytes.Equal(raw, out) {
		return nil, domain.ErrAuthorExecutionInvalid
	}
	return append([]byte{}, raw...), nil
}
func authorShape(v AuthorExecutionValidator, name string, raw []byte, max int) bool {
	_, e := authorCanonical(raw, max)
	return e == nil && v != nil && v.Validate("#/$defs/"+name, raw) == nil
}
func authorBaseline(v AuthorExecutionValidator, b AuthorEditorBaseline) bool {
	if _, e := authorCanonical(b.CanonicalFieldsJSON, 131072); e != nil {
		return false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(b.CanonicalFieldsJSON, &fields) != nil {
		return false
	}
	source := b.Source
	if source.Source != nil || source.Revision < 1 || source.Revision > 9007199254740991 || !authorContextHash.MatchString(source.ContentHash) {
		return false
	}
	if b.ProjectionKind == "character_public_v1" {
		if source.Kind != "character_revision" || source.PackageID != "" || source.DraftID != "" || !domain.ValidPerformancePolicyID(source.CharacterAssetID, "characterasset") || len(fields) != 3 || v.Validate("#/$defs/CharacterAssetDisplayName", fields["displayName"]) != nil || v.Validate("#/$defs/CharacterAssetPublicDescription", fields["publicDescription"]) != nil {
			return false
		}
		var tags []json.RawMessage
		if json.Unmarshal(fields["tags"], &tags) != nil || tags == nil || len(tags) > 16 {
			return false
		}
		seen := map[string]bool{}
		for _, tag := range tags {
			var s string
			if v.Validate("#/$defs/CharacterAssetTag", tag) != nil || json.Unmarshal(tag, &s) != nil || seen[s] {
				return false
			}
			seen[s] = true
		}
		return true
	}
	if b.ProjectionKind != "world_synopsis_v1" || source.Kind != "world_draft_revision" || source.CharacterAssetID != "" || !domain.ValidPerformancePolicyID(source.PackageID, "package") || !domain.ValidPerformancePolicyID(source.DraftID, "draft") || len(fields) != 2 {
		return false
	}
	for k, max := range map[string]int{"title": 256, "synopsis": 8192} {
		var text string
		if json.Unmarshal(fields[k], &text) != nil || !utf8.ValidString(text) || utf8.RuneCountInString(text) < 1 || utf8.RuneCountInString(text) > max {
			return false
		}
	}
	return true
}
func cloneAuthorContext(v AuthorSyntheticContext) AuthorSyntheticContext {
	v.CanonicalInputJSON = append([]byte{}, v.CanonicalInputJSON...)
	v.CanonicalParametersJSON = append([]byte{}, v.CanonicalParametersJSON...)
	v.EditorBaseline.CanonicalFieldsJSON = append([]byte{}, v.EditorBaseline.CanonicalFieldsJSON...)
	if v.DirectReferences != nil {
		v.DirectReferences = append([]AuthorDirectReference{}, v.DirectReferences...)
		for i := range v.DirectReferences {
			v.DirectReferences[i].CanonicalPayloadJSON = append([]byte{}, v.DirectReferences[i].CanonicalPayloadJSON...)
		}
	}
	return v
}
func compileAuthorContext(v AuthorExecutionValidator, r AuthorExecutionPreflightRequest, h AuthorSyntheticHandlerDescription, configurationHash string) (AuthorSyntheticContext, []byte, string, error) {
	empty := AuthorSyntheticContext{}
	if !authorShape(v, "PerformanceAuthorInputV1", r.CanonicalInputJSON, 262144) || r.DirectReferences == nil || len(r.DirectReferences) > 16 || !authorBaseline(v, r.EditorBaseline) || !authorLocale.MatchString(r.Locale) || !authorContextHash.MatchString(configurationHash) {
		return empty, nil, "", domain.ErrAuthorExecutionInvalid
	}
	parameterSchema := "PerformanceTextParametersV1"
	if r.Capability == "ugc_tags" {
		parameterSchema = "PerformanceTagParametersV1"
	} else if r.Capability != "ugc_text" {
		return empty, nil, "", domain.ErrAuthorExecutionInvalid
	}
	if !authorShape(v, parameterSchema, r.CanonicalParametersJSON, 16384) {
		return empty, nil, "", domain.ErrAuthorExecutionInvalid
	}
	var input commerce.PerformanceAuthorInstructionInput
	if json.Unmarshal(r.CanonicalInputJSON, &input) != nil || len(input.ReferenceSources) != len(r.DirectReferences) {
		return empty, nil, "", domain.ErrAuthorExecutionInvalid
	}
	owner, e := content.GenerationSourceScopeHash(content.Scope{TenantID: r.Scope.TenantID, PrincipalID: r.Scope.PrincipalID, Region: r.Scope.Region})
	if e != nil {
		return empty, nil, "", domain.ErrAuthorExecutionInvalid
	}
	for i, ref := range r.DirectReferences {
		if ref.Source != input.ReferenceSources[i] || ref.Source.OwnerScopeHash != owner || domain.PerformancePolicyRawHash(ref.CanonicalPayloadJSON) != ref.Source.ContentHash {
			return empty, nil, "", domain.ErrAuthorExecutionInvalid
		}
		schema := "PerformanceAuthorResultPayloadV1"
		limit := 1048576
		if ref.Kind == "INPUT" {
			schema = "PerformanceAuthorInputV1"
			limit = 262144
		} else if ref.Kind != "RESULT" {
			return empty, nil, "", domain.ErrAuthorExecutionInvalid
		}
		if !authorShape(v, schema, ref.CanonicalPayloadJSON, limit) {
			return empty, nil, "", domain.ErrAuthorExecutionInvalid
		}
	}
	ctx := cloneAuthorContext(AuthorSyntheticContext{SchemaVersion: "1", Capability: r.Capability, RecipeKey: h.HandlerKey, RecipeVersion: h.RecipeVersion, ConfigurationHash: configurationHash, CanonicalInputJSON: r.CanonicalInputJSON, DirectReferences: r.DirectReferences, EditorBaseline: r.EditorBaseline, Locale: r.Locale, CanonicalParametersJSON: r.CanonicalParametersJSON})
	raw, e := canonical(mustPolicyJSON(ctx))
	if e != nil {
		return empty, nil, "", domain.ErrAuthorExecutionInvalid
	}
	if domain.ValidateAuthorExecutionContextBytes(uint64(len(raw))) != nil {
		return empty, nil, "", domain.ErrAuthorExecutionContextLimit
	}
	return ctx, raw, domain.PerformancePolicyRawHash(raw), nil
}

// AuthorExecutionConfiguration binds actual published S1 metadata and each
// registered offer's exact route and ordered models. Prices remain in Commerce.
func AuthorExecutionConfiguration(source domain.PerformancePolicySnapshot, handler AuthorSyntheticHandlerDescription, capabilities, offerKeys []string) ([]byte, string, error) {
	if source.Validate() != nil || capabilities == nil || offerKeys == nil {
		return nil, "", domain.ErrAuthorExecutionInvalid
	}
	var definition domain.PerformancePolicyDefinitionV1
	if json.Unmarshal(source.DefinitionJSON, &definition) != nil {
		return nil, "", domain.ErrAuthorExecutionInvalid
	}
	if _, e := domain.NewPerformancePolicy(definition); e != nil {
		return nil, "", e
	}
	wanted := map[string]bool{}
	for _, k := range offerKeys {
		if wanted[k] {
			return nil, "", domain.ErrAuthorExecutionInvalid
		}
		wanted[k] = true
	}
	caps := map[string]bool{}
	for _, c := range capabilities {
		if (c != "ugc_text" && c != "ugc_tags") || caps[c] {
			return nil, "", domain.ErrAuthorExecutionInvalid
		}
		caps[c] = true
	}
	models := map[string]domain.PerformanceModelV1{}
	for _, m := range definition.Models {
		models[m.Key] = m
	}
	routes := map[string]domain.PerformanceRouteV1{}
	for _, r := range definition.Routes {
		routes[r.Key] = r
	}
	offers := []any{}
	keys := append([]string{}, offerKeys...)
	sort.Strings(keys)
	for _, key := range keys {
		found := false
		for _, offer := range definition.Offers {
			if offer.Key != key {
				continue
			}
			if !caps[string(offer.Capability)] || !offer.Enabled || !offer.UserSelectable {
				return nil, "", domain.ErrAuthorExecutionUnavailable
			}
			route, ok := routes[offer.RouteKey]
			if !ok || route.Capability != offer.Capability {
				return nil, "", domain.ErrAuthorExecutionInvalid
			}
			ordered := []domain.PerformanceModelV1{}
			for _, mk := range append([]string{route.PrimaryModelKey}, route.BackupModelKeys...) {
				m, ok := models[mk]
				if !ok || !m.Enabled || m.Capability != offer.Capability {
					return nil, "", domain.ErrAuthorExecutionUnavailable
				}
				ordered = append(ordered, m)
			}
			offers = append(offers, map[string]any{"offer": offer, "route": route, "models": ordered})
			found = true
			break
		}
		if !found {
			return nil, "", domain.ErrAuthorExecutionUnavailable
		}
	}
	raw, e := canonical(mustPolicyJSON(map[string]any{"schemaVersion": "1", "kind": authorExecutionConfigurationKind(handler), "sourcePolicy": source.Metadata, "handler": map[string]any{"handlerKey": handler.HandlerKey, "handlerVersion": handler.HandlerVersion, "recipeVersion": handler.RecipeVersion}, "offers": offers}))
	if e != nil || len(raw) > 262144 {
		return nil, "", domain.ErrAuthorExecutionInvalid
	}
	return raw, domain.PerformancePolicyRawHash(raw), nil
}

type localSyntheticAuthorHandler struct{}

func NewLocalSyntheticAuthorHandler() AuthorSyntheticHandler      { return &localSyntheticAuthorHandler{} }
func (*localSyntheticAuthorHandler) authorSyntheticLocalHandler() {}
func (*localSyntheticAuthorHandler) Describe() AuthorSyntheticHandlerDescription {
	return AuthorSyntheticHandlerDescription{HandlerKey: "local_author_echo_v1", HandlerVersion: domain.PerformancePolicyRawHash([]byte("dreamecho.local.author.synthetic.handler.v1")), RecipeVersion: domain.PerformancePolicyRawHash([]byte("dreamecho.local.author.echo-prefix-and-distinct-short-words.v1")), Capabilities: []string{"ugc_text", "ugc_tags"}}
}
func (*localSyntheticAuthorHandler) Generate(ctx AuthorSyntheticContext) (AuthorSyntheticResult, error) {
	var input commerce.PerformanceAuthorInstructionInput
	var parameters struct {
		Kind                                       string
		MaxOutputTokens, MaxTags, MaxTagCharacters uint64
	}
	if json.Unmarshal(ctx.CanonicalInputJSON, &input) != nil || json.Unmarshal(ctx.CanonicalParametersJSON, &parameters) != nil || parameters.MaxOutputTokens < 1 {
		return AuthorSyntheticResult{}, domain.ErrAuthorExecutionInvalid
	}
	var value any
	if ctx.Capability == "ugc_text" && parameters.Kind == "text" {
		var fields struct{ DisplayName, Title string }
		if json.Unmarshal(ctx.EditorBaseline.CanonicalFieldsJSON, &fields) != nil {
			return AuthorSyntheticResult{}, domain.ErrAuthorExecutionInvalid
		}
		name := fields.DisplayName
		if name == "" {
			name = fields.Title
		}
		prefix := "Local synthetic example: "
		if strings.HasPrefix(ctx.Locale, "zh") {
			prefix = "本地合成示例："
		}
		runes := []rune(prefix + name + "\n" + input.Instruction)
		limit := parameters.MaxOutputTokens
		if limit > 4000 {
			limit = 4000
		}
		if uint64(len(runes)) > limit {
			runes = runes[:limit]
		}
		value = map[string]any{"kind": "text", "text": string(runes)}
	} else if ctx.Capability == "ugc_tags" && parameters.Kind == "tags" && parameters.MaxTags >= 1 && parameters.MaxTags <= 16 && parameters.MaxTagCharacters == 40 {
		tags := []string{}
		seen := map[string]bool{}
		units := uint64(0)
		for _, word := range strings.Fields(input.Instruction) {
			cost := uint64(utf8.RuneCountInString(word))
			control := false
			for _, r := range word {
				if r < 32 || r == 127 {
					control = true
				}
			}
			if control || cost < 1 || cost > 40 || seen[word] || units+cost > parameters.MaxOutputTokens {
				continue
			}
			seen[word] = true
			tags = append(tags, word)
			units += cost
			if uint64(len(tags)) == parameters.MaxTags {
				break
			}
		}
		value = map[string]any{"kind": "tags", "tags": tags}
	} else {
		return AuthorSyntheticResult{}, domain.ErrAuthorExecutionInvalid
	}
	raw, e := canonical(mustPolicyJSON(value))
	if e != nil || len(raw) > 1048576 {
		return AuthorSyntheticResult{}, domain.ErrAuthorExecutionInvalid
	}
	return AuthorSyntheticResult{CanonicalPayloadJSON: raw}, nil
}
