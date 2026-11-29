package presentation_test

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPresentationUsesPersistedEntryVersionInsteadOfFixtureDefault(t *testing.T) {
	c, _, cmd, _ := stageFixture(t, []int{1}, false)
	cmd.ContentVersion = "sha256:" + strings.Repeat("b", 64)
	artifact, e := c.CompilePresentation(cmd)
	if e != nil {
		t.Fatal(e)
	}
	var plan struct{ ContentVersion string }
	if json.Unmarshal(artifact.JSON, &plan) != nil || plan.ContentVersion != cmd.ContentVersion {
		t.Fatal("plan used the global fixture hash instead of its exact entry")
	}
	cmd.ContentVersion = "not-a-content-version"
	if _, e = c.CompilePresentation(cmd); e == nil {
		t.Fatal("invalid persisted version escaped deterministic compiler")
	}
	cmd.ContentVersion = ""
	cmd.EntryKind = "private_playtest"
	if _, e = c.CompilePresentation(cmd); e == nil {
		t.Fatal("private entry fell back to starter content version")
	}
	cmd.ContentVersion = "sha256:" + strings.Repeat("b", 64)
	artifact, e = c.CompilePresentation(cmd)
	if e != nil {
		t.Fatal(e)
	}
	var privatePlan struct {
		CompatibilityRequirements struct{ RequiredCueKinds []string }
	}
	if json.Unmarshal(artifact.JSON, &privatePlan) != nil || strings.Join(privatePlan.CompatibilityRequirements.RequiredCueKinds, ",") != "scene,dialogue,expression,gesture" {
		t.Fatal("private plan lost its frozen four-cue compatibility requirements")
	}
}
