package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrInvalid = errors.New("invalid community protocol")
var ErrUnavailable = errors.New("community unavailable")
var ErrConflict = errors.New("community original/CAS conflict")
var ErrNotFound = errors.New("community resource unavailable")
var ErrUnknown = errors.New("community original-only unknown outcome")
var idPattern = regexp.MustCompile(`^de_[a-z_]+_[0-9a-hjkmnp-tv-z]{26}$`)
var hashPattern = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
var keyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

func ValidID(s, kind string) bool {
	return strings.HasPrefix(s, "de_"+kind+"_") && len(s) == len("de_"+kind+"_")+26 && idPattern.MatchString(s)
}
func ValidHash(s string) bool { return hashPattern.MatchString(s) }
func ValidKey(s string) bool  { return keyPattern.MatchString(s) }
func Hash(raw []byte) string  { v := sha256.Sum256(raw); return "sha256:" + hex.EncodeToString(v[:]) }

type Actor struct {
	TenantID, PrincipalID, Region, Role string
	SessionEpoch, AuthorizationVersion  uint64
	SubjectUntil                        time.Time
}

func (a Actor) Valid() bool {
	return ValidID(a.TenantID, "tenant") && ValidID(a.PrincipalID, "principal") && len(a.Region) > 0 && len(a.Region) <= 64 && (a.Role == "PLAYER" || a.Role == "OPERATOR") && a.SessionEpoch > 0 && a.AuthorizationVersion > 0 && !a.SubjectUntil.IsZero()
}

type Body struct {
	Text        string `json:"text"`
	DisplayName string `json:"displayName"`
}

func (b Body) Valid(kind string) bool {
	if !utf8.ValidString(b.Text) || !utf8.ValidString(b.DisplayName) || len(b.Text) > 8192 || len([]rune(b.Text)) > 4000 || strings.TrimSpace(b.Text) == "" || strings.ContainsAny(b.Text, "\x00\x7f") || len(b.DisplayName) > 240 || len([]rune(b.DisplayName)) > 80 || strings.ContainsAny(b.DisplayName, "\r\n\t\x00\x7f") {
		return false
	}
	return kind == "profile" && strings.TrimSpace(b.DisplayName) != "" || kind != "profile" && b.DisplayName == ""
}

type Command struct {
	ReportID          *string `json:"reportId"`
	SchemaVersion     string  `json:"schemaVersion"`
	Action            string  `json:"action"`
	ItemID            *string `json:"itemId"`
	ParentID          *string `json:"parentId"`
	Kind              *string `json:"kind"`
	ExpectedRevision  *uint64 `json:"expectedRevision"`
	ExpectedHash      *string `json:"expectedHash"`
	Body              *Body   `json:"body"`
	TargetPrincipalID *string `json:"targetPrincipalId"`
	Desired           *bool   `json:"desired"`
	Reason            *string `json:"reason"`
	Decision          *string `json:"decision"`
}

