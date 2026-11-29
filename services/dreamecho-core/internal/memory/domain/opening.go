package domain

import "time"

// InitialOpeningWitness is the exact existing entry acquisition, never an
// instruction to create an acquisition or a newly observed World event.
type InitialOpeningWitness struct {
	AcquisitionID       string `json:"acquisitionId"`
	ObserverCharacterID string `json:"observerCharacterId"`
	Purpose             string `json:"purpose"`
	AcquisitionKind     string `json:"acquisitionKind"`
	ObservationID       string `json:"observationId"`
	EventSequence       uint64 `json:"eventSequence"`
	AcquiredAt          string `json:"acquiredAt"`
}

type InitialOpeningEvidence struct {
	Ingress    PlaytestIngress
	Witnesses  []InitialOpeningWitness
	ValidUntil time.Time
}
