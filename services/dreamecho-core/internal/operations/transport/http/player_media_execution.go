package httptransport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	asset "dreamecho.local/core/internal/asset/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
)

const PlayerMediaExecutionPrefix = "/api/dreamecho/v1/player-media/"

type PlayerMediaExecutionHandler struct {
	service    *core.PlayerMediaExecutionService
	authorizer Authorizer
	validator  *wire.Validator
}

func NewPlayerMediaExecutionHandler(service *core.PlayerMediaExecutionService, authorizer Authorizer, schema []byte) (*PlayerMediaExecutionHandler, error) {
	v, e := wire.NewValidator(schema)
	if e != nil || authorizer == nil {
		return nil, core.ErrPlayerMediaInvalid
	}
	return &PlayerMediaExecutionHandler{service: service, authorizer: authorizer, validator: v}, nil
}
func playerMediaFailure(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, identity.ErrUnauthorized):
		mediaProblem(w, 401, "unauthorized")
	case errors.Is(e, identity.ErrForbidden):
		mediaProblem(w, 403, "forbidden")
	case errors.Is(e, core.ErrPlayerMediaInvalid):
		mediaProblem(w, 400, "invalid_request")
	case errors.Is(e, core.ErrPlayerMediaConflict):
		mediaProblem(w, 409, "conflict")
	case errors.Is(e, core.ErrPlayerMediaUnknown):
		mediaProblem(w, 503, "inspect_original")
	default:
		mediaProblem(w, 503, "unavailable")
	}
}
func (h *PlayerMediaExecutionHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-DreamEcho-Request-Id", newRequestID())
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Vary", "Authorization")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if h == nil || h.service == nil {
		mediaProblem(w, 503, "disabled")
		return
	}
	if !strings.HasPrefix(r.URL.Path, PlayerMediaExecutionPrefix) || r.URL.RawPath != "" || r.URL.RawQuery != "" {
		mediaProblem(w, 400, "invalid_request")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, PlayerMediaExecutionPrefix)
	role := "PLAYER"
	if path == "voice-grants" {
		role = "OPERATOR"
	}
	sub, e := authenticateHTTPBearer(h.authorizer, r, role)
	if e != nil {
		playerMediaFailure(w, e)
		return
	}
	if path == "status" && r.Method == http.MethodGet {
		mediaJSON(w, 200, map[string]any{"enabled": true})
		return
	}
	if r.Method != http.MethodPost {
		mediaProblem(w, 405, "invalid_request")
		return
	}
	validate := func(name string, value any) bool {
		b, _ := json.Marshal(value)
		return h.validator.Validate("#/$defs/"+name, b) == nil
	}
	if (path == "quotes" || path == "operations") && len(r.Header.Values("Idempotency-Key")) != 1 {
		mediaProblem(w, 400, "invalid_request")
		return
	}
	switch path {
	case "voice-grants":
		var q core.PlayerMediaVoiceReview
		if mediaDecodeContract(r, 16384, &q, h.validator, "PlayerMediaVoiceReviewRequestV1") != nil || !validate("PlayerMediaVoiceReviewRequestV1", q) {
			mediaProblem(w, 400, "invalid_request")
			return
		}
		if e := h.service.ReviewVoice(r.Context(), sub, q); e != nil {
			playerMediaFailure(w, e)
			return
		}
		mediaJSON(w, 201, map[string]any{"voiceGrantId": q.VoiceGrantID})
	case "voices", "source-originals":
		var q core.PlayerMediaSelector
		if mediaDecodeContract(r, 16384, &q, h.validator, "PlayerMediaSourceSelectorV1") != nil || !validate("PlayerMediaSourceSelectorV1", q) {
			mediaProblem(w, 400, "invalid_request")
			return
		}
		if path == "voices" {
			out, e := h.service.Voices(r.Context(), sub, q)
			if e != nil {
				playerMediaFailure(w, e)
				return
			}
			mediaJSON(w, 200, map[string]any{"voices": out})
		} else {
			out, e := h.service.InspectSource(r.Context(), sub, q)
			if e != nil {
				playerMediaFailure(w, e)
				return
			}
			mediaJSON(w, 200, out)
		}
	case "quotes":
		var q core.PlayerMediaQuoteRequest
		if mediaDecodeContract(r, 16384, &q, h.validator, "PlayerMediaQuoteRequestV1") != nil || !validate("PlayerMediaQuoteRequestV1", q) {
			mediaProblem(w, 400, "invalid_request")
			return
		}
		raw, e := h.service.Quote(r.Context(), sub, q, r.Header.Get("Idempotency-Key"))
		if e != nil {
			playerMediaFailure(w, e)
			return
		}
		mediaJSON(w, 201, json.RawMessage(raw))
	case "operations":
		var q core.PlayerMediaCreateRequest
		if mediaDecodeContract(r, 16384, &q, h.validator, "PlayerMediaCreateRequestV1") != nil || !validate("PlayerMediaCreateRequestV1", q) {
			mediaProblem(w, 400, "invalid_request")
			return
		}
		out, e := h.service.Create(r.Context(), sub, q, r.Header.Get("Idempotency-Key"))
		if e != nil {
			playerMediaFailure(w, e)
			return
		}
		mediaJSON(w, 202, out)
	case "originals":
		var q struct {
			RunID    string                        `json:"runId"`
			Original core.PlayerMediaOriginalQuery `json:"original"`
		}
		if mediaDecodeContract(r, 8192, &q, h.validator, "PlayerMediaOriginalReadRequestV1") != nil || !validate("PlayerMediaOriginalReadRequestV1", q) {
			mediaProblem(w, 400, "invalid_request")
			return
		}
		out, e := h.service.InspectRunOriginal(r.Context(), sub, q.RunID, q.Original)
		if e != nil {
			playerMediaFailure(w, e)
			return
		}
		mediaJSON(w, 200, out)
	default:
		mediaProblem(w, 404, "unavailable")
	}
}

