package domain

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

// A built-in voice is a reviewed provider licence origin, not a sample asset,
// Memory source, cloned voice or permission inferred from a provider URL.
type ProviderBuiltinVoiceRights struct {
	DeriveTTS             bool `json:"deriveTTS"`
	OutputPlayback        bool `json:"outputPlayback"`
	TenantWorldDerivative bool `json:"tenantWorldDerivative"`
	RevocableOutputs      bool `json:"revocableOutputs"`
	VoiceClone            bool `json:"voiceClone"`
}
type ProviderBuiltinVoiceSubmission struct {
	SchemaVersion       string                     `json:"schemaVersion"`
	Kind                string                     `json:"kind"`
	CommandID           string                     `json:"commandId"`
	SubmissionID        string                     `json:"submissionId"`
	ReviewerPrincipalID string                     `json:"reviewerPrincipalId"`
	DisplayName         string                     `json:"displayName"`
	Locale              string                     `json:"locale"`
	ProviderName        string                     `json:"providerName"`
	ProviderVoiceKey    string                     `json:"providerVoiceKey"`
	ProviderLicenseKey  string                     `json:"providerLicenseKey"`
	LicenseIssuer       string                     `json:"licenseIssuer"`
	LicenseText         string                     `json:"licenseText"`
	Rights              ProviderBuiltinVoiceRights `json:"rights"`
	LicenseValidUntil   time.Time                  `json:"licenseValidUntil"`
}
type ProviderBuiltinVoiceActor struct {
	Scope                              Owner
	Role                               string
	SessionEpoch, AuthorizationVersion uint64
	SubjectExpiresAt                   time.Time
}
type ProviderBuiltinVoiceReview struct {
	SchemaVersion           string    `json:"schemaVersion"`
	CommandID               string    `json:"commandId"`
	SubmissionID            string    `json:"submissionId"`
	LicenseOwnerPrincipalID string    `json:"licenseOwnerPrincipalId"`
	ExpectedSubmissionHash  string    `json:"expectedSubmissionHash"`
	Decision                string    `json:"decision"`
	AuthorizationID         string    `json:"authorizationId,omitempty"`
	AuthorizationRevision   uint64    `json:"authorizationRevision,omitempty"`
	ReviewNote              string    `json:"reviewNote"`
	ValidUntil              time.Time `json:"validUntil"`
}
type ProviderBuiltinVoiceLifecycle struct {
	SchemaVersion           string `json:"schemaVersion"`
	CommandID               string `json:"commandId"`
	SubmissionID            string `json:"submissionId"`
	LicenseOwnerPrincipalID string `json:"licenseOwnerPrincipalId"`
	Action                  string `json:"action"`
}
type ProviderBuiltinVoiceOrigin struct {
	Kind                    string                     `json:"kind"`
	CatalogVoiceID          string                     `json:"catalogVoiceId"`
	CatalogRevision         uint64                     `json:"catalogRevision"`
	SubmissionID            string                     `json:"submissionId"`
	SubmissionHash          string                     `json:"submissionHash"`
	LicenseOwnerPrincipalID string                     `json:"licenseOwnerPrincipalId"`
	ReviewerPrincipalID     string                     `json:"reviewerPrincipalId"`
	ReviewID                string                     `json:"reviewId"`
	ReviewEvidenceHash      string                     `json:"reviewEvidenceHash"`
	LicenseID               string                     `json:"licenseId"`
	LicenseVersion          string                     `json:"licenseVersion"`
	LicenseTextHash         string                     `json:"licenseTextHash"`
	ProviderIdentity        string                     `json:"providerIdentity"`
	ProviderProfileKey      string                     `json:"providerProfileKey"`
	ProviderModelKey        string                     `json:"providerModelKey"`
	ProviderVoiceKey        string                     `json:"providerVoiceKey"`
	Rights                  ProviderBuiltinVoiceRights `json:"rights"`
	ValidUntil              time.Time                  `json:"validUntil"`
}
type LicensedSampleVoiceOrigin struct {
	Kind                string `json:"kind"`
	LicensorPrincipalID string `json:"licensorPrincipalId"`
	ReviewerPrincipalID string `json:"reviewerPrincipalId"`
	ContentGrantID      string `json:"contentGrantId"`
	SourceAssetID       string `json:"sourceAssetId"`
	SourceAssetVersion  uint64 `json:"sourceAssetVersion"`
	SourceAssetHash     string `json:"sourceAssetHash"`
	LicenseID           string `json:"licenseId"`
	LicenseVersion      string `json:"licenseVersion"`
}
type ProviderBuiltinVoiceCommandQuery struct {
	SchemaVersion      string `json:"schemaVersion"`
	CommandID          string `json:"commandId"`
	RequestFingerprint string `json:"requestFingerprint"`
}
type ProviderBuiltinVoicePhysicalStatus struct {
	SchemaVersion  string `json:"schemaVersion"`
	SubmissionID   string `json:"submissionId"`
	EraseRequested bool   `json:"eraseRequested"`
	PhysicalState  string `json:"physicalState"`
	TargetCount    uint64 `json:"targetCount"`
	PendingCount   uint64 `json:"pendingCount"`
}
type ProviderBuiltinVoiceCommand struct {
	SchemaVersion      string                      `json:"schemaVersion"`
	CommandID          string                      `json:"commandId"`
	RequestFingerprint string                      `json:"requestFingerprint"`
	SubmissionID       string                      `json:"submissionId"`
	State              string                      `json:"state"`
	Origin             *ProviderBuiltinVoiceOrigin `json:"origin"`
	PhysicalState      string                      `json:"physicalState"`
	CreatedAt          time.Time                   `json:"createdAt"`
}
type ProviderBuiltinVoiceSubmissionSummary struct {
	SubmissionID            string    `json:"submissionId"`
	LicenseOwnerPrincipalID string    `json:"licenseOwnerPrincipalId"`
	ReviewerPrincipalID     string    `json:"reviewerPrincipalId"`
	DisplayName             string    `json:"displayName"`
	Locale                  string    `json:"locale"`
	SubmissionHash          string    `json:"submissionHash"`
	State                   string    `json:"state"`
	ValidUntil              time.Time `json:"validUntil"`
}
type ProviderBuiltinVoiceReviewRecord struct {
	SchemaVersion           string                         `json:"schemaVersion"`
	Submission              ProviderBuiltinVoiceSubmission `json:"submission"`
	LicenseOwnerPrincipalID string                         `json:"licenseOwnerPrincipalId"`
	SubmissionHash          string                         `json:"submissionHash"`
	LicenseTextHash         string                         `json:"licenseTextHash"`
	State                   string                         `json:"state"`
	IssuedAt                time.Time                      `json:"issuedAt"`
	ExpiresAt               time.Time                      `json:"expiresAt"`
}
type ProviderBuiltinVoiceReviewBackend struct {
	AuthorizationID       string    `json:"authorizationId"`
	AuthorizationRevision uint64    `json:"authorizationRevision"`
	ProviderIdentity      string    `json:"providerIdentity"`
	ProviderProfileKey    string    `json:"providerProfileKey"`
	ProviderModelKey      string    `json:"providerModelKey"`
	ValidUntil            time.Time `json:"validUntil"`
}
type ProviderBuiltinVoiceReviewer struct {
	ReviewerPrincipalID string    `json:"reviewerPrincipalId"`
	Label               string    `json:"label"`
	Revision            uint64    `json:"revision"`
	ValidUntil          time.Time `json:"validUntil"`
}
type ProviderBuiltinVoiceReviewerRegistration struct {
	SchemaVersion       string    `json:"schemaVersion"`
	CommandID           string    `json:"commandId"`
	Label               string    `json:"label"`
	AcceptLicenseReview bool      `json:"acceptLicenseReview"`
	ValidUntil          time.Time `json:"validUntil"`
}
type ProviderBuiltinVoiceReviewerReceipt struct {
	SchemaVersion      string                       `json:"schemaVersion"`
	CommandID          string                       `json:"commandId"`
	RequestFingerprint string                       `json:"requestFingerprint"`
	Reviewer           ProviderBuiltinVoiceReviewer `json:"reviewer"`
}
type ProviderBuiltinVoiceCatalogOption struct {
	CatalogVoiceID  string                           `json:"catalogVoiceId"`
	CatalogRevision uint64                           `json:"catalogRevision"`
	DisplayName     string                           `json:"displayName"`
	Locale          string                           `json:"locale"`
	Origin          ProviderBuiltinVoicePublicOrigin `json:"origin"`
}

