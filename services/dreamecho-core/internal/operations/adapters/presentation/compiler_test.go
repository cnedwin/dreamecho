package presentation_test

import (
	adapter "dreamecho.local/core/internal/operations/adapters/presentation"
	"encoding/json"
	"strings"
	"testing"
)

func TestDisplayCompilerKeepsInternalCandidatesPrivate(t *testing.T) {
	c, v, command, a := stageFixture(t, []int{1}, false)
	p := a["actorProposals"].([]any)[0].(map[string]any)
	dialogue := p["items"].([]any)[0].(map[string]any)
	// Internal candidate claims are not display text. Their separate admission
	// belongs to CandidateDecoder; this sink must never copy them into a plan.
	p["items"] = []any{dialogue, map[string]any{"kind": "memory_candidate", "summary": "PRIVATE INTERNAL MEMORY"}, map[string]any{"kind": "profile_candidate", "fact": map[string]any{"secret": "PRIVATE PROFILE"}}}
	stageSeal(a, &command)
	artifact, e := c.CompilePresentation(command)
	if e != nil {
		t.Fatal(e)
	}
	var timing struct {
		OrderedCues []struct {
			Type                      string
			StartOffsetMs, DurationMs int
		}
	}
	json.Unmarshal(artifact.JSON, &timing)
	if len(timing.OrderedCues) < 2 || timing.OrderedCues[1].DurationMs <= 0 {
		t.Fatal("dialogue completed before the player could read it")
	}
	if strings.Contains(string(artifact.JSON), "PRIVATE") || strings.Contains(string(artifact.JSON), "profile_candidate") || strings.Contains(string(artifact.JSON), "actorProposals") {
		t.Fatal("internal material escaped")
	}
	if e = c.ValidatePresentation(artifact.JSON); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(artifact.JSON), "Development fixture response.") {
		t.Fatal("approved dialogue lost")
	}
	unconfigured := adapter.NewCompiler(v, adapter.Config{ContentVersion: "sha256:" + strings.Repeat("a", 64)})
	if _, e = unconfigured.CompilePresentation(command); e == nil {
		t.Fatal("unconfigured production text policy accepted")
	}
	dialogue["text"] = "unreviewed model text"
	stageSeal(a, &command)
	if _, e = c.CompilePresentation(command); e == nil {
		t.Fatal("fixture admission approved arbitrary text")
	}
}