// An ephemeral lease projection may include an independently committed sidecar.
// The original stored PresentationPlan/turn and its delivery hash never change.
type PlayerMediaPresentationAuthority struct {
	Base      asset.PresentationAuthority
	Execution *core.PlayerMediaExecutionService
}

func (a PlayerMediaPresentationAuthority) AuthorizePresentation(ctx context.Context, sub identity.Subject, q asset.LeaseRequest) (asset.AuthorizedPlan, error) {
	if a.Base == nil {
		return asset.AuthorizedPlan{}, asset.ErrUnavailable
	}
	original, e := a.Base.AuthorizePresentation(ctx, sub, q)
	if e != nil || a.Execution == nil {
		return original, e
	}
	var plan map[string]json.RawMessage
	if json.Unmarshal(original.JSON, &plan) != nil {
		return original, asset.ErrUnavailable
	}
	var manifest struct {
		ManifestVersion string            `json:"manifestVersion"`
		Assets          []asset.Reference `json:"assets"`
	}
	if json.Unmarshal(plan["assetManifest"], &manifest) != nil {
		return original, asset.ErrUnavailable
	}
	for _, v := range manifest.Assets {
		if v.AssetID == q.AssetID && v.AssetVersion == q.AssetVersion {
			return original, nil
		}
	}
	view, e := a.Execution.SidecarForAsset(ctx, sub, q.RunID, q.PlanID, q.AssetID, q.AssetVersion)
	if e != nil {
		return original, asset.ErrRevoked
	}
	var ref asset.Reference
	if json.Unmarshal(view.Sidecar.Asset, &ref) != nil {
		return original, asset.ErrRevoked
	}
	var cues []json.RawMessage
	if json.Unmarshal(plan["orderedCues"], &cues) != nil {
		return original, asset.ErrRevoked
	}
	sequence := uint64(0)
	for _, raw := range cues {
		var c struct {
			Sequence uint64 `json:"sequence"`
		}
		if json.Unmarshal(raw, &c) != nil {
			return original, asset.ErrRevoked
		}
		if c.Sequence >= sequence {
			sequence = c.Sequence + 1
		}
	}
	voice, _ := json.Marshal(map[string]any{"cueId": "de_cue_" + strings.TrimPrefix(view.Sidecar.OperationID, "de_perfop_"), "sequence": sequence, "startOffsetMs": 0, "durationMs": view.Sidecar.DurationMs, "type": "voice", "characterId": view.Sidecar.Source.SpeakerCharacterID, "asset": ref, "segmentStartMs": 0, "segmentEndMs": view.Sidecar.DurationMs, "subtitleCueId": view.Sidecar.Source.DialogueCueID, "availability": "ready", "fallback": "text_only"})
	cues = append(cues, voice)
	manifest.Assets = append(manifest.Assets, ref)
	plan["assetManifest"], _ = json.Marshal(manifest)
	plan["orderedCues"], _ = json.Marshal(cues)
	original.JSON, e = json.Marshal(plan)
	if view.ExpiresAt.Before(original.ExpiresAt) {
		original.ExpiresAt = view.ExpiresAt
	}
	return original, e
}
