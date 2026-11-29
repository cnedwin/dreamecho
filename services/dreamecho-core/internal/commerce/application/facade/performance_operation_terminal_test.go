package facade

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func operationOpenState(t *testing.T, m *operationMemory, p ApprovedPerformanceAdmission) {
	t.Helper()
	r := m.original.Record
	body := PerformanceOperationStateBody{Admission: r.Write.Admission, ControlVersion: p.Control.ControlVersion, Fence: p.Control.Fence, AuthorityGeneration: p.Control.AuthorityGeneration, Status: "accepted", Funding: r.Write.Admission.Body.Funding, Terminal: nil}
	h, tag, raw, e := operationTag("perfstate", body)
	if e != nil {
		t.Fatal(e)
	}
	m.state = StoredPerformanceOperationState{State: PerformanceOperationState{Body: body, Metadata: PerformanceOperationStateMetadata{ContentHash: h, Tag: tag}}, Admission: *r, Funding: r.Funding, Control: p.Control, CanonicalStateJSON: raw}
}
func operationResultFixture(t *testing.T, p ApprovedPerformanceAdmission) (PerformanceGeneratedResultReference, PerformanceContentWitness, []byte, string) {
	t.Helper()
	payload, e := accountCanonical(map[string]any{"kind": "text", "text": "Actual controlled unit candidate."})
	if e != nil {
		t.Fatal(e)
	}
	hash := accountHashBytes(payload)
	result := PerformanceGeneratedResultReference{ResultID: "de_perfresult_99999999999999999999999999", Kind: "text", Source: PerformanceGenerationSourceReference{OwnerScopeHash: p.Input.Source.OwnerScopeHash, SourceID: "de_gensource_99999999999999999999999999", SourceRevision: 1, ContentHash: hash}, ContentHash: hash, CanonicalBytes: uint64(len(payload))}
	dependencyHash := "sha256:" + strings.Repeat("e", 64)
	w := PerformanceContentWitness{Source: result.Source, Kind: "RESULT", OperationID: p.OperationID, CanonicalBytes: result.CanonicalBytes, SourceEpoch: 1, OwnerFence: 1, DAGHash: "sha256:" + strings.Repeat("d", 64), DependencyManifestHash: dependencyHash, CertificateHash: "sha256:" + strings.Repeat("f", 64)}
	manifest, e := PerformanceGenerationManifestHash(p.OperationID, p.Input.Source, result, dependencyHash)
	if e != nil {
		t.Fatal(e)
	}
	return result, w, payload, manifest
}
func TestPerformanceOperationActualPreparePersistsMetadataBeforeTerminal(t *testing.T) {
	s, m, a, c, p := operationUnit(t, false)
	if _, e := s.Accept(context.Background(), a, c, p); e != nil {
		t.Fatal(e)
	}
	operationOpenState(t, m, p)
	actor := operationControlActor(a, p.Control)
	result, _, _, manifest := operationResultFixture(t, p)
	prepared, e := s.PrepareResult(context.Background(), actor, result, manifest)
	if e != nil || prepared.Status != "prepared" || prepared.ControlVersion != 2 || prepared.Fence != 1 || prepared.PreparedResult == nil {
		t.Fatal("actual prepared control", e)
	}
	again, e := s.PrepareResult(context.Background(), actor, result, manifest)
	if e != nil || again.ControlVersion != prepared.ControlVersion {
		t.Fatal("idempotent prepare advanced control", e)
	}
	bad := result
	bad.ResultID = "de_perfresult_88888888888888888888888888"
	if _, e := s.PrepareResult(context.Background(), actor, bad, manifest); e == nil {
		t.Fatal("changed result replaced prepared source")
	}
	m.now = m.now.Add(2 * time.Hour)
	current, e := s.ReadWorkerCurrent(context.Background(), actor, p.OperationID)
	if e != nil || current.Control.ControlVersion != 2 {
		t.Fatal("worker read depended on expired user session", e)
	}
}
func operationPreparedTerminal(t *testing.T) (*PerformanceOperationService, *operationMemory, PerformanceTerminalActor, PersistPerformanceTerminal) {
	t.Helper()
	s, m, a, c, p := operationUnit(t, false)
	if _, e := s.Accept(context.Background(), a, c, p); e != nil {
		t.Fatal(e)
	}
	operationOpenState(t, m, p)
	actor := operationControlActor(a, p.Control)
	result, w, payload, manifest := operationResultFixture(t, p)
	control, e := s.PrepareResult(context.Background(), actor, result, manifest)
	if e != nil {
		t.Fatal(e)
	}
	actor.ControlVersion = control.ControlVersion
	approved := ApprovedPerformanceTerminal{Actor: actor, Admission: *m.original.Record, Kind: "committed", Input: p.Input, Result: &result, ResultWitness: &w, CanonicalResultJSON: payload, GenerationManifestHash: manifest}
	prepared, e := s.PrepareTerminal(context.Background(), actor, approved)
	if e != nil {
		t.Fatal(e)
	}
	return s, m, actor, prepared
}
func TestPerformanceOperationPreparedResultTamperCannotCapture(t *testing.T) {
	s, m, actor, p := operationPreparedTerminal(t)
	var body PerformanceCommittedTerminalBody
	if json.Unmarshal(p.Record.Terminal.Body, &body) != nil {
		t.Fatal("terminal")
	}
	body.Result.ResultID = "de_perfresult_88888888888888888888888888"
	body.Result.Source.SourceID = "de_gensource_88888888888888888888888888"
	body.Result.ContentHash = "sha256:" + strings.Repeat("a", 64)
	body.Result.Source.ContentHash = body.Result.ContentHash
	hash, tag, raw, e := operationTag("perfterm", body)
	if e != nil {
		t.Fatal(e)
	}
	p.Record.Terminal.Body = raw
	p.Record.Terminal.Metadata = PerformanceTerminalMetadata{ContentHash: hash, Tag: tag}
	p.Record.CanonicalTerminalJSON = raw
	p.Record.TerminalHash = hash
	p.Record.TerminalTag = tag
	m.calls = nil
	if _, e := s.CommitPrepared(context.Background(), actor, p); e == nil {
		t.Fatal("coherently rehashed foreign prepared result reached capture")
	}
	for _, call := range m.calls {
		if call == "terminal" {
			t.Fatal("tamper sent to terminal writer")
		}
	}
}
func TestPerformanceOperationTerminalOriginalRejectsChangedResultWithoutRegeneration(t *testing.T) {
	s, m, actor, p := operationPreparedTerminal(t)
	committed, e := s.CommitPrepared(context.Background(), actor, p)
	if e != nil {
		t.Fatal(e)
	}
	m.now = m.now.Add(2 * time.Hour)
	m.calls = nil
	p.Approved.CanonicalResultJSON = nil
	old, e := s.CommitPrepared(context.Background(), actor, p)
	if e != nil || !operationSame(old, committed) {
		t.Fatal("bodyless worker original required liveuser/input", e)
	}
	for _, call := range m.calls {
		if call == "terminal" || call == "current" {
			t.Fatal("original retried financial mutation")
		}
	}
	changed := p.Approved
	result := *changed.Result
	result.ContentHash = "sha256:" + strings.Repeat("a", 64)
	result.Source.ContentHash = result.ContentHash
	changed.Result = &result
	if _, e := s.ApplyTerminal(context.Background(), actor, changed); e == nil {
		t.Fatal("changed result was silently treated as same terminal")
	}
}
func TestPerformanceOperationKnownAbortRejectsUnknownAndPreservesOriginalWindows(t *testing.T) {
	s, m, a, c, p := operationUnit(t, false)
	if _, e := s.Accept(context.Background(), a, c, p); e != nil {
		t.Fatal(e)
	}
	operationOpenState(t, m, p)
	actor := operationControlActor(a, p.Control)
	n := PerformanceNegativeEvidence{PerformanceFundingEvidence: PerformanceFundingEvidence{OperationID: p.OperationID, AdmissionHash: m.original.Record.AdmissionHash, ControlVersion: 2, Fence: 1, AuthorityGeneration: 1}, ClosedFence: 1, NextFence: 2, Reason: "timeout", ExclusionHash: "sha256:" + strings.Repeat("b", 64)}
	approved := ApprovedPerformanceTerminal{Admission: *m.original.Record, Kind: "aborted", Negative: &n}
	if _, e := s.AbortKnown(context.Background(), actor, approved); e == nil {
		t.Fatal("timeout released holds")
	}
	n.Reason = "failed_known_negative"
	m.now = m.now.Add(24 * time.Hour)
	terminal, e := s.AbortKnown(context.Background(), actor, approved)
	if e != nil {
		t.Fatal(e)
	}
	var body PerformanceAbortedTerminalBody
	if json.Unmarshal(terminal.Body, &body) != nil || body.Funding.Phase != "ABORTED" || body.NextFence != 2 || body.ControlVersion != 2 {
		t.Fatal("bad knownnegative closure")
	}
	if body.Funding.Quota.Windows[0].StartsAt != m.original.Record.Write.Admission.Body.Funding.Quota.Windows[0].StartsAt {
		t.Fatal("terminal moved original UTC quota window")
	}
}
func TestPerformanceOperationPreparedErasureCanCloseOnlyThroughWorkerKnownNegative(t *testing.T) {
	s, m, actor, p := operationPreparedTerminal(t)
	m.now = m.now.Add(24 * time.Hour)
	n := PerformanceNegativeEvidence{PerformanceFundingEvidence: PerformanceFundingEvidence{OperationID: actor.OperationID, AdmissionHash: p.Record.AdmissionHash, ControlVersion: actor.ControlVersion + 1, Fence: actor.Fence, AuthorityGeneration: actor.AuthorityGeneration}, ClosedFence: actor.Fence, NextFence: actor.Fence + 1, Reason: "source_unavailable", ExclusionHash: "sha256:" + strings.Repeat("b", 64)}
	terminal, e := s.AbortKnown(context.Background(), actor, ApprovedPerformanceTerminal{Admission: p.Record.Admission, Kind: "aborted", Negative: &n})
	if e != nil {
		t.Fatal("prepared erased-source operation stuck without body/currentuser", e)
	}
	var body PerformanceAbortedTerminalBody
	if json.Unmarshal(terminal.Body, &body) != nil || body.Funding.Phase != "ABORTED" || body.ControlVersion != actor.ControlVersion+1 {
		t.Fatal("bad negative closure")
	}
}
func TestPerformanceOperationCurrentCannotChangeAdmittedCommitIdentity(t *testing.T) {
	s, m, a, c, p := operationUnit(t, false)
	if _, e := s.Accept(context.Background(), a, c, p); e != nil {
		t.Fatal(e)
	}
	operationOpenState(t, m, p)
	m.state.Control.CommitKey = "de_commit_88888888888888888888888888"
	if _, e := s.ReadCurrent(context.Background(), a, p.OperationID); e == nil {
		t.Fatal("current snapshot changed original commit identity")
	}
}
func TestPerformanceOperationTagResultCannotExceedAcceptedMaximumBeforeCapture(t *testing.T) {
	s, m, a, c, p := operationUnitCapability(t, false, false, "ugc_tags", 1)
	if _, e := s.Accept(context.Background(), a, c, p); e != nil {
		t.Fatal(e)
	}
	operationOpenState(t, m, p)
	actor := operationControlActor(a, p.Control)
	result, w, _, _ := operationResultFixture(t, p)
	payload, e := accountCanonical(map[string]any{"kind": "tags", "tags": []string{"one", "two"}})
	if e != nil {
		t.Fatal(e)
	}
	result.Kind = "tags"
	result.ContentHash = accountHashBytes(payload)
	result.Source.ContentHash = result.ContentHash
	result.CanonicalBytes = uint64(len(payload))
	w.Source = result.Source
	w.CanonicalBytes = result.CanonicalBytes
	manifest, e := PerformanceGenerationManifestHash(p.OperationID, p.Input.Source, result, w.DependencyManifestHash)
	if e != nil {
		t.Fatal(e)
	}
	control, e := s.PrepareResult(context.Background(), actor, result, manifest)
	if e != nil {
		t.Fatal(e)
	}
	actor.ControlVersion = control.ControlVersion
	if _, e := s.PrepareTerminal(context.Background(), actor, ApprovedPerformanceTerminal{Admission: *m.original.Record, Kind: "committed", Input: p.Input, Result: &result, ResultWitness: &w, CanonicalResultJSON: payload, GenerationManifestHash: manifest}); e == nil {
		t.Fatal("maxTags1 accepted2-tag result for capture")
	}
	if m.terminal.Located {
		t.Fatal("tag overflow settled")
	}
}

func TestPerformanceOperationManifestUsesDirectDependencyInsteadOfClosure(t *testing.T) {
	_, _, _, p := operationPreparedTerminal(t)
	if p.Approved.ResultWitness.DependencyManifestHash == p.Approved.ResultWitness.DAGHash {
		t.Fatal("fixture collapsed direct and transitive proof")
	}
}
