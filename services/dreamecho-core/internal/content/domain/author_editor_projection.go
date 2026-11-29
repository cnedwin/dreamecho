package domain

// Projection permissions are deliberately separate from erasure ancestry. A
// worker can request only the one saved baseline of its actual admitted INPUT.
type AuthorEditorProjectionRequest struct {
	OwnInput         *GenerationSourceReference `json:"ownInput"`
	EditorKind       string                     `json:"editorKind"`
	CharacterAssetID string                     `json:"characterAssetId"`
	PackageID        string                     `json:"packageId"`
	Revision         uint64                     `json:"revision"`
	ContentHash      string                     `json:"contentHash"`
	ProjectionKind   string                     `json:"projectionKind"`
}
type AuthorEditorProjection struct {
	Source                 GenerationDependencyReference
	ProjectionKind         string
	CanonicalFieldsJSON    []byte
	CurrentGovernanceEpoch uint64
	CertificateHash        string
}

func (q AuthorEditorProjectionRequest) Validate(a GenerationSourceActor) error {
	if a.Validate() != nil || q.Revision < 1 || q.Revision > MaxRevision || !ValidHash(q.ContentHash) {
		return ErrGenerationSourceInvalid
	}
	switch a.Purpose {
	case "input_intake":
		if q.OwnInput != nil {
			return ErrGenerationSourceInvalid
		}
	case "worker_input":
		if q.OwnInput == nil || q.OwnInput.Validate() != nil {
			return ErrGenerationSourceInvalid
		}
	default:
		return ErrGenerationSourceInvalid
	}
	switch q.EditorKind {
	case "character_asset":
		if !TypedID(q.CharacterAssetID, "characterasset") || q.PackageID != "" || q.ProjectionKind != "character_public_v1" {
			return ErrGenerationSourceInvalid
		}
	case "world_draft":
		if !TypedID(q.PackageID, "package") || q.CharacterAssetID != "" || q.ProjectionKind != "world_synopsis_v1" {
			return ErrGenerationSourceInvalid
		}
	default:
		return ErrGenerationSourceInvalid
	}
	return nil
}
