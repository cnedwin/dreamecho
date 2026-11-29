package domain

// Private infrastructure metadata, independent of AUTHOR deployment DTOs.
// Construction is not a worker claim or a persistent physical send grant.
type PlayerTextRuntimeAuthorization struct {
	Reference                                                                     PlayerTextWorldAuthorization
	PhysicalBindingHash, ProviderIdentity, ProviderProfileKey, ProviderModelKey   string
	ExecutionLogin, WorkerServiceLogin, WorkerID, WriterID, AuthorityIdentityHash string
	MaxOutputTokens, SupplierUpperBoundMinor, LocalProcessingReserveMs            uint64
	SupplierCurrency                                                              string
}

// ContextPackJSON is transient statement evidence. The adapter persists only
// hashes and closed binding metadata, never another copy of governed context.
type PlayerTextDispatchRecord struct {
	BindingJSON, ContextPackJSON, ExecutionManifestJSON []byte
	ContextID, ContextHash, ManifestHash                string
}

type PlayerTextObservationRecord struct {
	Identity      Identity
	DispatchID    string
	CanonicalJSON []byte
}
