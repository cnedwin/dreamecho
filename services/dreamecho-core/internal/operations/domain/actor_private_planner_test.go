package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func actorPrivateID(kind string) string { return "de_" + kind + "_00000000000000000000000000" }
func TestActorPrivateFiniteBoundary(t *testing.T) {
	options := []ActorPrivateOption{{actorPrivateID("option"), actorPrivateID("action"), "", "ACKNOWLEDGE"}}
	valid := `{"schemaVersion":"1","optionIds":["` + actorPrivateID("option") + `"]}`
	if _, e := DecodeActorPrivateSelection([]byte(valid), options); e != nil {
		t.Fatal(e)
	}
	for _, raw := range []string{`{"schemaVersion":"1","optionIds":[],"rationale":"secret"}`, `{"schemaVersion":"1","optionIds":null}`, `{"schemaVersion":"1","schemaVersion":"1","optionIds":[]}`, `{"schemaVersion":"1","optionIds":["unknown"]}`, `{"schemaVersion":"1","optionIds":["` + actorPrivateID("option") + `","` + actorPrivateID("option") + `"]}`, valid + ` {}`, `a private thought`} {
		if _, e := DecodeActorPrivateSelection([]byte(raw), options); e == nil {
			t.Fatalf("accepted invalid private output %q", raw)
		}
	}
}
func TestActorPrivateExplicitDeclassification(t *testing.T) {
	now := time.Now()
	h := "sha256:" + strings.Repeat("a", 64)
	o := ActorPrivateOption{actorPrivateID("option"), actorPrivateID("action"), "", "DECLINE_POLITELY"}
	a := ActorPrivateApproval{ActorCharacterID: actorPrivateID("character"), SceneID: actorPrivateID("scene"), WorldRevision: 1, Fence: 1, AuthorityGeneration: 1, ReleaseHash: h, RoleConsentHash: h, ContextHash: h, ManifestHash: h, DispatchID: actorPrivateID("dispatch"), PrivateReadAllowed: true, PrivatePlanningAllowed: true, DisclosurePolicyHash: h, ValidUntil: now.Add(time.Minute), Options: []ActorPrivateOption{o}}
	raw := []byte(`{"schemaVersion":"1","optionIds":["` + o.OptionID + `"]}`)
	if _, e := ApproveActorPrivateSelection(raw, a, actorPrivateID("publiccert"), now); e == nil {
		t.Fatal("finite code disclosed without explicit authorization")
	}
	a.DisclosedOptionIDs = []string{o.OptionID}
	a.PrivateReadConsentHash = h
	a.PrivatePlanningConsentHash = h
	// The first real World revision is zero; it is not a missing authority fence.
	a.WorldRevision = 0
	cert, e := ApproveActorPrivateSelection(raw, a, actorPrivateID("publiccert"), now)
	if e != nil {
		t.Fatal(e)
	}
	out, _ := json.Marshal(cert)
	for _, private := range []string{h, a.DispatchID, o.OptionID} {
		if strings.Contains(string(out), private) {
			t.Fatal("private provenance reached public model certificate")
		}
	}
	missingPurpose := a
	missingPurpose.PrivatePlanningConsentHash = ""
	if _, e := ApproveActorPrivateSelection(raw, missingPurpose, actorPrivateID("publiccert"), now); e == nil {
		t.Fatal("missing separate planning consent certificate accepted")
	}
	if cert.WorldRevision != 0 {
		t.Fatal("initial World revision was changed")
	}
	a.PrivatePlanningAllowed = false
	if _, e := ApproveActorPrivateSelection(raw, a, actorPrivateID("publiccert"), now); e == nil {
		t.Fatal("private read implies private planning")
	}
}
func TestActorPrivateUnknownNeverResends(t *testing.T) {
	for _, next := range []string{"PREPARED", "SENT", "NOT_SENT", "REJECTED", "COMMITTED"} {
		if ActorPrivateStageTransition("UNKNOWN", next) {
			t.Fatalf("unknown transitioned to %s", next)
		}
	}
}
