package domain

import "time"

type CancellationClaim struct {
	Scope                                           Scope
	Identity                                        Identity
	OperationID, IdempotencyKey, RequestFingerprint string
	SessionEpoch                                    uint64
	AdmittedAt                                      time.Time
}
