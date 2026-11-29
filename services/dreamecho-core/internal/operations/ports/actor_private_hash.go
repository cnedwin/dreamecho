package ports

// ActorPrivateHasher computes the existing RFC8785 hash for original JSON bytes.
type ActorPrivateHasher interface {
	CanonicalHash([]byte) (string, error)
}