func (c Command) Valid(role string) bool {
	if c.SchemaVersion != "1" {
		return false
	}
	item := c.ItemID != nil && ValidID(*c.ItemID, "community")
	cas := c.ExpectedRevision != nil && *c.ExpectedRevision > 0 && *c.ExpectedRevision <= 9007199254740991 && c.ExpectedHash != nil && ValidHash(*c.ExpectedHash)
	target := c.TargetPrincipalID != nil && ValidID(*c.TargetPrincipalID, "principal")
	if role == "OPERATOR" {
		if c.Action == "resolve_report" {
			return c.ReportID != nil && ValidID(*c.ReportID, "communityreport") && c.Decision != nil && (*c.Decision == "dismiss" || *c.Decision == "action_taken") && c.Reason != nil && ValidReason(*c.Reason) && c.ItemID == nil && c.ParentID == nil && c.Kind == nil && c.ExpectedRevision == nil && c.ExpectedHash == nil && c.Body == nil && c.TargetPrincipalID == nil && c.Desired == nil
		}
		if c.ReportID != nil {
			return false
		}

		return c.Action == "moderate" && item && cas && c.Decision != nil && (*c.Decision == "approve" || *c.Decision == "reject" || *c.Decision == "remove") && c.Reason != nil && ValidReason(*c.Reason) && c.ParentID == nil && c.Kind == nil && c.Body == nil && c.TargetPrincipalID == nil && c.Desired == nil
	}
	if role != "PLAYER" || c.Decision != nil || c.ReportID != nil {
		return false
	}
	switch c.Action {
	case "create":
		return c.ItemID == nil && c.Kind != nil && (*c.Kind == "profile" || *c.Kind == "post" || *c.Kind == "reply") && c.Body != nil && c.Body.Valid(*c.Kind) && ((*c.Kind == "reply" && c.ParentID != nil && ValidID(*c.ParentID, "community")) || *c.Kind != "reply" && c.ParentID == nil) && c.ExpectedHash == nil && c.ExpectedRevision == nil && c.TargetPrincipalID == nil && c.Desired == nil && c.Reason == nil
	case "edit":
		return item && cas && c.Body != nil && c.Kind != nil && (*c.Kind == "profile" || *c.Kind == "post" || *c.Kind == "reply") && c.Body.Valid(*c.Kind) && c.ParentID == nil && c.TargetPrincipalID == nil && c.Desired == nil && c.Reason == nil
	case "submit", "delete":
		return item && cas && c.Body == nil && c.ParentID == nil && c.Kind == nil && c.TargetPrincipalID == nil && c.Desired == nil && c.Reason == nil
	case "like":
		return item && c.Desired != nil && c.ExpectedHash == nil && c.ExpectedRevision == nil && c.Body == nil && c.ParentID == nil && c.Kind == nil && c.TargetPrincipalID == nil && c.Reason == nil
	case "follow", "block":
		return target && c.Desired != nil && c.ItemID == nil && c.ExpectedHash == nil && c.ExpectedRevision == nil && c.Body == nil && c.ParentID == nil && c.Kind == nil && c.Reason == nil
	case "report":
		return item && cas && c.Reason != nil && ValidReason(*c.Reason) && c.Desired == nil && c.Body == nil && c.ParentID == nil && c.Kind == nil && c.TargetPrincipalID == nil
	case "erase_account":
		return c.ItemID == nil && c.ParentID == nil && c.Kind == nil && c.ExpectedHash == nil && c.ExpectedRevision == nil && c.Body == nil && c.TargetPrincipalID == nil && c.Desired == nil && c.Reason == nil
	}
	return false
}
func ValidReason(s string) bool {
	return s == "spam" || s == "harassment" || s == "unsafe_content" || s == "privacy" || s == "other"
}

type Query struct {
	SchemaVersion     string  `json:"schemaVersion"`
	View              string  `json:"view"`
	ItemID            *string `json:"itemId"`
	TargetPrincipalID *string `json:"targetPrincipalId"`
	ParentID          *string `json:"parentId"`
	Filter            string  `json:"filter"`
	Cursor            *string `json:"cursor"`
	Limit             uint64  `json:"limit"`
}

func (q Query) Valid(role string) bool {
	if q.SchemaVersion != "1" || q.Limit < 1 || q.Limit > 64 || q.Filter != "all" && q.Filter != "following" || q.Cursor != nil && (len(*q.Cursor) > 4096 || len(*q.Cursor) < 16) {
		return false
	}
	if role == "OPERATOR" {
		return (q.View == "moderation_pending" || q.View == "moderation_reports" || q.View == "moderation_detail") && (q.View != "moderation_reports" || q.Cursor == nil) && q.TargetPrincipalID == nil && q.ParentID == nil && q.Filter == "all" && ((q.View == "moderation_detail" && q.ItemID != nil && ValidID(*q.ItemID, "community") && q.Cursor == nil) || (q.View != "moderation_detail" && q.ItemID == nil))
	}
	if role != "PLAYER" {
		return false
	}
	switch q.View {
	case "feed":
		return q.ItemID == nil && q.TargetPrincipalID == nil && (q.ParentID == nil || ValidID(*q.ParentID, "community"))
	case "own":
		return q.ItemID == nil && q.TargetPrincipalID == nil && q.ParentID == nil && q.Filter == "all"
	case "detail":
		return q.ItemID != nil && ValidID(*q.ItemID, "community") && q.TargetPrincipalID == nil && q.ParentID == nil && q.Cursor == nil && q.Filter == "all"
	case "profile":
		return q.TargetPrincipalID != nil && ValidID(*q.TargetPrincipalID, "principal") && q.ItemID == nil && q.ParentID == nil && q.Cursor == nil && q.Filter == "all"
	}
	return false
}

