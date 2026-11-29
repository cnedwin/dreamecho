package domain

import "time"

type TerminalMetadata struct {
	Identity                                                                                          Identity
	Kind, ReceiptID, AbortDecisionID, PlanID, DeliveryID, ResultSourceID, EventID, SourceManifestHash string
	OccurredAt                                                                                        time.Time
}
