package domain

// These helpers are called only by the versioned read/reduction paths. They do
// not extend the public operations GrantAccountEntitlement Origin write enum.
func RetailPaidOriginValid(g AccountEntitlementEvent) bool {
	p := g.Payment
	return g.Origin == "verified_payment" && p != nil && performanceAccountValidID(p.AuthorityID, "paymentauth") && performanceAccountValidID(p.OrderID, "purchase") && RetailKey.MatchString(p.InvoiceID) && RetailHash.MatchString(p.EvidenceHash)
}
func RetailEntitlementOriginValid(g AccountEntitlementEvent) bool {
	return RetailPaidOriginValid(g) || (g.Origin == "operations_grant" || g.Origin == "development_fixture") && g.Payment == nil
}
