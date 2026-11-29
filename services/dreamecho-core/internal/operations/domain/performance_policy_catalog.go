package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"time"
)

const (
	PerformancePolicyCreate                  = "performance_policy.create"
	PerformancePolicyUpdate                  = "performance_policy.update"
	MaxPerformancePolicyRequestBytes         = 270336
	MaxPerformancePolicyResponseBytes        = 1048576
	MaxPerformancePolicyRevision      uint64 = 9007199254740991
)

var (
	ErrPerformancePolicyNotFound          = errors.New("performance policy not found")
	ErrPerformancePolicyConflict          = errors.New("performance policy original identity conflict")
	ErrPerformancePolicyAlreadyExists     = errors.New("performance policy already exists")
	ErrPerformancePolicyETagConflict      = errors.New("performance policy etag conflict")
	ErrPerformancePolicyRevisionExhausted = errors.New("performance policy revision exhausted")
	ErrPerformancePolicyUnavailable       = errors.New("performance policy unavailable")
)
var policySuffix = regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{26}$`)
var policyOriginalKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
var policyHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func ValidPerformancePolicyID(id, kind string) bool {
	prefix := "de_" + kind + "_"
	return len(id) == len(prefix)+26 && id[:len(prefix)] == prefix && policySuffix.MatchString(id[len(prefix):])
}
func ValidPerformancePolicyScope(s Scope) bool {
	return ValidPerformancePolicyID(s.TenantID, "tenant") && ValidPerformancePolicyID(s.PrincipalID, "principal") && len(s.Region) > 0 && len(s.Region) <= 64 && s.InstanceID == "" && s.BranchID == ""
}

type PerformancePolicyMetadata struct {
	PolicyID    string    `json:"policyId"`
	Revision    uint64    `json:"revision"`
	ContentHash string    `json:"contentHash"`
	ETag        string    `json:"etag"`
	PublishedBy string    `json:"publishedBy"`
	PublishedAt time.Time `json:"publishedAt"`
}
type PerformancePolicySnapshot struct {
	Metadata       PerformancePolicyMetadata `json:"metadata"`
	DefinitionJSON json.RawMessage           `json:"definition"`
}
type PerformancePolicyReceipt struct {
	OperationID        string                     `json:"operationId"`
	OperationType      string                     `json:"operationType"`
	TargetID           string                     `json:"targetId"`
	IdempotencyKey     string                     `json:"idempotencyKey"`
	RequestFingerprint string                     `json:"requestFingerprint"`
	PreviousMetadata   *PerformancePolicyMetadata `json:"previousMetadata"`
	Metadata           PerformancePolicyMetadata  `json:"metadata"`
}
type PerformancePolicyWrite struct {
	Receipt  PerformancePolicyReceipt
	Snapshot PerformancePolicySnapshot
	Replayed bool
}
type PerformancePolicyOriginalQuery struct {
	OperationType      string `json:"operationType"`
	TargetID           string `json:"targetId"`
	IdempotencyKey     string `json:"idempotencyKey"`
	RequestFingerprint string `json:"requestFingerprint"`
}

func (q PerformancePolicyOriginalQuery) Validate() error {
	if (q.OperationType != PerformancePolicyCreate && q.OperationType != PerformancePolicyUpdate) || !performanceText(q.TargetID, 1, 80, false) || !policyOriginalKey.MatchString(q.IdempotencyKey) || !policyHash.MatchString(q.RequestFingerprint) {
		return ErrPerformancePolicyInvalid
	}
	return nil
}

type DecodedPerformancePolicy struct {
	CanonicalRequestJSON, CanonicalDefinitionJSON []byte
	ContentHash, RequestFingerprint               string
}
type PerformancePolicyCommand struct {
	OperationID, PolicyID, IdempotencyKey, IfMatch string
	RequestJSON                                    []byte
	SessionEpoch, AuthorizationVersion             uint64
}
type PersistPerformancePolicy struct {
	Kind    string
	Command PerformancePolicyCommand
	Decoded DecodedPerformancePolicy
}

func PerformancePolicyRawHash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}
func PerformancePolicyETag(m PerformancePolicyMetadata) string {
	if !ValidPerformancePolicyID(m.PolicyID, "policy") || !policyHash.MatchString(m.ContentHash) || m.Revision < 1 || m.Revision > MaxPerformancePolicyRevision {
		return ""
	}
	raw, err := json.Marshal(struct {
		ContentHash string `json:"contentHash"`
		PolicyID    string `json:"policyId"`
		Revision    uint64 `json:"revision"`
	}{m.ContentHash, m.PolicyID, m.Revision})
	if err != nil {
		return ""
	}
	// These three sorted fields contain only validated ASCII and a safe integer;
	// stdlib JSON is exactly their JCS encoding, without a general JSON codec.
	return `"dreamecho-performance-policy-` + PerformancePolicyRawHash(raw)[7:] + `"`
}
func (m PerformancePolicyMetadata) Validate() error {
	if !ValidPerformancePolicyID(m.PolicyID, "policy") || m.Revision < 1 || m.Revision > MaxPerformancePolicyRevision || !policyHash.MatchString(m.ContentHash) || !ValidPerformancePolicyID(m.PublishedBy, "principal") || m.PublishedAt.IsZero() || m.ETag != PerformancePolicyETag(m) {
		return ErrPerformancePolicyUnavailable
	}
	return nil
}
func (s PerformancePolicySnapshot) Validate() error {
	if s.Metadata.Validate() != nil || len(s.DefinitionJSON) > MaxPerformancePolicyBytes {
		return ErrPerformancePolicyUnavailable
	}
	if !json.Valid(s.DefinitionJSON) || PerformancePolicyRawHash(s.DefinitionJSON) != s.Metadata.ContentHash {
		return ErrPerformancePolicyUnavailable
	}
	return nil
}