type Source struct {
	Kind              string `json:"kind"`
	SourceID          string `json:"sourceId"`
	OwnerPrivacyEpoch uint64 `json:"ownerPrivacyEpoch"`
	Revision          uint64 `json:"revision"`
	ContentHash       string `json:"contentHash"`
}
type Count struct {
	Value     uint64 `json:"value"`
	Truncated bool   `json:"truncated"`
}
type Counts struct {
	Likes     Count `json:"likes"`
	Replies   Count `json:"replies"`
	Followers Count `json:"followers"`
}
type Item struct {
	ItemID           string    `json:"itemId"`
	OwnerPrincipalID string    `json:"ownerPrincipalId"`
	Kind             string    `json:"kind"`
	ParentID         *string   `json:"parentId"`
	Depth            uint64    `json:"depth"`
	Revision         uint64    `json:"revision"`
	BodyHash         string    `json:"bodyHash"`
	Status           string    `json:"status"`
	PubliclyVisible  bool      `json:"publiclyVisible"`
	Body             Body      `json:"body"`
	Source           Source    `json:"source"`
	Counts           Counts    `json:"counts"`
	ViewerLiked      bool      `json:"viewerLiked"`
	ViewerFollows    bool      `json:"viewerFollows"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}
type Receipt struct {
	SchemaVersion      string    `json:"schemaVersion"`
	OperationID        string    `json:"operationId"`
	OriginalKey        string    `json:"originalKey"`
	RequestFingerprint string    `json:"requestFingerprint"`
	Action             string    `json:"action"`
	ItemID             *string   `json:"itemId"`
	Revision           *uint64   `json:"revision"`
	BodyHash           *string   `json:"bodyHash"`
	Erasure            *string   `json:"erasure"`
	CommittedAt        time.Time `json:"committedAt"`
}
type Report struct {
	Revision            uint64    `json:"revision"`
	BodyHash            string    `json:"bodyHash"`
	Status              string    `json:"status"`
	ReportID            string    `json:"reportId"`
	ItemID              string    `json:"itemId"`
	ReporterPrincipalID string    `json:"reporterPrincipalId"`
	Reason              string    `json:"reason"`
	CreatedAt           time.Time `json:"createdAt"`
}
type Lease struct {
	SchemaVersion        string    `json:"schemaVersion"`
	TenantID             string    `json:"tenantId"`
	ViewerPrincipalID    string    `json:"viewerPrincipalId"`
	Region               string    `json:"region"`
	Role                 string    `json:"role"`
	SessionEpoch         uint64    `json:"sessionEpoch"`
	AuthorizationVersion uint64    `json:"authorizationVersion"`
	PrivacyEpoch         uint64    `json:"privacyEpoch"`
	VisibilityRevision   uint64    `json:"visibilityRevision"`
	IssuedAt             time.Time `json:"issuedAt"`
	ExpiresAt            time.Time `json:"expiresAt"`
	MaxAgeMs             uint64    `json:"maxAgeMs"`
}
type Relation struct {
	Kind              string `json:"kind"`
	TargetPrincipalID string `json:"targetPrincipalId"`
}
type Result struct {
	Relations     []Relation `json:"relations"`
	SchemaVersion string     `json:"schemaVersion"`
	Kind          string     `json:"kind"`
	Items         []Item     `json:"items"`
	Reports       []Report   `json:"reports"`
	Command       *Receipt   `json:"command"`
	NextCursor    *string    `json:"nextCursor"`
	Lease         Lease      `json:"lease"`
}
type Position struct {
	Watermark          uint64    `json:"watermark"`
	LastOrdinal        uint64    `json:"lastOrdinal"`
	VisibilityRevision uint64    `json:"visibilityRevision"`
	PrivacyEpoch       uint64    `json:"privacyEpoch"`
	ExpiresAt          time.Time `json:"expiresAt"`
}
type ReadPage struct {
	Result Result
	Next   *Position
}
