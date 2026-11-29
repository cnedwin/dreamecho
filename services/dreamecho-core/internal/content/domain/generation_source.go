package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrGenerationSourceInvalid     = errors.New("invalid governed generation source")
	ErrGenerationSourceUnavailable = errors.New("governed generation source unavailable")
	ErrGenerationSourceErased      = errors.New("governed generation source erased")
	ErrGenerationSourceConflict    = errors.New("governed generation source changed")
	ErrGenerationSourceNotFound    = errors.New("governed generation source not found")
)

const (
	GenerationInput           = "INPUT"
	GenerationResult          = "RESULT"
	GenerationAvailable       = "AVAILABLE"
	GenerationErased          = "ERASED"
	MaxGenerationInputBytes   = 262144
	MaxGenerationResultBytes  = 1048576
	MaxGenerationParents      = 17
	MaxGenerationDepth        = 64
	MaxGenerationNodes        = 4096
	MaxGenerationEdges        = 65536
	MaxGenerationClosureBytes = 16777216
)

var generationUTC = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`)
var generationLogin = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// This current authority witness is independent of immutable source identity.
// Storage verifies it against the actual assignment/control and database login.
type GenerationWorkerWitness struct {
	OperationID           string `json:"operationId"`
	ServiceLogin          string `json:"serviceLogin"`
	WorkerID              string `json:"workerId"`
	AssignmentID          string `json:"assignmentId"`
	WriterID              string `json:"writerId"`
	Fence                 uint64 `json:"fence"`
	ControlVersion        uint64 `json:"controlVersion"`
	AuthorityGeneration   uint64 `json:"authorityGeneration"`
	AuthorityEvidenceHash string `json:"authorityEvidenceHash"`
}
type GenerationSourceActor struct {
	RequiredRole, InstanceID, BranchID string
	Scope                              Scope
	Purpose                            string
	SessionEpoch, AuthorizationVersion uint64
	SubjectExpiresAt                   string
	Worker                             *GenerationWorkerWitness
}

func (a GenerationSourceActor) Validate() error {
	if a.Scope.Validate() != nil || !utf8.ValidString(a.Scope.Region) {
		return ErrGenerationSourceInvalid
	}
	for _, r := range a.Scope.Region {
		if r < 0x20 || r == 0x7f {
			return ErrGenerationSourceInvalid
		}
	}
	if a.RequiredRole!="" && a.RequiredRole!="AUTHOR" && a.RequiredRole!="PLAYER" { return ErrGenerationSourceInvalid }; if a.RequiredRole=="PLAYER" && (!TypedID(a.InstanceID,"instance")||!TypedID(a.BranchID,"branch")) { return ErrGenerationSourceInvalid }; if a.RequiredRole!="PLAYER" && (a.InstanceID!=""||a.BranchID!="") { return ErrGenerationSourceInvalid }
	switch a.Purpose {
	case "input_intake", "author_result_read", "erase":
		if a.Worker != nil || a.SessionEpoch > MaxRevision || a.AuthorizationVersion < 1 || a.AuthorizationVersion > MaxRevision || !generationUTC.MatchString(a.SubjectExpiresAt) {
			return ErrGenerationSourceInvalid
		}
		at, err := time.Parse(time.RFC3339Nano, a.SubjectExpiresAt)
		if err != nil || at.IsZero() || at.Year() < 1 || at.Year() > 9999 {
			return ErrGenerationSourceInvalid
		}
	case "result_prepare", "worker_input", "worker_result", "worker_reference":
		w := a.Worker
		if w == nil || a.SessionEpoch != 0 || a.AuthorizationVersion != 0 || a.SubjectExpiresAt != "" || !TypedID(w.OperationID, "perfop") || !generationLogin.MatchString(w.ServiceLogin) || !TypedID(w.WorkerID, "worker") || !TypedID(w.AssignmentID, "assignment") || !TypedID(w.WriterID, "writer") || w.Fence < 1 || w.Fence > MaxRevision || w.ControlVersion < 1 || w.ControlVersion > MaxRevision || w.AuthorityGeneration < 1 || w.AuthorityGeneration > MaxRevision || !ValidHash(w.AuthorityEvidenceHash) {
			return ErrGenerationSourceInvalid
		}
	default:
		return ErrGenerationSourceInvalid
	}
	return nil
}

type GenerationSourceReference struct {
	OwnerScopeHash string `json:"ownerScopeHash"`
	SourceID       string `json:"sourceId"`
	SourceRevision uint64 `json:"sourceRevision"`
	ContentHash    string `json:"contentHash"`
}

func (r GenerationSourceReference) Validate() error {
	if !ValidHash(r.OwnerScopeHash) || !TypedID(r.SourceID, "gensource") || r.SourceRevision < 1 || r.SourceRevision > MaxRevision || !ValidHash(r.ContentHash) {
		return ErrGenerationSourceInvalid
	}
	return nil
}

// Private resolved saved-world dependencies include the real draft ID. No
// SourceRef or context with a fabricated world/branch is used for account work.
type GenerationDependencyReference struct {
	Kind             string                     `json:"kind"`
	WorldSource json.RawMessage `json:"worldSource,omitempty"`
	Source           *GenerationSourceReference `json:"source,omitempty"`
	CharacterAssetID string                     `json:"characterAssetId,omitempty"`
	PackageID        string                     `json:"packageId,omitempty"`
	DraftID          string                     `json:"draftId,omitempty"`
	Revision         uint64                     `json:"revision,omitempty"`
	ContentHash      string                     `json:"contentHash,omitempty"`
}

func ValidateGenerationDependencies(values []GenerationDependencyReference) error {
	if values == nil || len(values) > MaxGenerationParents {
		return ErrGenerationSourceInvalid
	}
	seen := map[string]bool{}
	for _, v := range values {
		var key string
		switch v.Kind {
		case "world_delivery":
			d,e:=DecodePlayerMediaWorldDependency(v.WorldSource);if e!=nil||v.Source!=nil||v.CharacterAssetID!=""||v.PackageID!=""||v.DraftID!=""||v.Revision!=0||v.ContentHash!="" { return ErrGenerationSourceInvalid }; key=fmt.Sprintf("d:%s:%s:%s:%d:%s",d.InstanceID,d.BranchID,d.Source.SourceID,d.Source.SourceRevision,d.Source.ContentHash)
		case "generation_source":
			if v.Source == nil || v.Source.Validate() != nil || v.CharacterAssetID != "" || v.PackageID != "" || v.DraftID != "" || v.Revision != 0 || v.ContentHash != "" {
				return ErrGenerationSourceInvalid
			}
			key = fmt.Sprintf("g:%s:%s:%d:%s", v.Source.OwnerScopeHash, v.Source.SourceID, v.Source.SourceRevision, v.Source.ContentHash)
		case "character_revision":
			if v.Source != nil || !TypedID(v.CharacterAssetID, "characterasset") || v.PackageID != "" || v.DraftID != "" || v.Revision < 1 || v.Revision > MaxRevision || !ValidHash(v.ContentHash) {
				return ErrGenerationSourceInvalid
			}
			key = fmt.Sprintf("c:%s:%d:%s", v.CharacterAssetID, v.Revision, v.ContentHash)
		case "world_draft_revision":
			if v.Source != nil || v.CharacterAssetID != "" || !TypedID(v.PackageID, "package") || !TypedID(v.DraftID, "draft") || v.Revision < 1 || v.Revision > MaxRevision || !ValidHash(v.ContentHash) {
				return ErrGenerationSourceInvalid
			}
			key = fmt.Sprintf("w:%s:%s:%d:%s", v.PackageID, v.DraftID, v.Revision, v.ContentHash)
		default:
			return ErrGenerationSourceInvalid
		}
		if v.Kind!="world_delivery" && len(v.WorldSource)>0 { return ErrGenerationSourceInvalid }
		if seen[key] || strings.ContainsAny(key, "\r\n\x00") {
			return ErrGenerationSourceInvalid
		}
		seen[key] = true
	}
	return nil
}

type GenerationGovernance struct {
	OwnerScopeHash string
	Revision       uint64
	EvaluatedAt    time.Time
}
type GenerationSourceMetadata struct {
	Reference              GenerationSourceReference `json:"reference"`
	OperationID            string                    `json:"operationId"`
	Kind                   string                    `json:"kind"`
	CanonicalBytes         uint64                    `json:"canonicalBytes"`
	BodyState              string                    `json:"bodyState"`
	SourceEpoch            uint64                    `json:"sourceEpoch"`
	OwnerGovernanceEpoch   uint64                    `json:"ownerGovernanceEpoch"`
	DependencyManifestHash string                    `json:"dependencyManifestHash"`
	CreatedAt              time.Time                 `json:"createdAt"`
	ErasedAt               *time.Time                `json:"erasedAt"`
}
type GenerationSourceRecord struct {
	Metadata               GenerationSourceMetadata
	CanonicalBody          []byte
	Dependencies           []GenerationDependencyReference
	ResolvedState          string
	CurrentGovernanceEpoch uint64
	CanonicalClosureJSON   []byte `json:"-"`
	DAGHash                string
	CertificateHash        string
}
type GenerationSourceWrite struct {
	SourceID, OperationID, Kind string
	CanonicalBody               []byte
	ContentHash                 string
	CanonicalBytes              uint64
	Dependencies                []GenerationDependencyReference
	DependencyManifestHash      string
	ExpectedGovernanceEpoch     uint64
}
type GenerationSourceErase struct {
	Reference               GenerationSourceReference
	ErasureID               string
	ExpectedGovernanceEpoch uint64
}
type GenerationGovernanceLock string

const (
	GenerationReadLock  GenerationGovernanceLock = "SHARED"
	GenerationWriteLock GenerationGovernanceLock = "EXCLUSIVE"
)
