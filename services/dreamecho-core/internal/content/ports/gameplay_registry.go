package ports

// Trusted Content composition exposes installed deterministic component data.
// This read port has no script, URL, grant, plugin-install or World-write method.
type GameplayRegistryReader interface {
	ReadGameplayComponentCatalog() ([]byte, error)
}
