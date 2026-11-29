//go:build integration

package postgres_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	bridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	"dreamecho.local/core/platform/wire"
)

const realTrialBearer = "synthetic-service-bearer-token-32-bytes-minimum"
const realTrialHMAC = "synthetic-runtime-hmac-key-32-bytes-minimum"

// No credential enters Go or the process arguments. Only the explicitly opted-in
// Python live-local assembly can resolve the one fixed Credential Manager entry.
type realModelTrialConfig struct {
	Control, Owner string
	Review         *trialTextReview
	startCalls     int64
}

func (c *realModelTrialConfig) identity() string {
	return "http-text:" + strings.TrimPrefix(digest("DreamEcho DeepSeek real trial | https://api.deepseek.com/chat/completions | deepseek-flash | content_only_v2"), "sha256:")
}

func (c *realModelTrialConfig) validate(t *testing.T) {
	t.Helper()
	if os.Getenv("DREAMECHO_REAL_MODEL_TRIAL") != "1" || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(c.Owner) {
		t.Fatal("explicit finite real-model authorization required")
	}
	root, e := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
	if e != nil {
		t.Fatal(e)
	}
	control, e := filepath.EvalSymlinks(c.Control)
	if e != nil {
		t.Fatal("owned trial directory unavailable")
	}
	base := filepath.Join(root, "work", "full-code-wave", "real-model-and-59")
	if filepath.Dir(control) != base || !regexp.MustCompile(`^trial-[0-9a-f]{32}$`).MatchString(filepath.Base(control)) {
		t.Fatal("real-model trial outside its owned directory")
	}
	owner, e := os.ReadFile(filepath.Join(control, "owner"))
	if e != nil || string(owner) != c.Owner {
		t.Fatal("real-model trial owner mismatch")
	}
	var limits struct {
		MaxCalls int `json:"maxCalls"`
	}
	raw, e := os.ReadFile(filepath.Join(control, "limits.json"))
	if e != nil || json.Unmarshal(raw, &limits) != nil || limits.MaxCalls < 1 || limits.MaxCalls > 9 {
		t.Fatal("continuation must preserve its remaining9-call ceiling")
	}
	previous, e := filepath.EvalSymlinks(os.Getenv("DREAMECHO_REAL_MODEL_PREVIOUS_CONTROL"))
	if e != nil || previous == control || validateRealTrialHistory(base, previous, limits.MaxCalls) != nil {
		t.Fatal("all three stopped originals and the unknown reservation must be retained")
	}
	if _, e := os.Stat(filepath.Join(control, "stopped")); !os.IsNotExist(e) {
		t.Fatal("real-model trial stopped")
	}
	c.Control = control
}

// This bounded trial history is deliberately immutable: a new content protocol
// never resets either old dispatch or resolves the second supplier obligation.
func validateRealTrialHistory(base, previous string, limit int) error {
	const first = "trial-1e4fa1e664bb45f9bd86edd5c4bbca0b"
	const second = "trial-42f9971ae88c4274a3334a64940544ad"
	const third = "trial-4e8c77c6404f4b7dbd4841895ede4b9a"
	if limit < 1 || limit > 9 || filepath.Dir(previous) != base || filepath.Base(previous) != third {
		return fmt.Errorf("trial cumulative ceiling or predecessor invalid")
	}
	read := func(path string, maximum int64) ([]byte, error) {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > maximum {
			return nil, fmt.Errorf("trial history file invalid")
		}
		return os.ReadFile(path)
	}
	seen := map[string]bool{}
	for index, name := range []string{first, second, third} {
		path := filepath.Join(base, name)
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil || resolved != path {
			return fmt.Errorf("trial history path invalid: %q -> %q (%v)", path, resolved, err)
		}
		if _, err = read(filepath.Join(path, "stopped"), 4096); err != nil {
			return err
		}
		slots, err := os.ReadDir(filepath.Join(path, "slots"))
		if err != nil || len(slots) != 1 || slots[0].Name() != "01" {
			return fmt.Errorf("trial history slot inventory changed")
		}
		state, output := "complete", "complete"
		if index == 1 {
			state, output = "reserved", "none"
		}
		raw, err := read(filepath.Join(path, "slots", "01"), 32)
		if err != nil || string(raw) != state {
			return fmt.Errorf("trial original reservation changed")
		}
		var observation struct {
			ProviderCallID string `json:"providerCallId"`
			Source         string `json:"source"`
			State          string `json:"state"`
			OutputState    string `json:"outputState"`
			HTTPStatus     int    `json:"httpStatus"`
			Usage          struct {
				Kind string `json:"kind"`
			} `json:"usage"`
		}
		raw, err = read(filepath.Join(path, "evidence", "01.json"), 4096)
		if err != nil || json.Unmarshal(raw, &observation) != nil || !regexp.MustCompile(`^de_providercall_[A-Za-z0-9_-]{1,200}$`).MatchString(observation.ProviderCallID) || seen[observation.ProviderCallID] || observation.Source != "runtime_transport_observation_unverified" || observation.State != "response_received" || observation.OutputState != output || observation.HTTPStatus != 200 || observation.Usage.Kind != "reported" {
			return fmt.Errorf("trial original evidence invalid")
		}
		seen[observation.ProviderCallID] = true
	}
	return nil
}

