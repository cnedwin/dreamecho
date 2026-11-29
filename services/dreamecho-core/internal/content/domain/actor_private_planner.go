package domain

import "encoding/json"

type ActorPrivateConfigurationCommand struct {
	Actor                                           PublicationUGCActor
	OperationID, IdempotencyKey, RequestFingerprint string
	RequestJSON                                     json.RawMessage
}
