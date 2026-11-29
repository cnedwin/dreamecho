//go:build !windows

package videoprobe

import (
	"context"
	"dreamecho.local/core/internal/asset/domain"
)

// A platform without the implemented hard process containment is explicitly
// unsupported. Merely finding ffprobe on PATH never enables video acceptance.
func platformVideoProbeSupported() bool { return false }
func runBoundedVideoProbe(context.Context, string, []string, []byte) ([]byte, error) {
	return nil, domain.ErrGeneratedVideoProbeRequired
}
