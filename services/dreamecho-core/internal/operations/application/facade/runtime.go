package facade

import "encoding/json"

// RuntimeExecution contains candidates and transport evidence only. It is never
// a client presentation or evidence that the original business turn committed.
type RuntimeExecution struct {
	Status                   string
	PrivatePersonaResults    []json.RawMessage
	Proposals                []json.RawMessage
	TextObservations         []RuntimeTextObservation
	AttemptedProviderCallIDs []string
	FixtureOnly              bool
	Outcome                  DispatchOutcome
}
