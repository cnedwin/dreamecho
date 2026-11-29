package httptransport

func performanceGenerationBodyLimit(id string) (int64, bool) {
	switch id {
	case "adoptGeneratedContent":
		return 1048576, true
	case "readOriginalGeneratedContentAdoption":
		return 4096, true
	case "createAuthoringPerformanceOperation":
		return 278528, true
	case "readOriginalAuthoringPerformanceOperation", "readOriginalAuthoringPerformanceTerminal", "requestAuthoringPerformanceCancellation", "readOriginalAuthoringPerformanceCancellation", "readAuthoringPerformanceResultBody":
		return 4096, true
	}
	return 0, false
}
func performanceGenerationResponseLimit(id string) (int, bool) {
	if id == "adoptGeneratedContent" || id == "readOriginalGeneratedContentAdoption" {
		return 16384, true
	}
	if id == "getAuthoringPerformanceWallet" {
		return 4096, true
	}
	if id == "readAuthoringPerformanceResultBody" {
		return 1052672, true
	}
	if _, ok := performanceGenerationBodyLimit(id); ok {
		return 262144, true
	}
	switch id {
	case "getAuthoringPerformanceOperationState", "getAuthoringPerformanceGenerationReadiness":
		return 262144, true
	}
	return 0, false
}
