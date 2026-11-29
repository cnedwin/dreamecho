package domain

import "encoding/json"

type ApprovedWorldReleaseCommandV2 struct {
	Actor                                           PublicationUGCActor
	OperationID, IdempotencyKey, RequestFingerprint string
	RequestJSON                                     json.RawMessage
}
