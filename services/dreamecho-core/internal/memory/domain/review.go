package domain

import (
	"encoding/json"
	"time"
)

type RecordPageQuery struct {
	ObserverID, Cursor string
	Limit              int
	// Empty layer retains the historical mixed-layer review path.
	Layer string
	// Internal complete profile reads refuse every scan/byte/source boundary.
	RequireComplete bool
}
type RecordPage struct {
	Records             []json.RawMessage
	NextCursor          string
	GovernanceRevision  GovernanceRevision
	IssuedAt, ExpiresAt time.Time
}
