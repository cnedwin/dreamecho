package facade

import "dreamecho.local/core/internal/memory/domain"

// Compositions hash this exact descriptor into ContextReceipt.budgetVersion.
// Previously committed pack/receipt bytes remain their original immutable data.
func ContextBudgetPolicy(maximumBytes int) domain.ContextWorkBudget {
	return domain.NewContextWorkBudget(maximumBytes)
}
