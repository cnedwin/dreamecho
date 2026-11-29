package domain

func ValidRetailOrderID(id string) bool { return performanceAccountValidID(id, "purchase") }
func ValidRetailCreateRequest(q RetailCreateRequest) bool {
	return q.SchemaVersion == "1" && performanceAccountKey.MatchString(q.ProductKey) && len(q.PolicyTag) > 0 && len(q.PolicyTag) <= 256 && RetailHash.MatchString(q.BenefitsHash)
}
