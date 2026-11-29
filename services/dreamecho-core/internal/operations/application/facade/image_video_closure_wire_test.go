package facade

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	content "dreamecho.local/core/internal/content/application/facade"
)

func TestVisualClosureWirePreservesCompleteGraph(t *testing.T) {
	root := visualClosureKey("generation_source", "de_gensource_"+strings.Repeat("0", 26), "", 1, "sha256:"+strings.Repeat("a", 64))
	parent := visualClosureKey("character_revision", "de_characterasset_"+strings.Repeat("1", 26), "", 1, "sha256:"+strings.Repeat("b", 64))
	graph := map[string]any{root: map[string]any{"depth": 1, "erased": false, "parents": []string{parent}}, parent: map[string]any{"depth": 0, "erased": false, "parents": []string{}}}
	raw, e := canonical(mustPolicyJSON(graph))
	if e != nil {
		t.Fatal(e)
	}
	out, e := visualClosureEntries(raw, root)
	if e != nil || len(out.Entries) != 2 {
		t.Fatal("complete graph rejected", e)
	}
	if out.Entries[0].SourceKey != parent || out.Entries[1].SourceKey != root || out.Entries[1].Parents[0] != parent {
		t.Fatal("ordered keys or parent identity lost")
	}
	var recovered = map[string]any{}
	for _, entry := range out.Entries {
		recovered[entry.SourceKey] = map[string]any{"depth": entry.Depth, "erased": entry.Erased, "parents": entry.Parents}
	}
	rebuilt, _ := canonical(mustPolicyJSON(recovered))
	if string(rebuilt) != string(raw) {
		t.Fatal("DAG hash preimage changed")
	}
	for _, mutation := range []func(map[string]any){
		func(g map[string]any) { g[root].(map[string]any)["parents"] = []string{parent, parent} },
		func(g map[string]any) { delete(g, parent) },
		func(g map[string]any) { g[parent].(map[string]any)["parents"] = []string{root} },
		func(g map[string]any) { g[root].(map[string]any)["depth"] = 0 },
		func(g map[string]any) { g[parent].(map[string]any)["erased"] = true },
		func(g map[string]any) {
			g[root].(map[string]any)["parents"] = []string{}
			g[root].(map[string]any)["depth"] = 0
		},
	} {
		var changed map[string]any
		if json.Unmarshal(raw, &changed) != nil {
			t.Fatal("test graph")
		}
		mutation(changed)
		bad, _ := canonical(mustPolicyJSON(changed))
		if _, e := visualClosureEntries(bad, root); e == nil {
			t.Fatal("invalid parent graph accepted")
		}
	}
	key, _ := json.Marshal(root)
	node := `{"depth":0,"erased":false,"parents":[]}`
	duplicate := []byte("{" + string(key) + ":" + node + "," + string(key) + ":" + node + "}")
	if _, e := visualClosureEntries(duplicate, root); e == nil {
		t.Fatal("duplicate source key accepted")
	}
	if _, ok := visualClosureKeyKind(strings.Replace(root, "de_gensource_", "de_source_", 1)); ok {
		t.Fatal("wrong source family accepted")
	}
}

func TestVisualClosureWireUsesOriginalCanonicalDAGHash(t *testing.T) {
	ref := content.GenerationSourceReference{SourceID: "de_gensource_" + strings.Repeat("0", 26), SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64)}
	root := visualClosureKey("generation_source", ref.SourceID, "", ref.SourceRevision, ref.ContentHash)
	raw, err := canonical(mustPolicyJSON(map[string]any{root: map[string]any{"depth": 0, "erased": false, "parents": []string{}}}))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	record := content.GenerationSourceRecord{Metadata: content.GenerationSourceMetadata{Reference: ref, BodyState: content.GenerationAvailable}, ResolvedState: content.GenerationAvailable, CanonicalClosureJSON: raw, DAGHash: "sha256:" + hex.EncodeToString(digest[:])}
	if _, err = visualClosureWire(record); err != nil {
		t.Fatal("valid persisted DAG JSON was hashed as encoded bytes", err)
	}
	original := append([]byte(nil), record.CanonicalClosureJSON...)
	record.DAGHash = jsonHash(record.CanonicalClosureJSON)
	if _, err = visualClosureWire(record); err == nil {
		t.Fatal("double-encoded byte hash was accepted as canonical DAG evidence")
	}
	if string(record.CanonicalClosureJSON) != string(original) {
		t.Fatal("verification rewrote original DAG bytes")
	}
}
