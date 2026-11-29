package domain

const (
	ContextOptionalQueries            = 512
	ContextQueryAdmissionMilliseconds = 200
	ContextGroupSourceLimit           = 32
	ContextSelectedGroupLimit         = 64
	ContextInvalidationLimit          = 128
)

// ContextWorkBudget is configuration identity, not an authorization or a model
// purchase budget. All optional-work limits contribute to the new pack hash.
type ContextWorkBudget struct {
	Policy                         string `json:"policy"`
	MaximumContextBytes            int    `json:"maximumContextBytes"`
	OptionalQueryStarts            int    `json:"optionalQueryStarts"`
	OptionalQueryAdmissionWindowMs int    `json:"optionalQueryAdmissionWindowMs"`
	MaximumGroupSources            int    `json:"maximumGroupSources"`
	MaximumSelectedGroups          int    `json:"maximumSelectedGroups"`
	MaximumDeltaInvalidations      int    `json:"maximumDeltaInvalidations"`
}

func NewContextWorkBudget(maximumBytes int) ContextWorkBudget {
	return ContextWorkBudget{Policy: "dreamecho.context_work_budget.v2", MaximumContextBytes: maximumBytes, OptionalQueryStarts: ContextOptionalQueries, OptionalQueryAdmissionWindowMs: ContextQueryAdmissionMilliseconds, MaximumGroupSources: ContextGroupSourceLimit, MaximumSelectedGroups: ContextSelectedGroupLimit, MaximumDeltaInvalidations: ContextInvalidationLimit}
}
