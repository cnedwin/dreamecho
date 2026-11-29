package domain

// Recovery pages contain original locators, never bodies or send permissions.
// The seek key is a query position in ordinal ID order, not an authority token.
type ImageVideoOriginalRecoveryQuery struct {
	SchemaVersion     string  `json:"schemaVersion"`
	PageSize          uint32  `json:"pageSize"`
	BeforeOperationID *string `json:"beforeOperationId"`
}

type ImageVideoOriginalRecoveryPage struct {
	SchemaVersion         string              `json:"schemaVersion"`
	Originals             []ImageVideoReceipt `json:"originals"`
	NextBeforeOperationID *string             `json:"nextBeforeOperationId"`
}

func ValidateImageVideoOriginalRecoveryQuery(q ImageVideoOriginalRecoveryQuery) error {
	if q.SchemaVersion != "2" || q.PageSize < 1 || q.PageSize > 20 || q.BeforeOperationID != nil && !ValidPerformancePolicyID(*q.BeforeOperationID, "perfop") {
		return ErrImageVideoInvalid
	}
	return nil
}
