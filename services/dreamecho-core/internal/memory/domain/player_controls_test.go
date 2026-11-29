package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPlayerMemoryControlKeepsExactCorrectionAndRejectsAmbiguousCommands(t *testing.T) {
	id := func(k string) string { return "de_" + k + "_" + strings.Repeat("0", 26) }
	req := PlayerMemoryControlRequest{SchemaVersion: "1", ObserverID: id("character"), Purpose: "character_response", Kind: "correct", Correction: &PlayerMemoryCorrection{MemoryID: id("memory"), ExpectedRevision: 1, Correction: "I did not promise. Only if they return tomorrow, and only within this story.", Reason: "inaccurate"}}
	raw, _ := json.Marshal(req)
	got, e := DecodePlayerMemoryControl(raw, id("memory"))
	if e != nil || got.Correction.Correction != req.Correction.Correction {
		t.Fatal("complete correction changed", e)
	}
	var extra map[string]any
	json.Unmarshal(raw, &extra)
	extra["worldRevision"] = 1
	b, _ := json.Marshal(extra)
	if _, e = DecodePlayerMemoryControl(b, id("memory")); e == nil {
		t.Fatal("world mutation accepted as memory control")
	}
	if _, e = DecodePlayerMemoryControl(raw, "de_memory_"+strings.Repeat("1", 26)); e == nil {
		t.Fatal("cross-memory command accepted")
	}
}