// Viewers receive the reviewed origin identity and hash, not private licence
// documents, reviewer account details, deployment profiles or model bindings.
type ProviderBuiltinVoicePublicOrigin struct {
	Kind                  string    `json:"kind"`
	CatalogVoiceID        string    `json:"catalogVoiceId"`
	CatalogRevision       uint64    `json:"catalogRevision"`
	LicenseProvenanceHash string    `json:"licenseProvenanceHash"`
	ValidUntil            time.Time `json:"validUntil"`
}
type ProviderBuiltinVoiceCue struct {
	SourceRunID        string `json:"sourceRunId"`
	PlanID             string `json:"planId"`
	DeliveryHash       string `json:"deliveryHash"`
	DialogueCueID      string `json:"dialogueCueId"`
	SpeakerCharacterID string `json:"speakerCharacterId"`
}
type ProviderBuiltinVoiceSelection struct {
	SchemaVersion          string                  `json:"schemaVersion"`
	CommandID              string                  `json:"commandId"`
	Source                 ProviderBuiltinVoiceCue `json:"source"`
	CatalogVoiceID         string                  `json:"catalogVoiceId"`
	CatalogRevision        uint64                  `json:"catalogRevision"`
	ExpectedProvenanceHash string                  `json:"expectedProvenanceHash"`
}
type ProviderBuiltinVoiceCueWitness struct {
	Scope         Scope
	Source        ProviderBuiltinVoiceCue
	Locale        string
	WorldDelivery json.RawMessage
	ValidUntil    time.Time
}
type ProviderBuiltinVoiceBinding struct {
	SchemaVersion         string                           `json:"schemaVersion"`
	CommandID             string                           `json:"commandId"`
	RequestFingerprint    string                           `json:"requestFingerprint"`
	VoiceGrantID          string                           `json:"voiceGrantId"`
	Source                ProviderBuiltinVoiceCue          `json:"source"`
	Origin                ProviderBuiltinVoicePublicOrigin `json:"origin"`
	LicenseProvenanceHash string                           `json:"licenseProvenanceHash"`
	ValidUntil            time.Time                        `json:"validUntil"`
}

