package facade

import "encoding/json"

func imageVideoGenerationBodySchema(raw []byte) string {
	var b struct {
		Kind       string
		Asset      struct{ Kind string }
		Provenance struct{ Kind string }
	}
	if json.Unmarshal(raw, &b) != nil || b.Kind != "media" || b.Asset.Kind != "generated_visual" {
		return ""
	}
	switch b.Provenance.Kind {
	case "author_creator":
		return "ImageVideoAuthorPerformanceAuthorResultPayloadV1V2"
	case "world_committed":
		return "ImageVideoPlayerPerformanceAuthorResultPayloadV1V2"
	}
	return ""
}
