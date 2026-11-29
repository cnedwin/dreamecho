// Package actorprivatehash supplies the established RFC8785 hash implementation.
package actorprivatehash

import "dreamecho.local/core/platform/wire"

type Hasher struct{}

func (Hasher) CanonicalHash(raw []byte) (string, error) { return wire.CanonicalHash(raw) }
