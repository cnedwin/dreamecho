package httptransport

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"

	core "dreamecho.local/core/internal/operations/application/facade"
)

func TestImageVideoFailurePreservesUnknownOutcome(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"missing", core.ErrImageVideoNotFound, 404, "DREAMECHO_RESOURCE_NOT_FOUND"},
		{"unknown_missing", errors.Join(core.ErrImageVideoUnknown, core.ErrImageVideoNotFound), 503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME"},
		{"unknown_conflict", errors.Join(core.ErrImageVideoUnknown, core.ErrImageVideoConflict), 503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME"},
		{"infrastructure", errors.New("database unavailable"), 503, "DREAMECHO_SERVICE_UNAVAILABLE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			imageVideoFailure(w, tc.err)
			var p struct {
				ErrorCode string         `json:"errorCode"`
				Details   map[string]any `json:"details"`
			}
			if json.Unmarshal(w.Body.Bytes(), &p) != nil || w.Code != tc.status || p.ErrorCode != tc.code || len(p.Details) != 0 {
				t.Fatalf("wrong safe failure classification: %d %s", w.Code, w.Body.String())
			}
		})
	}
}
