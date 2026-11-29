package domain

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var authorExecutionKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
var authorExecutionLogin = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
var authorExecutionHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func authorExecutionID(value, kind string) bool {
	return len(value) == len(kind)+30 && regexp.MustCompile(`^de_`+kind+`_[0-9a-hjkmnp-tv-z]{26}$`).MatchString(value)
}
func authorExecutionRegion(value string) bool {
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) < 1 || utf8.RuneCountInString(value) > 64 {
		return false
	}
	for _, r := range value {
		if r < 32 || r == 127 {
			return false
		}
	}
	return true
}
func authorExecutionCounter(value uint64) bool { return value > 0 && value <= 9007199254740991 }
func ValidateAuthorExecutionLocator(v AuthorExecutionLocator) error {
	s := v.Scope
	if !authorExecutionID(s.TenantID, "tenant") || !authorExecutionID(s.PrincipalID, "principal") || !authorExecutionRegion(s.Region) || s.InstanceID != "" || s.BranchID != "" || !authorExecutionID(v.TaskID, "job") || !authorExecutionID(v.OperationID, "perfop") {
		return ErrAuthorExecutionInvalid
	}
	return nil
}
func ValidateAuthorExecutionService(v AuthorExecutionServiceRegistration) error {
	if !authorExecutionKey.MatchString(v.ServiceKey) || !authorExecutionRegion(v.Region) || !authorExecutionLogin.MatchString(v.ExecutionLogin) || !authorExecutionLogin.MatchString(v.DiscoveryLogin) || v.ExecutionLogin == v.DiscoveryLogin || !authorExecutionID(v.WorkerID, "worker") || !authorExecutionID(v.WriterID, "writer") || !authorExecutionHash.MatchString(v.AuthorityIdentityHash) || !authorExecutionCounter(v.Version) || !authorExecutionCounter(v.AuthorizationVersion) || !authorCapabilityServiceKind(v) || !authorExecutionKey.MatchString(v.HandlerKey) || !authorExecutionHash.MatchString(v.HandlerVersion) || !authorExecutionHash.MatchString(v.RecipeVersion) || !authorExecutionHash.MatchString(v.ConfigurationHash) || len(v.CanonicalConfigurationJSON) == 0 || len(v.CanonicalConfigurationJSON) > 262144 || !utf8.Valid(v.CanonicalConfigurationJSON) || !json.Valid(v.CanonicalConfigurationJSON) || v.Capabilities == nil || len(v.Capabilities) < 1 || len(v.Capabilities) > 2 || v.OfferKeys == nil || len(v.OfferKeys) > 128 {
		return ErrAuthorExecutionInvalid
	}
	seen := map[string]bool{}
	for _, c := range v.Capabilities {
		if (c != "ugc_text" && c != "ugc_tags") || seen[c] {
			return ErrAuthorExecutionInvalid
		}
		seen[c] = true
	}
	seen = map[string]bool{}
	for _, k := range v.OfferKeys {
		if !authorExecutionKey.MatchString(k) || seen[k] {
			return ErrAuthorExecutionInvalid
		}
		seen[k] = true
	}
	return nil
}
func ValidateAuthorExecutionContextBytes(n uint64) error {
	if n == 0 || n > MaxAuthorSyntheticContextBytes {
		return ErrAuthorExecutionContextLimit
	}
	return nil
}
func AuthorExecutionLeaseUntil(now time.Time, duration time.Duration, deadline time.Time) (time.Time, error) {
	if now.IsZero() || deadline.IsZero() || !now.Before(deadline) || duration < time.Second || duration > 90*time.Second {
		return time.Time{}, ErrAuthorExecutionInvalid
	}
	until := now.Add(duration)
	if deadline.Before(until) {
		until = deadline
	}
	return until.UTC(), nil
}
func CloneAuthorExecutionTask(v AuthorExecutionTask) AuthorExecutionTask {
	v.CanonicalContextRecipeJSON = append([]byte(nil), v.CanonicalContextRecipeJSON...)
	v.CanonicalConfigurationJSON = append([]byte(nil), v.CanonicalConfigurationJSON...)
	clone := func(p *string) *string {
		if p == nil {
			return nil
		}
		x := *p
		return &x
	}
	v.LocalAuthorizationHash = clone(v.LocalAuthorizationHash)
	v.LocalCompletionHash = clone(v.LocalCompletionHash)
	v.TerminalHash = clone(v.TerminalHash)
	return v
}
func CloneAuthorExecutionService(v AuthorExecutionServiceRegistration) AuthorExecutionServiceRegistration {
	v.CanonicalConfigurationJSON = append([]byte(nil), v.CanonicalConfigurationJSON...)
	if v.Capabilities != nil {
		v.Capabilities = append([]string{}, v.Capabilities...)
	}
	if v.OfferKeys != nil {
		v.OfferKeys = append([]string{}, v.OfferKeys...)
	}
	return v
}
func AuthorExecutionServiceSupports(v AuthorExecutionServiceRegistration, capability, offer string) bool {
	if ValidateAuthorExecutionService(v) != nil || !v.Active {
		return false
	}
	has := func(values []string, k string) bool {
		for _, x := range values {
			if x == k {
				return true
			}
		}
		return false
	}
	return has(v.Capabilities, capability) && has(v.OfferKeys, offer) && !strings.ContainsRune(offer, '\x00')
}

