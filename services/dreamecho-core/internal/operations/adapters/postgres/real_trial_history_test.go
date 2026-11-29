//go:build integration

package postgres_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRealTrialRetainedHistory(t *testing.T) {
	base := t.TempDir()
	second := filepath.Join(base, "trial-42f9971ae88c4274a3334a64940544ad")
	third := filepath.Join(base, "trial-4e8c77c6404f4b7dbd4841895ede4b9a")
	paths := []string{filepath.Join(base, "trial-1e4fa1e664bb45f9bd86edd5c4bbca0b"), second, third}
	for i, path := range paths {
		if err := os.MkdirAll(filepath.Join(path, "slots"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(path, "evidence"), 0700); err != nil {
			t.Fatal(err)
		}
		state, output := "complete", "complete"
		if i == 1 {
			state, output = "reserved", "none"
		}
		for name, value := range map[string]string{"stopped": "", "slots/01": state} {
			if err := os.WriteFile(filepath.Join(path, name), []byte(value), 0600); err != nil {
				t.Fatal(err)
			}
		}
		body, _ := json.Marshal(map[string]any{"providerCallId": []string{"de_providercall_first", "de_providercall_second", "de_providercall_third"}[i], "source": "runtime_transport_observation_unverified", "state": "response_received", "outputState": output, "httpStatus": 200, "usage": map[string]any{"kind": "reported"}})
		if err := os.WriteFile(filepath.Join(path, "evidence", "01.json"), body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := validateRealTrialHistory(base, third, 9); err != nil {
		t.Fatal("retained unknown must stay reserved and count toward ceiling", err)
	}
	for _, limit := range []int{0, 10, 11, 12} {
		if validateRealTrialHistory(base, third, limit) == nil {
			t.Fatal("unsafe continuation limit accepted", limit)
		}
	}
	if validateRealTrialHistory(base, second, 9) == nil {
		t.Fatal("omitting third trial accepted")
	}
	unknownSlot := filepath.Join(second, "slots", "01")
	if err := os.WriteFile(unknownSlot, []byte("complete"), 0600); err != nil {
		t.Fatal(err)
	}
	if validateRealTrialHistory(base, third, 9) == nil {
		t.Fatal("unknown original silently resolved")
	}
	if err := os.WriteFile(unknownSlot, []byte("reserved"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(paths[0], "stopped")); err != nil {
		t.Fatal(err)
	}
	if validateRealTrialHistory(base, third, 9) == nil {
		t.Fatal("unstopped ancestor accepted")
	}
}
