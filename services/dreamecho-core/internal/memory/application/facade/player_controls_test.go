package facade_test

import (
	"dreamecho.local/core/internal/memory/application/facade"
	"strings"
	"testing"
)

func TestPlayerMemoryCommandFingerprintBindsExactStoryTargetAndWholeRequest(t *testing.T) {
	id := func(k string) string { return "de_" + k + "_" + strings.Repeat("0", 26) }
	scope := facade.Scope{TenantID: id("tenant"), PrincipalID: id("principal"), Region: "local", InstanceID: id("instance"), BranchID: id("branch")}
	raw := []byte(`{"schemaVersion":"1","kind":"correct","observerCharacterId":"` + id("character") + `","purpose":"character_response","correction":{"memoryId":"` + id("memory") + `","expectedRevision":1,"correction":"Not unless tomorrow.","reason":"inaccurate"}}`)
	first, e := facade.PlayerMemoryControlFingerprint(scope, id("memory"), raw)
	if e != nil {
		t.Fatal(e)
	}
	scope.BranchID = "de_branch_" + strings.Repeat("1", 26)
	second, e := facade.PlayerMemoryControlFingerprint(scope, id("memory"), raw)
	if e != nil || first == second {
		t.Fatal("branch not bound")
	}
	changed := []byte(strings.Replace(string(raw), "Not unless tomorrow.", "Always.", 1))
	third, e := facade.PlayerMemoryControlFingerprint(scope, id("memory"), changed)
	if e != nil || third == second {
		t.Fatal("complete correction not bound")
	}
}