func AuthorExecutionLeaseFromTask(t AuthorExecutionTask) AuthorExecutionLease {
	return AuthorExecutionLease{AuthorExecutionLocator: t.AuthorExecutionLocator, ServiceKey: t.ServiceKey, ServiceVersion: t.ServiceVersion, ServiceAuthorizationVersion: t.LeaseServiceAuthorizationVersion, RunnerID: t.RunnerID, ClaimID: t.ClaimID, LeaseEpoch: t.LeaseEpoch, TaskVersion: t.TaskVersion, LeaseUntil: t.LeaseUntil, AuthorityGeneration: t.AuthorityGeneration, AuthorityIdentityHash: t.AuthorityIdentityHash}
}
func AuthorExecutionLeaseMatches(t AuthorExecutionTask, l AuthorExecutionLease) bool {
	return t.AuthorExecutionLocator == l.AuthorExecutionLocator && t.ServiceKey == l.ServiceKey && t.ServiceVersion == l.ServiceVersion && t.LeaseServiceAuthorizationVersion == l.ServiceAuthorizationVersion && t.RunnerID == l.RunnerID && t.ClaimID == l.ClaimID && t.LeaseEpoch == l.LeaseEpoch && t.TaskVersion == l.TaskVersion && t.LeaseUntil.Equal(l.LeaseUntil) && t.AuthorityGeneration == l.AuthorityGeneration && t.AuthorityIdentityHash == l.AuthorityIdentityHash
}
func AuthorExecutionTaskUnsafe(t AuthorExecutionTask) bool {
	return t.HasConsumedDispatch || t.HasUnknownDispatch || t.HasPrepared || t.LocalAuthorizationHash != nil && t.LocalCompletionHash == nil
}
func AuthorExecutionCanCompute(t AuthorExecutionTask, l AuthorExecutionLease, now time.Time) bool {
	return ValidateAuthorExecutionTask(t) == nil && !now.IsZero() && t.State == "LEASED" && t.TerminalHash == nil && !AuthorExecutionTaskUnsafe(t) && t.ServiceActive && authorExecutionCounter(t.LeaseEpoch) && authorExecutionCounter(t.TaskVersion) && authorExecutionCounter(t.ServiceVersion) && authorExecutionCounter(t.LeaseServiceAuthorizationVersion) && t.CurrentServiceAuthorizationVersion == t.LeaseServiceAuthorizationVersion && now.Before(t.LeaseUntil) && now.Before(t.DeadlineAt) && AuthorExecutionLeaseMatches(t, l)
}

