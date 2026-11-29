package domain

import "regexp"

var performanceServiceLogin = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

func ValidatePerformanceOperationActor(a PerformanceOperationActor) error {
	if !performanceAccountValidID(a.TenantID, "tenant") || !performanceAccountValidID(a.PrincipalID, "principal") || !performanceAccountText(a.Region, 64, false) || (a.RequiredRole != "AUTHOR" && a.RequiredRole != "PLAYER") || a.AuthorizationVersion == 0 || a.AuthorizationVersion > MaxPerformanceAccountCounter || a.SessionEpoch > MaxPerformanceAccountCounter {
		return ErrPerformanceOperationInvalid
	}
	if (a.RequiredRole == "PLAYER" && (!performanceAccountValidID(a.InstanceID, "instance") || !performanceAccountValidID(a.BranchID, "branch"))) || (a.RequiredRole == "AUTHOR" && (a.InstanceID != "" || a.BranchID != "")) {
		return ErrPerformanceOperationInvalid
	}
	if _, e := ParsePerformanceTimestamp(a.SubjectExpiresAt); e != nil {
		return ErrPerformanceOperationInvalid
	}
	switch a.Intent {
	case "operation_create", "admission_original", "operation_current", "terminal_original", "cancellation_create", "cancellation_original", "wallet_view":
		return nil
	}
	return ErrPerformanceOperationInvalid
}
func ValidatePerformanceTerminalActor(a PerformanceTerminalActor) error {
	if !performanceAccountValidID(a.TenantID, "tenant") || !performanceAccountValidID(a.PrincipalID, "principal") || !performanceAccountText(a.Region, 64, true) || !validID(a.OperationID, "perfop") || !validID(a.WorkerID, "worker") || !validID(a.AssignmentID, "assignment") || !performanceServiceLogin.MatchString(a.AssignedServiceLogin) || !validID(a.WriterID, "writer") || a.ControlVersion == 0 || a.ControlVersion > MaxPerformanceAccountCounter || a.Fence == 0 || a.Fence > MaxPerformanceAccountCounter || a.AuthorityGeneration == 0 || a.AuthorityGeneration > MaxPerformanceAccountCounter || !performanceAccountHash.MatchString(a.WriterEvidenceHash) {
		return ErrPerformanceOperationInvalid
	}
	return nil
}
func ValidatePerformanceControlWitness(c PerformanceControlWitness) error {
	if !validID(c.OperationID, "perfop") || !validID(c.CommitKey, "commit") || !validID(c.WorkerID, "worker") || !validID(c.AssignmentID, "assignment") || !validID(c.WriterID, "writer") || !performanceServiceLogin.MatchString(c.AssignedServiceLogin) || c.ControlVersion == 0 || c.ControlVersion > MaxPerformanceAccountCounter || c.Fence == 0 || c.Fence > MaxPerformanceAccountCounter || c.AuthorityGeneration == 0 || c.AuthorityGeneration > MaxPerformanceAccountCounter || !performanceAccountHash.MatchString(c.WriterEvidenceHash) {
		return ErrPerformanceOperationInvalid
	}
	if at, e := ParsePerformanceTimestamp(c.ExecutionDeadlineAt); e != nil || at.IsZero() || at.Year() < 1 {
		return ErrPerformanceOperationInvalid
	}
	has := c.PreparedResult != nil || c.PreparedManifestHash != nil || c.PreparedAt != nil
	if has {
		if c.PreparedResult == nil || c.PreparedManifestHash == nil || c.PreparedAt == nil || ValidatePerformanceGeneratedResultReference(*c.PreparedResult) != nil || !performanceAccountHash.MatchString(*c.PreparedManifestHash) {
			return ErrPerformanceOperationInvalid
		}
		at, e := ParsePerformanceTimestamp(*c.PreparedAt)
		deadline, other := ParsePerformanceTimestamp(c.ExecutionDeadlineAt)
		if e != nil || other != nil || !at.Before(deadline) {
			return ErrPerformanceOperationInvalid
		}
	}
	if (c.Status == "prepared" || c.Status == "committed") && !has {
		return ErrPerformanceOperationInvalid
	}
	if (c.Status == "accepted" || c.Status == "running") && has {
		return ErrPerformanceOperationInvalid
	}
	switch c.Status {
	case "accepted", "running", "prepared", "reconciling", "committed", "aborted":
		return nil
	}
	return ErrPerformanceOperationInvalid
}
func ValidatePerformanceGenerationSourceReference(r PerformanceGenerationSourceReference) error {
	if !performanceAccountHash.MatchString(r.OwnerScopeHash) || !validID(r.SourceID, "gensource") || r.SourceRevision == 0 || r.SourceRevision > MaxPerformanceAccountCounter || !performanceAccountHash.MatchString(r.ContentHash) {
		return ErrPerformanceOperationInvalid
	}
	return nil
}
func ValidatePerformanceGeneratedResultReference(r PerformanceGeneratedResultReference) error {
	if !validID(r.ResultID, "perfresult") || (r.Kind != "text" && r.Kind != "tags" && r.Kind != "media") || ValidatePerformanceGenerationSourceReference(r.Source) != nil || r.ContentHash != r.Source.ContentHash || r.CanonicalBytes == 0 || r.CanonicalBytes > 1048576 {
		return ErrPerformanceOperationInvalid
	}
	return nil
}
