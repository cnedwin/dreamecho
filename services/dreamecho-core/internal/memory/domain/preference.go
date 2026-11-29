package domain

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const PreferenceSetOperation = "profile.preference.set"
const PreferenceCorrectionOperation = "profile.correct"
const PreferenceForgetOperation = "profile.preference.forget"
const PreferenceTarget = "current-user-preferences"
const PreferencePurpose = "profile_personalization"
const PreferenceMaxCounter uint64 = 9007199254740991
const MaxAddressBytes = 320
const MaxAddressRunes = 80
const MaxPreferenceRequestBytes = 8192

var ErrPreferenceRevisionConflict = errors.New("account preference revision conflict")
var ErrPreferenceUnmigrated = errors.New("account preference metadata is unproven")
var ErrPreferenceNotReady = errors.New("account preference governance is not ready")
var ErrPreferenceRegionMismatch = fmt.Errorf("account preference original region mismatch: %w", ErrConflict)
var ErrPreferenceCounterExhausted = errors.New("account preference counter exhausted")
var ErrPreferenceFactNotActive = errors.New("account preference fact is not active")

type PreferenceCounterError struct{ Counter string }

func (e PreferenceCounterError) Error() string {
	return "account preference counter exhausted: " + e.Counter
}
func (e PreferenceCounterError) Unwrap() error { return ErrPreferenceCounterExhausted }

var preferenceSuffix = regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{26}$`)
var preferenceKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
var preferenceHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func PreferenceID(value, kind string) bool {
	prefix := "de_" + kind + "_"
	return strings.HasPrefix(value, prefix) && preferenceSuffix.MatchString(strings.TrimPrefix(value, prefix))
}
func ValidAddress(value string) bool {
	if !utf8.ValidString(value) || len(value) == 0 || len(value) > MaxAddressBytes || utf8.RuneCountInString(value) > MaxAddressRunes {
		return false
	}
	allWhiteSpace := true
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return false
		}
		if !(r >= 0x9 && r <= 0xd || r == 0x20 || r == 0x85 || r == 0xa0 || r == 0x1680 || r >= 0x2000 && r <= 0x200a || r == 0x2028 || r == 0x2029 || r == 0x202f || r == 0x205f || r == 0x3000) {
			allWhiteSpace = false
		}
	}
	return !allWhiteSpace
}
func PreferenceOperation(value string) bool {
	return PreferenceValueOperation(value) || value == PreferenceForgetOperation
}
func PreferenceValueOperation(value string) bool {
	return value == PreferenceSetOperation || value == PreferenceCorrectionOperation
}
func ValidPreferenceKey(value string) bool  { return preferenceKey.MatchString(value) }
func ValidPreferenceHash(value string) bool { return preferenceHash.MatchString(value) }

type DecodedAddressPreference struct {
	OperationType, Text, TargetFactID, RequestFingerprint, ContentHash, CorrectionReason string
	ExpectedProfileRevision                                                              uint64
}

type AddressPreferenceCommand struct {
	OperationID, ProfileID, FactID, SourceID, SuppressionID, IdempotencyKey string
	RequestJSON                                                             []byte
	SessionEpoch, AuthorizationVersion                                      uint64
}
type CorrectAddressPreferenceCommand AddressPreferenceCommand

func (c AddressPreferenceCommand) Validate() error {
	if !PreferenceID(c.OperationID, "operation") || !PreferenceID(c.ProfileID, "profile") || !PreferenceID(c.FactID, "fact") || !PreferenceID(c.SourceID, "source") || !PreferenceID(c.SuppressionID, "suppression") || !preferenceKey.MatchString(c.IdempotencyKey) || len(c.RequestJSON) == 0 || len(c.RequestJSON) > MaxPreferenceRequestBytes || c.SessionEpoch > PreferenceMaxCounter || c.AuthorizationVersion < 1 || c.AuthorizationVersion > PreferenceMaxCounter {
		return ErrInvalid
	}
	return nil
}

type PersistAddressPreference struct {
	Command AddressPreferenceCommand
	Decoded DecodedAddressPreference
}

// Immutable metadata only. Address text never belongs in a receipt or journal.
type PreferenceReceipt struct {
	OperationID, OperationType, TargetID, IdempotencyKey, RequestFingerprint string
	PreviousProfileRevision, ProfileRevision                                 uint64
	FactID, SourceID                                                         string
	SourceRevision                                                           uint64
	SupersededFactIDs, SuppressionIDs                                        []string
	CreatedAt                                                                time.Time
}
type PreferenceWriteResult struct {
	Receipt  PreferenceReceipt
	Replayed bool
}
type AddressPreferenceFact struct {
	FactID     string
	Source     SourceRef
	Text       string
	Revision   uint64
	RecordedAt time.Time
}
type CurrentPreference struct {
	Availability, ProfileID string
	ProfileRevision         uint64
	Fact                    *AddressPreferenceFact
	SourceManifest          SourceManifest
	GovernanceRevision      GovernanceRevision
	Watermark               Watermark
}
type PreferenceSourceQuery struct {
	FactID string
	Source SourceRef
}
type PreferenceSourceResult struct {
	Availability, FactID, SourceID, Text string
	Source                               SourceRef
	RecordedAt                           time.Time
}
