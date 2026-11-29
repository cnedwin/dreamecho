package facade

import (
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func authorContextTestValidator(t *testing.T) *wire.Validator {
	t.Helper()
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func authorContextTestRequest(t *testing.T) AuthorExecutionPreflightRequest {
	t.Helper()
	h := "sha256:" + strings.Repeat("a", 64)
	return AuthorExecutionPreflightRequest{Scope: Scope{TenantID: "de_tenant_" + strings.Repeat("0", 26), PrincipalID: "de_principal_" + strings.Repeat("0", 26), Region: "test"}, Capability: "ugc_text", OfferKey: "text", CanonicalInputJSON: []byte(`{"instruction":"Keep é and é exact","kind":"author_instruction","referenceSources":[]}`), DirectReferences: []AuthorDirectReference{}, EditorBaseline: AuthorEditorBaseline{Source: content.GenerationDependencyReference{Kind: "character_revision", CharacterAssetID: "de_characterasset_" + strings.Repeat("0", 26), Revision: 1, ContentHash: h}, ProjectionKind: "character_public_v1", CanonicalFieldsJSON: []byte(`{"displayName":"Character","publicDescription":"Saved source","tags":[]}`)}, Locale: "en-US", CanonicalParametersJSON: []byte(`{"kind":"text","maxOutputTokens":1024}`)}
}
func TestAuthorSyntheticContextKeepsCompletePureDataAndNoAuthority(t *testing.T) {
	v := authorContextTestRequest(t)
	handler := NewLocalSyntheticAuthorHandler()
	context, raw, h, e := compileAuthorContext(authorContextTestValidator(t), v, handler.Describe(), "sha256:"+strings.Repeat("c", 64))
	if e != nil {
		t.Fatal(e)
	}
	if len(raw) == 0 || h != domain.PerformancePolicyRawHash(raw) || !strings.Contains(string(raw), "Keep é and é exact") {
		t.Fatal("context lost exact input")
	}
	for _, secret := range []string{"leaseEpoch", "claimId", "runnerId", "assignedServiceLogin", "authorizationVersion", "admissionHash"} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("authority leaked into pure context", secret)
		}
	}
	v.CanonicalInputJSON[0] = '!'
	if !json.Valid(context.CanonicalInputJSON) {
		t.Fatal("context aliases caller")
	}
}
func TestAuthorSyntheticContextRejectsOmittedDirectReferenceBeforeFunding(t *testing.T) {
	v := authorContextTestRequest(t)
	owner, _ := content.GenerationSourceScopeHash(content.Scope{TenantID: v.Scope.TenantID, PrincipalID: v.Scope.PrincipalID, Region: v.Scope.Region})
	payload := []byte(`{"kind":"text","text":"explicit direct"}`)
	ref := commerce.PerformanceGenerationSourceReference{OwnerScopeHash: owner, SourceID: "de_gensource_" + strings.Repeat("0", 26), SourceRevision: 1, ContentHash: domain.PerformancePolicyRawHash(payload)}
	v.CanonicalInputJSON, _ = canonical(mustPolicyJSON(map[string]any{"kind": "author_instruction", "instruction": "Read exact ref", "referenceSources": []commerce.PerformanceGenerationSourceReference{ref}}))
	if _, _, _, e := compileAuthorContext(authorContextTestValidator(t), v, NewLocalSyntheticAuthorHandler().Describe(), "sha256:"+strings.Repeat("c", 64)); e == nil {
		t.Fatal("missing selected reference silently dropped")
	}
	v.DirectReferences = []AuthorDirectReference{{Source: ref, Kind: "RESULT", CanonicalPayloadJSON: payload}}
	if _, _, _, e := compileAuthorContext(authorContextTestValidator(t), v, NewLocalSyntheticAuthorHandler().Describe(), "sha256:"+strings.Repeat("c", 64)); e != nil {
		t.Fatal(e)
	}
}
func TestAuthorSyntheticHandlerIsExplicitLocalBoundedAndReturnsValidEmptyTags(t *testing.T) {
	v := authorContextTestRequest(t)
	v.Capability = "ugc_tags"
	v.CanonicalParametersJSON = []byte(`{"kind":"tags","maxOutputTokens":1,"maxTagCharacters":40,"maxTags":1}`)
	ctx, _, _, e := compileAuthorContext(authorContextTestValidator(t), v, NewLocalSyntheticAuthorHandler().Describe(), "sha256:"+strings.Repeat("c", 64))
	if e != nil {
		t.Fatal(e)
	}
	result, e := NewLocalSyntheticAuthorHandler().Generate(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = authorContextTestValidator(t).Validate("#/$defs/PerformanceAuthorTagsResultV1", result.CanonicalPayloadJSON); e != nil {
		t.Fatal(e)
	}
}

func TestAuthorSyntheticContextRejectsHiddenOrCrossKindBaselineReferences(t *testing.T) {
	validator := authorContextTestValidator(t)
	for _, mutate := range []func(*AuthorEditorBaseline){
		func(b *AuthorEditorBaseline) { b.Source.Source = &content.GenerationSourceReference{} },
		func(b *AuthorEditorBaseline) { b.Source.PackageID = "de_package_" + strings.Repeat("0", 26) },
		func(b *AuthorEditorBaseline) { b.Source.DraftID = "de_draft_" + strings.Repeat("0", 26) },
		func(b *AuthorEditorBaseline) {
			b.CanonicalFieldsJSON = []byte(`{"displayName":"Character","privateCognition":"hidden","publicDescription":"Saved source","tags":[]}`)
		},
	} {
		r := authorContextTestRequest(t)
		mutate(&r.EditorBaseline)
		if _, _, _, e := compileAuthorContext(validator, r, NewLocalSyntheticAuthorHandler().Describe(), "sha256:"+strings.Repeat("c", 64)); e == nil {
			t.Error("unapproved baseline identity or field entered pure context")
		}
	}
}

func TestAuthorSyntheticHandlerUsesPublicBaselineAndRejectsControlWordsAsTags(t *testing.T) {
	r := authorContextTestRequest(t)
	validator := authorContextTestValidator(t)
	handler := NewLocalSyntheticAuthorHandler()
	ctx, _, _, e := compileAuthorContext(validator, r, handler.Describe(), "sha256:"+strings.Repeat("c", 64))
	if e != nil {
		t.Fatal(e)
	}
	result, e := handler.Generate(ctx)
	if e != nil || !strings.Contains(string(result.CanonicalPayloadJSON), "Character") {
		t.Fatal("public baseline name lost when tags array exists", e)
	}
	r.Capability = "ugc_tags"
	r.CanonicalInputJSON = []byte(`{"instruction":"bad\u0000word good good bad\u007fword second third","kind":"author_instruction","referenceSources":[]}`)
	r.CanonicalInputJSON, e = canonical(r.CanonicalInputJSON)
	if e != nil {
		t.Fatal(e)
	}
	r.CanonicalParametersJSON = []byte(`{"kind":"tags","maxOutputTokens":1024,"maxTagCharacters":40,"maxTags":2}`)
	ctx, _, _, e = compileAuthorContext(validator, r, handler.Describe(), "sha256:"+strings.Repeat("c", 64))
	if e != nil {
		t.Fatal(e)
	}
	result, e = handler.Generate(ctx)
	if e != nil || !authorExecutionResultSupported(validator, r.Capability, r.CanonicalParametersJSON, result.CanonicalPayloadJSON) {
		t.Fatal("synthetic tags violate frozen result constraints", e)
	}
	if string(result.CanonicalPayloadJSON) != `{"kind":"tags","tags":["good","second"]}` {
		t.Fatal("controls, duplicates or maxTags changed the expected local recipe")
	}
}
