//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
)

type trialTextReview struct {
	directory  string
	window     time.Duration
	Scope      core.Scope
	mu         sync.RWMutex
	approved   map[string]bool
	identity   core.Identity
	generation uint64
}
type trialReviewDialogue struct {
	Speaker  string          `json:"speaker"`
	Text     string          `json:"text"`
	Audience json.RawMessage `json:"audience"`
}
type trialReviewRequest struct {
	Scope         core.Scope            `json:"scope"`
	Identity      core.Identity         `json:"identity"`
	Version       string                `json:"version"`
	CandidateHash string                `json:"candidateHash"`
	Dialogues     []trialReviewDialogue `json:"dialogues"`
}
type trialReviewDecision struct {
	CandidateHash string `json:"candidateHash"`
	RequestHash   string `json:"requestHash"`
	Decision      string `json:"decision"`
}

func newTrialTextReview(directory string) *trialTextReview {
	return &trialTextReview{directory: directory, window: 25 * time.Second, approved: map[string]bool{}}
}
func newTrialTextReviewWithWindow(directory string, window time.Duration) (*trialTextReview, error) {
	if window < time.Second || window > 45*time.Second {
		return nil, errors.New("review window outside allowed bounds")
	}
	r := newTrialTextReview(directory)
	r.window = window
	return r, nil
}
func (r *trialTextReview) Bind(scope core.Scope, id core.Identity) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Scope != scope || r.identity != id {
		r.Scope, r.identity = scope, id
		r.approved = map[string]bool{}
		r.generation++
	}
}
func trialDigest(b []byte) string { h := sha256.Sum256(b); return "sha256:" + hex.EncodeToString(h[:]) }
func trialTextKey(scope core.Scope, speaker, text string, audience json.RawMessage) (string, error) {
	var a struct {
		Kind  string `json:"kind"`
		Scope struct {
			TenantID    string `json:"tenantId"`
			PrincipalID string `json:"principalId"`
			Region      string `json:"region"`
			InstanceID  string `json:"instanceId"`
			BranchID    string `json:"branchId"`
		} `json:"scope"`
	}
	if json.Unmarshal(audience, &a) != nil || a.Kind != "public_scene" || scope.TenantID == "" || scope.PrincipalID == "" || scope.Region == "" || scope.InstanceID == "" || scope.BranchID == "" || speaker == "" || text == "" || len(text) > 8192 || a.Scope.TenantID != scope.TenantID || a.Scope.InstanceID != scope.InstanceID || a.Scope.BranchID != scope.BranchID {
		return "", errors.New("invalid reviewed dialogue scope")
	}
	v, err := json.Marshal(struct {
		Scope    core.Scope      `json:"scope"`
		Speaker  string          `json:"speaker"`
		Text     string          `json:"text"`
		Audience json.RawMessage `json:"audience"`
	}{scope, speaker, text, audience})
	if err != nil {
		return "", err
	}
	return wire.CanonicalHash(v)
}
func (r *trialTextReview) Approve(scope core.Scope, speaker, text string, audience json.RawMessage) bool {
	key, err := trialTextKey(scope, speaker, text, audience)
	if err != nil {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.approved[key]
}
func (r *trialTextReview) Review(ctx context.Context, result core.RuntimeExecution) error {
	if r == nil {
		return errors.New("invalid trial review")
	}
	r.mu.Lock()
	r.approved = map[string]bool{}
	r.generation++
	generation, scope, id := r.generation, r.Scope, r.identity
	r.mu.Unlock()
	if id.TurnID == "" || id.RunID == "" || id.CommitKey == "" || id.InputFingerprint == "" {
		return errors.New("review original identity required")
	}
	if r.directory == "" || result.Status != "proposed" || len(result.Proposals) != 1 || len(result.Proposals[0]) > 1048576 {
		return errors.New("invalid trial review candidate")
	}
	var p struct {
		Items []json.RawMessage `json:"items"`
	}
	if json.Unmarshal(result.Proposals[0], &p) != nil || len(p.Items) == 0 || len(p.Items) > 32 {
		return errors.New("invalid trial proposal")
	}
	req := trialReviewRequest{Version: "1", Scope: scope, Identity: id, CandidateHash: trialDigest(result.Proposals[0]), Dialogues: []trialReviewDialogue{}}
	keys := []string{}
	for _, raw := range p.Items {
		var i struct {
			Kind     string          `json:"kind"`
			Speaker  string          `json:"speakerCharacterId"`
			Text     string          `json:"text"`
			Audience json.RawMessage `json:"audience"`
		}
		if json.Unmarshal(raw, &i) != nil {
			return errors.New("invalid proposal item")
		}
		if i.Kind != "dialogue" {
			continue
		}
		var a struct {
			Scope struct {
				TenantID    string `json:"tenantId"`
				PrincipalID string `json:"principalId"`
				Region      string `json:"region"`
				InstanceID  string `json:"instanceId"`
				BranchID    string `json:"branchId"`
			} `json:"scope"`
		}
		if json.Unmarshal(i.Audience, &a) != nil {
			return errors.New("invalid dialogue audience")
		}
		key, err := trialTextKey(scope, i.Speaker, i.Text, i.Audience)
		if err != nil {
			return err
		}
		keys = append(keys, key)
		req.Dialogues = append(req.Dialogues, trialReviewDialogue{i.Speaker, i.Text, i.Audience})
	}
	if len(keys) == 0 || len(keys) > 16 {
		return errors.New("review requires bounded dialogue")
	}
	raw, err := json.Marshal(req)
	if err != nil || len(raw) > 262144 {
		return errors.New("review request too large")
	}
	requestHash := trialDigest(raw)
	name := strings.TrimPrefix(requestHash, "sha256:")
	if err = os.MkdirAll(r.directory, 0700); err != nil {
		return err
	}
	path := filepath.Join(r.directory, name+".request.json")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("review request: %w", err)
	}
	_, err = f.Write(raw)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	deadline, cancel := context.WithTimeout(ctx, r.window)
	defer cancel()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	decisionPath := filepath.Join(r.directory, name+".decision.json")
	for {
		data, err := os.ReadFile(decisionPath)
		if err == nil {
			if len(data) > 4096 {
				return errors.New("oversize review decision")
			}
			dec := json.NewDecoder(bytes.NewReader(data))
			dec.DisallowUnknownFields()
			var decision trialReviewDecision
			if dec.Decode(&decision) != nil || dec.Decode(&struct{}{}) != io.EOF || decision.CandidateHash != req.CandidateHash || decision.RequestHash != requestHash || decision.Decision != "approve" {
				return errors.New("review denied or mismatched")
			}
			r.mu.Lock()
			if r.generation != generation {
				r.mu.Unlock()
				return errors.New("review superseded")
			}
			for _, key := range keys {
				r.approved[key] = true
			}
			r.mu.Unlock()
			return nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		select {
		case <-deadline.Done():
			return deadline.Err()
		case <-ticker.C:
		}
	}
}

func TestTrialTextReviewExplicitDecisionAndExactBindings(t *testing.T) {
	dir := t.TempDir()
	r := newTrialTextReview(dir)
	scope := core.Scope{TenantID: "t", PrincipalID: "p", Region: "r", InstanceID: "i", BranchID: "b"}
	r.Bind(scope, core.Identity{TurnID: "turn", RunID: "run", CommitKey: "commit", InputFingerprint: "fingerprint"})
	audience := json.RawMessage(`{"kind":"public_scene","scope":{"tenantId":"t","instanceId":"i","branchId":"b"},"participantCharacterIds":["actor"]}`)
	proposal, _ := json.Marshal(map[string]any{"items": []any{map[string]any{"kind": "dialogue", "speakerCharacterId": "actor", "text": "Reviewed text.", "audience": audience}}})
	result := core.RuntimeExecution{Status: "proposed", Proposals: []json.RawMessage{proposal}}
	if r.Approve(scope, "actor", "Reviewed text.", audience) {
		t.Fatal("implicit approval")
	}
	done := make(chan error, 1)
	go func() { done <- r.Review(context.Background(), result) }()
	var path string
	for n := 0; n < 100; n++ {
		matches, _ := filepath.Glob(filepath.Join(dir, "*.request.json"))
		if len(matches) == 1 {
			path = matches[0]
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if path == "" {
		t.Fatal("request not written")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var request trialReviewRequest
	if json.Unmarshal(raw, &request) != nil {
		t.Fatal("invalid request")
	}
	decision, _ := json.Marshal(trialReviewDecision{request.CandidateHash, trialDigest(raw), "approve"})
	if err = os.WriteFile(strings.TrimSuffix(path, ".request.json")+".decision.json", decision, 0600); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if !r.Approve(scope, "actor", "Reviewed text.", audience) {
		t.Fatal("explicit review not applied")
	}
	if request.Identity != (core.Identity{TurnID: "turn", RunID: "run", CommitKey: "commit", InputFingerprint: "fingerprint"}) {
		t.Fatal("review request omitted original identity")
	}
	changedProposal, _ := json.Marshal(map[string]any{"candidateId": "different", "items": []any{map[string]any{"kind": "dialogue", "speakerCharacterId": "actor", "text": "Reviewed text.", "audience": audience}}})
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if err := r.Review(ctx, core.RuntimeExecution{Status: "proposed", Proposals: []json.RawMessage{changedProposal}}); err == nil {
		t.Fatal("different candidate without a decision approved")
	}
	if r.Approve(scope, "actor", "Reviewed text.", audience) {
		t.Fatal("earlier candidate approval survived a new review")
	}
	r.Bind(scope, core.Identity{TurnID: "second", RunID: "run2", CommitKey: "commit2", InputFingerprint: "fingerprint2"})
	if r.Approve(scope, "actor", "Reviewed text.", audience) {
		t.Fatal("approval survived a different original")
	}
	wrong := scope
	wrong.BranchID = "other"
	wrongPrincipal := scope
	wrongPrincipal.PrincipalID = "other"
	if r.Approve(wrongPrincipal, "actor", "Reviewed text.", audience) || r.Approve(wrong, "actor", "Reviewed text.", audience) || r.Approve(scope, "actor", "Changed text.", audience) || r.Approve(scope, "other", "Reviewed text.", audience) || r.Approve(scope, "actor", "Reviewed text.", json.RawMessage(`{"kind":"private_character"}`)) {
		t.Fatal("approval escaped exact binding")
	}
}
func TestTrialTextReviewOriginalChangeRevokesPriorApproval(t *testing.T) {
	dir := t.TempDir()
	r := newTrialTextReview(dir)
	scope := core.Scope{TenantID: "t", PrincipalID: "p", Region: "r", InstanceID: "i", BranchID: "b"}
	first := core.Identity{TurnID: "turn", RunID: "run", CommitKey: "commit", InputFingerprint: "fingerprint"}
	r.Bind(scope, first)
	audience := json.RawMessage(`{"kind":"public_scene","scope":{"tenantId":"t","instanceId":"i","branchId":"b"}}`)
	proposal, _ := json.Marshal(map[string]any{"items": []any{map[string]any{"kind": "dialogue", "speakerCharacterId": "actor", "text": "Reviewed text.", "audience": audience}}})
	done := make(chan error, 1)
	go func() {
		done <- r.Review(context.Background(), core.RuntimeExecution{Status: "proposed", Proposals: []json.RawMessage{proposal}})
	}()
	var path string
	for n := 0; n < 100; n++ {
		matches, _ := filepath.Glob(filepath.Join(dir, "*.request.json"))
		if len(matches) == 1 {
			path = matches[0]
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if path == "" {
		t.Fatal("request absent")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var req trialReviewRequest
	if json.Unmarshal(raw, &req) != nil {
		t.Fatal("invalid request")
	}
	b, _ := json.Marshal(trialReviewDecision{req.CandidateHash, trialDigest(raw), "approve"})
	if err = os.WriteFile(strings.TrimSuffix(path, ".request.json")+".decision.json", b, 0600); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if !r.Approve(scope, "actor", "Reviewed text.", audience) {
		t.Fatal("first decision was not approved")
	}
	r.Bind(scope, core.Identity{TurnID: "turn2", RunID: "run2", CommitKey: "commit2", InputFingerprint: "fingerprint2"})
	if r.Approve(scope, "actor", "Reviewed text.", audience) {
		t.Fatal("first original approval reused by second original")
	}
}
func TestTrialTextReviewMissingOrWrongDecisionDenied(t *testing.T) {
	audience := json.RawMessage(`{"kind":"public_scene","scope":{"tenantId":"t","instanceId":"i","branchId":"b"}}`)
	proposal, _ := json.Marshal(map[string]any{"items": []any{map[string]any{"kind": "dialogue", "speakerCharacterId": "actor", "text": "Reviewed text.", "audience": audience}}})
	result := core.RuntimeExecution{Status: "proposed", Proposals: []json.RawMessage{proposal}}
	for _, kind := range []string{"missing", "wronghash", "wrongrequest", "deny"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			r := newTrialTextReview(dir)
			r.Bind(core.Scope{TenantID: "t", PrincipalID: "p", Region: "r", InstanceID: "i", BranchID: "b"}, core.Identity{TurnID: "turn", RunID: "run", CommitKey: "commit", InputFingerprint: "fingerprint"})
			ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- r.Review(ctx, result) }()
			if kind != "missing" {
				var path string
				for n := 0; n < 20; n++ {
					matches, _ := filepath.Glob(filepath.Join(dir, "*.request.json"))
					if len(matches) == 1 {
						path = matches[0]
						break
					}
					time.Sleep(10 * time.Millisecond)
				}
				if path == "" {
					t.Fatal("missing request")
				}
				raw, _ := os.ReadFile(path)
				var req trialReviewRequest
				_ = json.Unmarshal(raw, &req)
				d := trialReviewDecision{req.CandidateHash, trialDigest(raw), "deny"}
				if kind == "wrongrequest" {
					d.Decision = "approve"
					d.RequestHash = "wrong"
				}
				if kind == "wronghash" {
					d.Decision = "approve"
					d.CandidateHash = "wrong"
				}
				b, _ := json.Marshal(d)
				if err := os.WriteFile(strings.TrimSuffix(path, ".request.json")+".decision.json", b, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := <-done; err == nil {
				t.Fatal("unapproved decision accepted")
			}
			s := core.Scope{TenantID: "t", PrincipalID: "p", Region: "r", InstanceID: "i", BranchID: "b"}
			if r.Approve(s, "actor", "Reviewed text.", audience) {
				t.Fatal("unapproved dialogue accepted")
			}
		})
	}
}

func TestTrialReviewWindowConfiguration(t *testing.T) {
	if got := newTrialTextReview(t.TempDir()).window; got != 25*time.Second {
		t.Fatalf("default review window=%v", got)
	}
	for _, d := range []time.Duration{0, -time.Second, time.Second - time.Nanosecond, 45*time.Second + time.Nanosecond} {
		if _, err := newTrialTextReviewWithWindow(t.TempDir(), d); err == nil {
			t.Fatalf("invalid review window accepted: %v", d)
		}
	}
	review, err := newTrialTextReviewWithWindow(t.TempDir(), 45*time.Second)
	if err != nil || review.window != 45*time.Second {
		t.Fatal("explicit bounded review window", review, err)
	}
}
