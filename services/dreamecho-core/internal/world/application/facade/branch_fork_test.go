package facade_test

import (
	"strings"
	"testing"

	"dreamecho.local/core/internal/world/application/facade"
)

func TestBranchForkFingerprintBindsExactInstancePrefixAndCAS(t *testing.T) {
	original := `{"fromBranchId":"` + id("branch") + `","forkAtEventSequence":10,"expectedWorldRevision":12}`
	fingerprint, err := facade.BranchForkFingerprint(id("instance"), []byte(original))
	if err != nil {
		t.Fatal(err)
	}
	reordered := `{"expectedWorldRevision":12,"forkAtEventSequence":10,"fromBranchId":"` + id("branch") + `"}`
	if other, err := facade.BranchForkFingerprint(id("instance"), []byte(reordered)); err != nil || fingerprint != other {
		t.Fatal("field order changed original command", err)
	}
	for _, mutation := range []struct{ instance, body string }{
		{"de_instance_" + strings.Repeat("1", 26), original},
		{id("instance"), strings.Replace(original, `"forkAtEventSequence":10`, `"forkAtEventSequence":9`, 1)},
		{id("instance"), strings.Replace(original, `"expectedWorldRevision":12`, `"expectedWorldRevision":13`, 1)},
	} {
		other, err := facade.BranchForkFingerprint(mutation.instance, []byte(mutation.body))
		if err != nil || other == fingerprint {
			t.Fatal("distinct original command was not bound", err)
		}
	}
}

func TestBranchForkFingerprintRejectsMissingUnknownAndImpossibleHistory(t *testing.T) {
	for _, body := range []string{
		`{"fromBranchId":"` + id("branch") + `","forkAtEventSequence":null,"expectedWorldRevision":0}`,
		`{"fromBranchId":"` + id("branch") + `","expectedWorldRevision":0}`,
		`{"fromBranchId":"` + id("branch") + `","forkAtEventSequence":0,"expectedWorldRevision":0,"wallet":1}`,
		`{"fromBranchId":"` + id("branch") + `","forkAtEventSequence":11,"expectedWorldRevision":10}`,
		`{"fromBranchId":"` + id("branch") + `","forkAtEventSequence":0,"expectedWorldRevision":9007199254740992}`,
	} {
		if _, err := facade.BranchForkFingerprint(id("instance"), []byte(body)); err == nil {
			t.Fatal("invalid original fork accepted", body)
		}
	}
}
