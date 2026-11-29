package domain

// These commands are internal caller-UOW inputs, not canonical wire DTOs or
// trusted booleans. Only a new durable INSERT followed by known COMMIT can grant
// the facade's private in-memory permit.
type AuthorRuntimeDeployment struct {
	ProviderIdentity        string
	MaxOutputTokens         uint64
	SupplierCurrency        string
	SupplierUpperBoundMinor uint64
}
type AuthorRuntimeConsumption struct {
	Scope                Scope
	CanonicalRequestJSON []byte
	ClaimID              string
	LeaseEpoch           uint64
}
type AuthorRuntimeObservationCommand struct {
	Scope                    Scope
	OperationID              string
	Outcome                  string
	CanonicalObservationJSON []byte
}