var builtinVoiceID = regexp.MustCompile(`^de_([a-z][a-z0-9]*)_[0-9a-hjkmnp-tv-z]{26}$`)
var builtinVoiceHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
var builtinVoiceProvider = regexp.MustCompile(`^http-speech:[0-9a-f]{64}$`)
var builtinVoiceKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
var builtinProviderVoiceKey = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)
var builtinVoiceLocale = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8}){0,3}$`)

func BuiltinVoiceID(v, k string) bool {
	return strings.HasPrefix(v, "de_"+k+"_") && builtinVoiceID.MatchString(v)
}
func ValidBuiltinVoiceRights(v ProviderBuiltinVoiceRights) bool {
	return v.DeriveTTS && v.OutputPlayback && v.TenantWorldDerivative && v.RevocableOutputs && !v.VoiceClone
}
func ValidateBuiltinVoiceSubmission(v ProviderBuiltinVoiceSubmission, now time.Time) error {
	if v.SchemaVersion != "1" || v.Kind != "provider_builtin" || !BuiltinVoiceID(v.CommandID, "operation") || !BuiltinVoiceID(v.SubmissionID, "voicesubmission") || !BuiltinVoiceID(v.ReviewerPrincipalID, "principal") || len(strings.TrimSpace(v.DisplayName)) < 1 || len(v.DisplayName) > 160 || !builtinVoiceLocale.MatchString(v.Locale) || len(strings.TrimSpace(v.ProviderName)) < 1 || len(v.ProviderName) > 160 || !builtinProviderVoiceKey.MatchString(v.ProviderVoiceKey) || len(strings.TrimSpace(v.ProviderLicenseKey)) < 1 || len(v.ProviderLicenseKey) > 256 || len(strings.TrimSpace(v.LicenseIssuer)) < 1 || len(v.LicenseIssuer) > 256 || len(strings.TrimSpace(v.LicenseText)) < 1 || len(v.LicenseText) > 32768 || !ValidBuiltinVoiceRights(v.Rights) || !now.Before(v.LicenseValidUntil) {
		return ErrInvalid
	}
	return nil
}
func ValidateBuiltinVoiceCue(v ProviderBuiltinVoiceCue) bool {
	return BuiltinVoiceID(v.SourceRunID, "run") && BuiltinVoiceID(v.PlanID, "plan") && builtinVoiceHash.MatchString(v.DeliveryHash) && BuiltinVoiceID(v.DialogueCueID, "cue") && BuiltinVoiceID(v.SpeakerCharacterID, "character")
}
func ValidateBuiltinVoiceSelection(v ProviderBuiltinVoiceSelection) error {
	if v.SchemaVersion != "1" || !BuiltinVoiceID(v.CommandID, "operation") || !ValidateBuiltinVoiceCue(v.Source) || !BuiltinVoiceID(v.CatalogVoiceID, "voicecatalog") || v.CatalogRevision < 1 || v.CatalogRevision > 9007199254740991 || !builtinVoiceHash.MatchString(v.ExpectedProvenanceHash) {
		return ErrInvalid
	}
	return nil
}
