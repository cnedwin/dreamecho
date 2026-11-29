package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
)

func newRuntimeMetrics() (*core.RuntimeMetrics, error) {
	var seed [32]byte
	if _, e := rand.Read(seed[:]); e != nil {
		return nil, e
	}
	id := sha256.Sum256(seed[:])
	return core.NewRuntimeMetrics("sha256:"+hex.EncodeToString(id[:]), time.Now())
}
