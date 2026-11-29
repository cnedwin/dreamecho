package postgres

import (
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPrivatePersonaBodyBinding(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	load := func(name string) []byte {
		b, e := os.ReadFile(filepath.Join(root, name))
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	v, e := wire.NewValidator(load("contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	contextJSON := load("contracts/examples/accepted/PersonaLearningPublicActorContextV1.json")
	resultJSON := load("contracts/examples/accepted/RuntimePrivatePersonaResultV1.json")
	var p personaEnvelope
	if json.Unmarshal(contextJSON, &p) != nil {
		t.Fatal("fixture")
	}
	s := domain.Scope{TenantID: p.ReadScope.Scope.TenantID, InstanceID: p.ReadScope.Scope.InstanceID, BranchID: p.ReadScope.Scope.BranchID, PrincipalID: p.PersonaLearning.SubjectID}
	c := domain.PrivatePersonaStage{Binding: domain.PrivatePersonaBinding{TurnID: p.TurnID, RunID: p.RunID}, ObserverID: p.ReadScope.ObserverCharacterID, SourceID: "de_source_00000000000000000000000001", ContextJSON: contextJSON, ResultJSON: resultJSON, Parents: p.SourceManifest.Sources}
	r := NewRepository(v)
	if _, _, e := personaEncode(r, s, c); e != nil {
		t.Fatal(e)
	}
	extra := c
	extra.Parents = append(append([]domain.SourceRef{}, c.Parents...), domain.SourceRef{SourceID: "de_source_00000000000000000000000002", SourceRevision: 1, ContentHash: c.Parents[0].ContentHash})
	if _, _, e = personaEncode(r, s, extra); e != nil {
		t.Fatal("working input must be accepted", e)
	}
	missing := extra
	missing.Parents = extra.Parents[1:]
	if _, _, e = personaEncode(r, s, missing); e == nil {
		t.Fatal("context source omitted")
	}
	bad := c
	bad.ObserverID = "de_character_00000000000000000000000001"
	if _, _, e = personaEncode(r, s, bad); e == nil {
		t.Fatal("observer mismatch accepted")
	}
	bad = c
	bad.Parents = nil
	if _, _, e = personaEncode(r, s, bad); e == nil {
		t.Fatal("missing lineage accepted")
	}
	bad = c
	bad.Binding.RunID = "de_run_00000000000000000000000001"
	if _, _, e = personaEncode(r, s, bad); e == nil {
		t.Fatal("run mismatch accepted")
	}
}
