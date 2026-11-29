package domain

import "regexp"

type ProviderBillingCapabilitySource struct {
	Kind                   string `json:"kind"`
	RequiredRole           string `json:"requiredRole"`
	TaskID                 string `json:"taskId,omitempty"`
	DispatchID             string `json:"dispatchId"`
	Action                 string `json:"action"`
	InstanceID             string `json:"instanceId,omitempty"`
	BranchID               string `json:"branchId,omitempty"`
	SourceRunID            string `json:"sourceRunId,omitempty"`
	OriginalProviderCallID string `json:"originalProviderCallId,omitempty"`
	ProviderJobID          string `json:"providerJobId,omitempty"`
	Stage                  string `json:"stage,omitempty"`
	ActorCharacterID       string `json:"actorCharacterId,omitempty"`
}

func validCapabilityBillingCall(c ProviderBillingCall) bool {
	s := c.CapabilityExecution
	if c.Origin != "capability_execution" || s == nil || !validID(s.DispatchID, "dispatch") {
		return false
	}
	if s.Kind == "world_actor_stage" {
		return c.OperationID == "" && validID(c.InstanceID, "instance") && validID(c.BranchID, "branch") && validID(c.TurnID, "turn") && validID(c.RunID, "run") && s.RequiredRole == "PLAYER" && s.TaskID == "" && (s.Stage == "private_planner" || s.Stage == "public_realizer") && validID(s.ActorCharacterID, "character") && s.Action == "generate" && s.InstanceID == "" && s.BranchID == "" && s.SourceRunID == "" && s.OriginalProviderCallID == "" && s.ProviderJobID == ""
	}
	if !validID(c.OperationID, "perfop") || c.InstanceID != "" || c.BranchID != "" || c.TurnID != "" || c.RunID != "" || !validID(s.TaskID, "job") || s.Stage != "" || s.ActorCharacterID != "" {
		return false
	}
	switch s.Kind {
	case "author_creator", "author_text":
		if s.RequiredRole != "AUTHOR" || s.InstanceID != "" || s.BranchID != "" || s.SourceRunID != "" {
			return false
		}
	case "world_committed":
		if s.RequiredRole != "PLAYER" || !validID(s.InstanceID, "instance") || !validID(s.BranchID, "branch") || !validID(s.SourceRunID, "run") {
			return false
		}
	default:
		return false
	}
	if s.Action == "generate" {
		return s.OriginalProviderCallID == "" && s.ProviderJobID == ""
	}
	return s.Kind != "author_text" && s.Action == "poll" && validID(s.OriginalProviderCallID, "providercall") && regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`).MatchString(s.ProviderJobID)
}

// Compare the complete closed source value, not independently decoded pointer
// addresses. A supplier signature must bind the exact original stage/source.
func equalProviderBillingCall(a, b ProviderBillingCall) bool {
	as, bs := a.CapabilityExecution, b.CapabilityExecution
	a.CapabilityExecution, b.CapabilityExecution = nil, nil
	if a != b || (as == nil) != (bs == nil) {
		return false
	}
	return as == nil || *as == *bs
}
