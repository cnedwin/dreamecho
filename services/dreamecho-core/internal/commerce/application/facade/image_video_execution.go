package facade

import (
	"dreamecho.local/core/internal/commerce/domain"
	"encoding/json"
)

// Visual execution remains an existing performance operation with its original
// role, input source, reservation and quota. This predicate grants no execution
// permission; the coordinator must supply current source and control witnesses.
func imageVideoOperationTask(c CreateAuthoringPerformanceCommand, q PerformanceQuoteRecord) bool {
	t := q.Result.Quote.Terms.Task
	var purpose struct {
		Kind string `json:"kind"`
	}
	if json.Unmarshal(t.Purpose, &purpose) != nil || domain.ValidatePerformanceQuoteTask(t, q.Actor.RequiredRole) != nil {
		return false
	}
	switch q.Actor.RequiredRole {
	case "AUTHOR":
		return purpose.Kind == "account_generation" && c.Request.Input.Kind == "author_instruction" && t.Selection.ModeKey == nil && (t.Selection.Capability == "ugc_image" || t.Selection.Capability == "ugc_video")
	case "PLAYER":
		return purpose.Kind == "world_derivative" && c.Request.Input.Kind == "approved_dialogue" && len(c.Request.Input.ReferenceSources) == 0 && t.Selection.ModeKey != nil && (t.Selection.Capability == "story_image" || t.Selection.Capability == "story_video")
	}
	return false
}

func performanceCapabilityUsesMedia(capability string) bool {
	switch capability {
	case "chat_tts", "story_image", "story_video", "ugc_image", "ugc_video":
		return true
	}
	return false
}

// Both alternative definitions are closed and disjoint by their existing
// operation binding/task capability. No caller-provided role selects a schema.
func imageVideoOperationSchemas(name string) []string {
	switch name {
	case "PerformanceAdmissionBodyV1", "PerformanceAdmissionV1", "PerformanceAdmissionWriteResultV1", "PerformanceGeneratedResultReferenceV1", "PerformanceAuthorResultPayloadV1", "PerformanceAuthorResultBodyV1", "PerformanceTerminalBodyV1", "PerformanceTerminalV1", "PerformanceOperationStateBodyV1", "PerformanceOperationStateV1":
		return []string{"ImageVideoAuthor" + name + "V2", "ImageVideoPlayer" + name + "V2"}
	}
	return nil
}
