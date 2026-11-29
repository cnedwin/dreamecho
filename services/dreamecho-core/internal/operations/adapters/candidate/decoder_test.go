package candidate_test

import (
	adapter "dreamecho.local/core/internal/operations/adapters/candidate"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func encode(v any) []byte    { b, _ := json.Marshal(v); return b }
func valueHash(v any) string { h, _ := wire.CanonicalHash(encode(v)); return h }
func seal(v map[string]any)  { delete(v, "proposalDigest"); v["proposalDigest"] = valueHash(v) }
func fixture(t *testing.T) (*adapter.Decoder, map[string]any, core.CandidateBinding) {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	raw, e := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	raw, e = os.ReadFile(filepath.Join(root, "contracts/examples/accepted/AgentProposal.json"))
	if e != nil {
		t.Fatal(e)
	}
	var p map[string]any
	if json.Unmarshal(raw, &p) != nil {
		t.Fatal("fixture")
	}
	m := p["sourceManifest"].(map[string]any)
	delete(m, "manifestHash")
	m["manifestHash"] = valueHash(m)
	p["planRevision"] = uint64(1)
	p["expectedFence"] = uint64(1)
	p["expectedAuthorityGeneration"] = uint64(1)
	p["items"].([]any)[0].(map[string]any)["sourceManifest"] = m
	seal(p)
	raw, e = os.ReadFile(filepath.Join(root, "contracts/examples/accepted/PublicActorContextPack.json"))
	if e != nil {
		t.Fatal(e)
	}
	var context map[string]any
	json.Unmarshal(raw, &context)
	r := map[string]any{"stepId": p["stepId"], "contextId": p["contextId"], "contextHash": p["contextHash"], "observerCharacterId": "de_character_00000000000000000000000000", "readScope": context["readScope"], "outputAudience": p["outputAudience"], "evidenceGroupIds": []any{}, "sourceManifest": m}
	a := map[string]any{"schemaVersion": "1", "candidateId": p["candidateId"], "turnId": p["turnId"], "runId": p["runId"], "contextId": p["contextId"], "contextHash": valueHash([]any{r}), "expectedWorldRevision": uint64(0), "expectedFence": uint64(1), "expectedAuthorityGeneration": uint64(1), "planRevision": uint64(1), "actorReceipts": []any{r}, "actorProposals": []any{p}, "sourceManifest": m}
	seal(a)
	b := core.CandidateBinding{Identity: core.Identity{TurnID: p["turnId"].(string), RunID: p["runId"].(string), CommitKey: "de_commit_00000000000000000000000000", InputFingerprint: valueHash("input")}, CandidateID: p["candidateId"].(string), CommitAttemptID: "de_commitattempt_00000000000000000000000000", ContextReceiptID: p["contextId"].(string), ContextHash: a["contextHash"].(string), SourceManifestHash: m["manifestHash"].(string), ExpectedRevision: 0, Fence: 1, AuthorityGeneration: 1, PlanRevision: 1}
	return adapter.NewDecoder(v), a, b
}
func TestAdmitBoundAggregate(t *testing.T) {
	d, a, b := fixture(t)
	p, e := d.DecodeCandidate(encode(a), b)
	if e != nil || len(p.PerformedActions) != 0 || len(p.RelationshipChanges) != 0 {
		t.Fatalf("admit: %+v %v", p, e)
	}
}
func TestRejectCrossActorAndIdentityTampering(t *testing.T) {
	cases := map[string]func(map[string]any, *core.CandidateBinding){
		"different run": func(a map[string]any, b *core.CandidateBinding) {
			b.Identity.RunID = "de_run_11111111111111111111111111"
		},
		"different context": func(a map[string]any, b *core.CandidateBinding) { b.ContextHash = valueHash("other") },
		"wrong fence":       func(a map[string]any, b *core.CandidateBinding) { b.Fence = 2 },
		"speaker impersonation": func(a map[string]any, b *core.CandidateBinding) {
			p := a["actorProposals"].([]any)[0].(map[string]any)
			p["items"].([]any)[0].(map[string]any)["speakerCharacterId"] = "de_character_11111111111111111111111111"
			seal(p)
		},
		"omitted actor": func(a map[string]any, b *core.CandidateBinding) { a["actorProposals"] = []any{} },
		"duplicate actor": func(a map[string]any, b *core.CandidateBinding) {
			a["actorProposals"] = append(a["actorProposals"].([]any), a["actorProposals"].([]any)[0])
		},
		"false source hash": func(a map[string]any, b *core.CandidateBinding) {
			a["sourceManifest"].(map[string]any)["manifestHash"] = valueHash("false")
		},
		"changed body digest": func(a map[string]any, b *core.CandidateBinding) {
			p := a["actorProposals"].([]any)[0].(map[string]any)
			p["items"].([]any)[0].(map[string]any)["text"] = "unreceipted change"
		},
	}
	for n, change := range cases {
		t.Run(n, func(t *testing.T) {
			d, a, b := fixture(t)
			change(a, &b)
			seal(a)
			if _, e := d.DecodeCandidate(encode(a), b); e == nil {
				t.Fatal("hostile candidate admitted")
			}
		})
	}
}
