package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"time"
	"unicode/utf8"
)

const PublicationUGCReaderVersion = "dreamecho.catalog_preview.v1"
const PublicationUGCRequestBytes = 16384
const PublicationUGCResponseBytes = 393216

var ErrPublicationUGCBlocked = errors.New("publication validation or review is not current")
var ErrPublicationUGCConsentRequired = errors.New("actual role versions require explicit World use consent")
var ErrPublicationUGCForbidden = errors.New("publication access is not authorized")
var ErrPublicationUGCUnavailable = errors.New("publication policy or validation producer is not configured")

type PublicationUGCTarget struct {
	Kind        string `json:"kind"`
	TargetID    string `json:"targetId"`
	Revision    uint64 `json:"revision"`
	ContentHash string `json:"contentHash"`
	ETag        string `json:"etag"`
}

func (t PublicationUGCTarget) Validate() error {
	if t.Revision < 1 || t.Revision > MaxRevision || !ValidHash(t.ContentHash) {
		return ErrInvalid
	}
	switch t.Kind {
	case "world":
		if !TypedID(t.TargetID, "package") || !ValidDraftETag(t.ETag) {
			return ErrInvalid
		}
	case "character":
		if !TypedID(t.TargetID, "characterasset") || !ValidCharacterETag(t.ETag) {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}

type PublicationUGCBinding struct {
	Target             PublicationUGCTarget `json:"target"`
	Locale             string               `json:"locale"`
	SourceManifestHash string               `json:"sourceManifestHash"`
	AssetManifestHash  string               `json:"assetManifestHash"`
	DependencyHash     string               `json:"dependencyHash"`
	ProjectionHash     string               `json:"projectionHash"`
	ReaderVersion      string               `json:"readerVersion"`
	ReaderHash         string               `json:"readerHash"`
	RouteHash          string               `json:"routeHash"`
	PolicyHash         string               `json:"policyHash"`
	BindingHash        string               `json:"bindingHash"`
}

// PublicationUGCHasher is supplied by an adapter; domain owns no wire dependency.
type PublicationUGCHasher interface{ CanonicalHash([]byte) (string, error) }

func PublicationUGCInstalledReaderHash(hasher PublicationUGCHasher) string {
	if hasher == nil {
		return ""
	}
	h, _ := hasher.CanonicalHash([]byte(`{"protocol":"dreamecho.catalog_preview.v1","characterFields":["displayName","publicDescription","tags"],"worldPolicies":["1","2","3","4","5"],"worldEntry":false}`))
	return h
}
func PublicationUGCInstalledRouteHash(hasher PublicationUGCHasher) string {
	if hasher == nil {
		return ""
	}
	h, _ := hasher.CanonicalHash([]byte(`{"kind":"catalog_preview_only","modelDispatch":false,"providerPurchases":false,"worldEntry":false}`))
	return h
}
func (b PublicationUGCBinding) Hash(hasher PublicationUGCHasher) (string, error) {
	if hasher == nil {
		return "", ErrInvalid
	}
	b.BindingHash = ""
	raw, e := json.Marshal(b)
	if e != nil {
		return "", e
	}
	var fields map[string]any
	if json.Unmarshal(raw, &fields) != nil {
		return "", ErrInvalid
	}
	delete(fields, "bindingHash")
	raw, e = json.Marshal(fields)
	if e != nil {
		return "", e
	}
	return hasher.CanonicalHash(raw)
}
func (b PublicationUGCBinding) Validate(hasher PublicationUGCHasher) error {
	if hasher == nil {
		return ErrInvalid
	}
	if b.Target.Validate() != nil || !locale.MatchString(b.Locale) || b.ReaderVersion != PublicationUGCReaderVersion || b.ReaderHash != PublicationUGCInstalledReaderHash(hasher) || b.RouteHash != PublicationUGCInstalledRouteHash(hasher) {
		return ErrInvalid
	}
	for _, h := range []string{b.SourceManifestHash, b.AssetManifestHash, b.DependencyHash, b.ProjectionHash, b.PolicyHash, b.BindingHash} {
		if !ValidHash(h) {
			return ErrInvalid
		}
	}
	h, e := b.Hash(hasher)
	if e != nil || h != b.BindingHash {
		return ErrInvalid
	}
	return nil
}

var PublicationUGCRequiredChecks = []string{"schema", "public_projection", "source_rights", "asset_rights", "dependency_closure", "reader_compatibility", "route_binding", "behavior_rehearsal"}

type PublicationUGCCheck struct {
	CheckID      string  `json:"checkId"`
	Result       string  `json:"result"`
	EvidenceHash *string `json:"evidenceHash"`
}
type PublicationUGCValidation struct {
	Status      string                `json:"status"`
	ReportID    *string               `json:"reportId"`
	ReportHash  *string               `json:"reportHash"`
	BindingHash string                `json:"bindingHash"`
	Checks      []PublicationUGCCheck `json:"checks"`
	ExecutedAt  *time.Time            `json:"executedAt"`
	ValidUntil  *time.Time            `json:"validUntil"`
}

func PublicationUGCNotRun(binding string) PublicationUGCValidation {
	return PublicationUGCValidation{Status: "NOT_RUN", BindingHash: binding, Checks: []PublicationUGCCheck{}}
}
func (v PublicationUGCValidation) Passed(binding string, now time.Time) bool {
	if v.Status != "PASS" || v.BindingHash != binding || v.ReportID == nil || !TypedID(*v.ReportID, "playtest") || v.ReportHash == nil || !ValidHash(*v.ReportHash) || v.ExecutedAt == nil || v.ExecutedAt.After(now) || v.ValidUntil == nil || !v.ValidUntil.After(now) || len(v.Checks) != len(PublicationUGCRequiredChecks) {
		return false
	}
	seen := map[string]bool{}
	for _, c := range v.Checks {
		if c.Result != "PASS" || c.EvidenceHash == nil || !ValidHash(*c.EvidenceHash) || seen[c.CheckID] {
			return false
		}
		seen[c.CheckID] = true
	}
	for _, id := range PublicationUGCRequiredChecks {
		if !seen[id] {
			return false
		}
	}
	return true
}

type PublicationUGCPolicy struct {
	PolicyHash string
	ReaderHash string
	RouteHash  string
	ValidUntil time.Time
	Enabled    bool
}
type PreparedPublicationUGC struct {
	Binding        PublicationUGCBinding
	DefinitionJSON []byte
	PreviewJSON    []byte
	Policy         PublicationUGCPolicy
}
type PublicationUGCActor struct {
	SessionEpoch, AuthorizationVersion uint64
	SubjectExpiresAt                   time.Time
}
type SubmitPublicationUGCReviewRequest struct {
	SchemaVersion       string               `json:"schemaVersion"`
	Target              PublicationUGCTarget `json:"target"`
	ExpectedBindingHash string               `json:"expectedBindingHash"`
	Visibility          string               `json:"visibility"`
	RightsDeclaration   string               `json:"rightsDeclaration"`
}
type ReviewPublicationUGCRequest struct {
	SchemaVersion       string  `json:"schemaVersion"`
	AuthorPrincipalID   string  `json:"authorPrincipalId"`
	SubmissionID        string  `json:"submissionId"`
	ExpectedRevision    uint64  `json:"expectedRevision"`
	ExpectedBindingHash string  `json:"expectedBindingHash"`
	Decision            string  `json:"decision"`
	ReviewNote          string  `json:"reviewNote"`
	ExpectedReportHash  *string `json:"expectedReportHash"`
}
type PublishPublicationUGCRequest struct {
	SchemaVersion       string `json:"schemaVersion"`
	SubmissionID        string `json:"submissionId"`
	ExpectedRevision    uint64 `json:"expectedRevision"`
	ExpectedBindingHash string `json:"expectedBindingHash"`
	ExpectedReportHash  string `json:"expectedReportHash"`
}
type WithdrawPublicationUGCRequest struct {
	SchemaVersion           string `json:"schemaVersion"`
	PublicationID           string `json:"publicationId"`
	ExpectedPublicationHash string `json:"expectedPublicationHash"`
	Reason                  string `json:"reason"`
}
type PublicationUGCCommand struct {
	OperationID, OperationType, TargetID, IdempotencyKey, RequestFingerprint string
	Actor                                                                    PublicationUGCActor
	RequestJSON                                                              []byte
	SubmissionID, PublicationID, VersionID, ProofID                          string
}
type PublicationUGCOriginalQuery struct {
	OperationType      string `json:"operationType"`
	TargetID           string `json:"targetId"`
	IdempotencyKey     string `json:"idempotencyKey"`
	RequestFingerprint string `json:"requestFingerprint"`
}

func DecodePublicationUGC(raw []byte, out any) error {
	if len(raw) == 0 || len(raw) > PublicationUGCRequestBytes || !utf8.Valid(raw) {
		return ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(out) != nil {
		return ErrInvalid
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return ErrInvalid
	}
	return nil
}
func PublicationUGCFingerprint(kind, target string, raw []byte, hasher PublicationUGCHasher) (string, error) {
	if hasher == nil {
		return "", ErrInvalid
	}
	if !PublicationUGCOperation(kind) || len(target) < 1 || len(target) > 128 {
		return "", ErrInvalid
	}
	v := map[string]any{"kind": kind + ".v1", "targetId": target, "request": json.RawMessage(raw)}
	b, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	return hasher.CanonicalHash(b)
}
func PublicationUGCOperation(kind string) bool {
	return kind == "publication_ugc.submit" || kind == "publication_ugc.review" || kind == "publication_ugc.publish" || kind == "publication_ugc.withdraw"
}
func (q PublicationUGCOriginalQuery) Validate() error {
	if !PublicationUGCOperation(q.OperationType) || len(q.TargetID) < 1 || len(q.TargetID) > 128 || !ValidKey(q.IdempotencyKey) || !ValidHash(q.RequestFingerprint) {
		return ErrInvalid
	}
	return nil
}
