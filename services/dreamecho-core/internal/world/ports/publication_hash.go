// Package ports defines pure World dependencies.
package ports

// PublicationHasher supplies the established canonical JSON hash algorithm.
type PublicationHasher interface{ CanonicalHash([]byte) (string, error) }