func (c *realModelTrialConfig) reservations(t *testing.T) int64 {
	t.Helper()
	files, e := os.ReadDir(filepath.Join(c.Control, "slots"))
	if e != nil || len(files) > 12 {
		t.Fatal("trial reservation inventory invalid")
	}
	for _, file := range files {
		if file.IsDir() || !regexp.MustCompile(`^(0[1-9]|1[0-2])$`).MatchString(file.Name()) {
			t.Fatal("trial reservation name invalid")
		}
	}
	return int64(len(files))
}

func (c *realModelTrialConfig) attemptedCalls(t *testing.T) int64 {
	t.Helper()
	return c.reservations(t) - c.startCalls
}

func (c *realModelTrialConfig) verifyCompletedObservations(t *testing.T) {
	t.Helper()
	seen := map[string]bool{}
	for i := int64(1); i <= c.reservations(t); i++ {
		name := fmt.Sprintf("%02d", i)
		state, e := os.ReadFile(filepath.Join(c.Control, "slots", name))
		if e != nil || string(state) != "complete" {
			t.Fatal("trial has an unfinished original reservation; not success evidence")
		}
		raw, e := os.ReadFile(filepath.Join(c.Control, "evidence", name+".json"))
		var observation struct {
			ProviderCallID string `json:"providerCallId"`
			State          string `json:"state"`
			OutputState    string `json:"outputState"`
			Usage          struct {
				Kind string `json:"kind"`
			} `json:"usage"`
		}
		if e != nil || json.Unmarshal(raw, &observation) != nil || observation.ProviderCallID == "" || seen[observation.ProviderCallID] || observation.State != "response_received" || observation.OutputState != "complete" || observation.Usage.Kind != "reported" {
			t.Fatal("real trial lacks unique complete reported transport observation")
		}
		seen[observation.ProviderCallID] = true
	}
}

func (c *realModelTrialConfig) stop(t *testing.T) {
	if c != nil {
		if e := os.WriteFile(filepath.Join(c.Control, "stopped"), nil, 0600); e != nil {
			t.Errorf("trial stop marker unavailable; no further model work authorized")
		}
	}
}

func realTrialPythonRuntime(t *testing.T, v *wire.Validator, c *realModelTrialConfig, tokens uint32) *bridge.Client {
	t.Helper()
	c.validate(t)
	if tokens < 1 || tokens > 2048 {
		t.Fatal("real-model token authorization exceeded")
	}
	c.startCalls = c.reservations(t)
	root, e := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	t.Cleanup(cancel)
	python := filepath.Join(root, "work", "d0-venv", "Scripts", "python.exe")
	child := exec.CommandContext(ctx, python, "-X", "utf8", "-u", filepath.Join(root, "scripts", "dreamecho_real_model_trial.py"), "serve", "--control", c.Control, "--owner", c.Owner, "--provider-identity", c.identity(), "--max-tokens", strconv.FormatUint(uint64(tokens), 10), "--response-contract", "content_only_v2")
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		switch strings.ToUpper(key) {
		case "PATH", "SYSTEMROOT", "WINDIR", "SYSTEMDRIVE", "TEMP", "TMP", "USERPROFILE", "HOME", "APPDATA", "LOCALAPPDATA", "COMSPEC", "PATHEXT", "LANG", "LC_ALL", "LC_CTYPE", "TZ":
			child.Env = append(child.Env, value)
		}
	}
	child.Env = append(child.Env, "PYTHONPATH="+root+string(os.PathListSeparator)+filepath.Join(root, "services", "dreamecho-agent-runtime", "src"), "PYTHONDONTWRITEBYTECODE=1")
	stdout, e := child.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	if e = child.Start(); e != nil {
		c.stop(t)
		t.Fatal("real-model Runtime failed to start")
	}
	t.Cleanup(func() {
		if t.Failed() {
			c.stop(t)
		}
		_ = child.Process.Kill()
		_ = child.Wait()
	})
	ports := make(chan string, 1)
	go func() {
		s := bufio.NewScanner(stdout)
		if s.Scan() {
			ports <- s.Text()
		} else {
			ports <- ""
		}
	}()
	var port string
	select {
	case port = <-ports:
	case <-time.After(10 * time.Second):
		c.stop(t)
		t.Fatal("real-model Runtime startup deadline")
	}
	p, e := strconv.Atoi(port)
	if e != nil || p < 1 || p > 65535 {
		c.stop(t)
		t.Fatal("real-model Runtime startup refused")
	}
	client, e := bridge.NewClient(bridge.ClientConfig{Endpoint: "http://127.0.0.1:" + port + "/internal/dreamecho/v1/runtime-executions", ServiceBearer: realTrialBearer, DevelopmentLoopback: true, Timeout: 40 * time.Second}, v)
	if e != nil {
		c.stop(t)
		t.Fatal(e)
	}
	t.Cleanup(client.Close)
	return client
}
