package domain

import (
	"strings"
	"testing"
)

func TestCommunityReportAndReviewRequireExactVersion(t *testing.T) {
	item := "de_community_" + strings.Repeat("1", 26)
	hash := "sha256:" + strings.Repeat("a", 64)
	rev := uint64(4)
	reason := "harassment"
	decision := "approve"
	report := Command{SchemaVersion: "1", Action: "report", ItemID: &item, ExpectedRevision: &rev, ExpectedHash: &hash, Reason: &reason}
	if !report.Valid("PLAYER") {
		t.Fatal("exact report rejected")
	}
	noHash := report
	noHash.ExpectedHash = nil
	if noHash.Valid("PLAYER") {
		t.Fatal("report without observed hash accepted")
	}
	if report.Valid("OPERATOR") {
		t.Fatal("operator may not impersonate player report")
	}
	review := Command{SchemaVersion: "1", Action: "moderate", ItemID: &item, ExpectedRevision: &rev, ExpectedHash: &hash, Decision: &decision, Reason: &reason}
	if !review.Valid("OPERATOR") {
		t.Fatal("exact review rejected")
	}
	review.ExpectedRevision = nil
	if review.Valid("OPERATOR") {
		t.Fatal("review without exact revision accepted")
	}
}

func TestCommunityClosedCommandsAndDepthIndependentBodyLimits(t *testing.T) {
	kind := "post"
	body := Body{Text: "hello", DisplayName: ""}
	command := Command{SchemaVersion: "1", Action: "create", Kind: &kind, Body: &body}
	if !command.Valid("PLAYER") {
		t.Fatal("plain-text draft rejected")
	}
	unwanted := true
	command.Desired = &unwanted
	if command.Valid("PLAYER") {
		t.Fatal("foreign field on create accepted")
	}
	body.Text = strings.Repeat("a", 4001)
	if body.Valid("post") {
		t.Fatal("oversized text accepted")
	}
}