// A decision is not a grant or negative proof. Handoff and negative recovery
// still require the actual independent writer and exclusive stored barriers.
func AuthorExecutionTaskDecision(t AuthorExecutionTask, now time.Time) string {
	if ValidateAuthorExecutionTask(t) != nil || now.IsZero() {
		return "inspect_original"
	}
	if t.State == "DONE" || t.TerminalHash != nil {
		return "terminal"
	}
	if AuthorExecutionTaskUnsafe(t) || t.State == "RECONCILING" {
		return "inspect_original"
	}
	if !t.ServiceActive || !now.Before(t.DeadlineAt) {
		return "negative_recovery_required"
	}
	if t.AvailableAt.After(now) {
		return "busy"
	}
	if t.State == "LEASED" {
		if t.LeaseUntil.After(now) {
			return "busy"
		}
		return "handoff_required"
	}
	if t.State == "PENDING" && t.LeaseEpoch == 0 {
		return "claim_pending"
	}
	return "inspect_original"
}

func ValidateAuthorExecutionTask(t AuthorExecutionTask) error {
	if ValidateAuthorExecutionLocator(t.AuthorExecutionLocator) != nil || !authorExecutionKey.MatchString(t.ServiceKey) || !authorExecutionCounter(t.ServiceVersion) || !authorExecutionCounter(t.CurrentServiceAuthorizationVersion) || !authorExecutionCounter(t.TaskVersion) || !authorExecutionCounter(t.ControlVersion) || !authorExecutionCounter(t.Fence) || !authorExecutionCounter(t.AuthorityGeneration) || ValidateAuthorExecutionContextBytes(t.ContextCanonicalBytes) != nil || !authorExecutionID(t.WorkerID, "worker") || !authorExecutionID(t.AssignmentID, "assignment") || !authorExecutionID(t.WriterID, "writer") || !authorExecutionLogin.MatchString(t.AssignedServiceLogin) || t.AvailableAt.IsZero() || t.DeadlineAt.IsZero() || t.ClockAt.IsZero() {
		return ErrAuthorExecutionInvalid
	}
	for _, h := range []string{t.AdmissionHash, t.AdmissionRequestFingerprint, t.TaskHash, t.ContextHash, t.ConfigurationHash, t.HandlerVersion, t.RecipeVersion, t.WriterEvidenceHash, t.AuthorityIdentityHash} {
		if !authorExecutionHash.MatchString(h) {
			return ErrAuthorExecutionInvalid
		}
	}
	for _, raw := range []struct {
		data []byte
		max  int
	}{{t.CanonicalContextRecipeJSON, 16384}, {t.CanonicalConfigurationJSON, 262144}} {
		if len(raw.data) == 0 || len(raw.data) > raw.max || !utf8.Valid(raw.data) || !json.Valid(raw.data) {
			return ErrAuthorExecutionInvalid
		}
	}
	for _, h := range []*string{t.LocalAuthorizationHash, t.LocalCompletionHash, t.TerminalHash} {
		if h != nil && !authorExecutionHash.MatchString(*h) {
			return ErrAuthorExecutionInvalid
		}
	}
	if t.LeaseEpoch == 0 {
		if t.RunnerID != "" || t.ClaimID != "" || !t.LeaseUntil.IsZero() || t.LeaseServiceAuthorizationVersion != 0 {
			return ErrAuthorExecutionInvalid
		}
	} else if !authorExecutionCounter(t.LeaseEpoch) || !authorExecutionID(t.RunnerID, "worker") || !authorExecutionID(t.ClaimID, "claim") || t.LeaseUntil.IsZero() || !authorExecutionCounter(t.LeaseServiceAuthorizationVersion) {
		return ErrAuthorExecutionInvalid
	}
	switch t.State {
	case "PENDING":
		if t.LeaseEpoch != 0 || t.TerminalHash != nil || t.LocalAuthorizationHash != nil || t.LocalCompletionHash != nil {
			return ErrAuthorExecutionInvalid
		}
	case "LEASED":
		if t.LeaseEpoch == 0 || t.TerminalHash != nil {
			return ErrAuthorExecutionInvalid
		}
	case "RECONCILING":
	case "DONE":
		if t.TerminalHash == nil {
			return ErrAuthorExecutionInvalid
		}
	default:
		return ErrAuthorExecutionInvalid
	}
	return nil
}
