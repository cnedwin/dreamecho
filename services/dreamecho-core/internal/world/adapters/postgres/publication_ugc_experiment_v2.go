package postgres

func approvedExperimentProjectionVersion(schema, policy string) bool {
	return schema == "1" && policy == "dreamecho.approved_experiment.public_projection.v1" || schema == "2" && policy == "dreamecho.approved_experiment.public_projection.v2"
}
