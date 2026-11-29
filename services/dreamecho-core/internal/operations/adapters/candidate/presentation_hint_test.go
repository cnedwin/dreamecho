package candidate_test

import (
	"testing"
)

func publicHint(a map[string]any) (map[string]any, map[string]any) {
	p := a["actorProposals"].([]any)[0].(map[string]any)
	r := a["actorReceipts"].([]any)[0].(map[string]any)
	h := map[string]any{"kind": "presentation_intent", "speakerCharacterId": r["observerCharacterId"], "expression": "smile", "gesture": "nod", "intensity": 67}
	p["items"] = append(p["items"].([]any), h)
	return p, h
}

func TestPresentationHintAdmissionAddsNoWorldAction(t *testing.T) {
	d, a, b := fixture(t)
	p, _ := publicHint(a)
	seal(p)
	seal(a)
	proposal, err := d.DecodeCandidate(encode(a), b)
	if err != nil || len(proposal.PerformedActions) != 0 || len(proposal.RelationshipChanges) != 0 {
		t.Fatalf("finite hint gained world authority: %+v %v", proposal, err)
	}
}

// Recompute both untrusted digests so these cases exercise receipt/schema
// authority instead of merely failing a stale checksum.
func TestPresentationHintRejectsResealedActorOrWireSubstitution(t *testing.T) {
	cases := map[string]func(map[string]any, map[string]any){
		"another actor":               func(p, h map[string]any) { h["speakerCharacterId"] = "de_character_11111111111111111111111111" },
		"model supplied audience":     func(p, h map[string]any) { h["audience"] = p["outputAudience"] },
		"model supplied world action": func(p, h map[string]any) { h["action"] = "record_observation" },
		"unknown expression":          func(p, h map[string]any) { h["expression"] = "secretly_in_love" },
		"unknown gesture":             func(p, h map[string]any) { h["gesture"] = "execute_script" },
		"fractional intensity":        func(p, h map[string]any) { h["intensity"] = 0.7 },
		"negative intensity":          func(p, h map[string]any) { h["intensity"] = -1 },
		"oversized intensity":         func(p, h map[string]any) { h["intensity"] = 101 },
		"missing intensity":           func(p, h map[string]any) { delete(h, "intensity") },
		"different step":              func(p, h map[string]any) { p["stepId"] = "de_step_11111111111111111111111111" },
		"different context":           func(p, h map[string]any) { p["contextId"] = "de_context_11111111111111111111111111" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			d, a, b := fixture(t)
			p, h := publicHint(a)
			change(p, h)
			seal(p)
			seal(a)
			if _, err := d.DecodeCandidate(encode(a), b); err == nil {
				t.Fatal("resealed presentation hint bypassed actor or finite-wire authority")
			}
		})
	}
}

func TestPresentationHintRejectsPublicShapeBeforePreparation(t *testing.T) {
	for _, name := range []string{"duplicate", "unpaired", "dialogue-budget"} {
		t.Run(name, func(t *testing.T) {
			d, a, b := fixture(t)
			p, hint := publicHint(a)
			items := p["items"].([]any)
			switch name {
			case "duplicate":
				p["items"] = append(items, hint)
			case "unpaired":
				p["items"] = []any{hint}
			case "dialogue-budget":
				many := []any{hint}
				for n := 0; n < 17; n++ {
					many = append(many, items[0])
				}
				p["items"] = many
			}
			seal(p)
			seal(a)
			if _, err := d.DecodeCandidate(encode(a), b); err == nil {
				t.Fatal("public stage shape that cannot compile reached preparation")
			}
		})
	}
}
