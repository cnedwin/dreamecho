package httptransport

func privatePlaytestOperation(operationID string) bool {
	switch operationID {
	case "createApprovedExperimentWorld", "readApprovedExperimentWorldOriginal", "getApprovedExperimentEntryView", "runPublicationRehearsalProbe", "readPublicationRehearsalProbeOriginal", "getAuthorCreatorWorkspaceAccess", "getReviewerCreatorWorkspaceAccess", "readPublicationUGCReviewSubmission", "readPublicationUGCReviewOriginal", "createPrivatePlaytestGrant", "revokePrivatePlaytestGrant", "readPrivatePlaytestGrantOriginal", "getPrivatePlaytest", "createPrivatePlaytestWorld", "readPrivatePlaytestWorldOriginal", "getWorldEntryView", "readWorldOpening", "readDirectorGuidance", "readStoryProfiles", "readStoryProfileCommandTarget", "submitStoryProfileCommand", "readStoryProfileCommandOriginal", "getCreatorWorkspaceAccess", "readPublicationUGCReadiness", "submitPublicationUGCReview", "readPublicationUGCSubmission", "reviewPublicationUGCSubmission", "publishPublicationUGC", "withdrawPublicationUGC", "readPublicationUGCOriginal", "readPublicationUGC":
		return true
	default:
		return false
	}
}
