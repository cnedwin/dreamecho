package domain

import "bytes"

func CloneRetailEntitlementEvent(v AccountEntitlementEvent) AccountEntitlementEvent {
	if v.Payment != nil {
		p := *v.Payment
		v.Payment = &p
	}
	if v.Benefits != nil {
		b := ClonePerformanceBenefits(*v.Benefits)
		v.Benefits = &b
	}
	return v
}
func CloneRetailPerformanceRows(v PerformanceAccountRows) PerformanceAccountRows {
	v.Control.EntitlementOperationID = cloneAccountPointer(v.Control.EntitlementOperationID)
	v.Control.PreferenceOperationID = cloneAccountPointer(v.Control.PreferenceOperationID)
	v.Control.RetainedPeriodOperationIDs = append([]string(nil), v.Control.RetainedPeriodOperationIDs...)
	v.Periods = append([]PerformanceEntitlementPeriod(nil), v.Periods...)
	for i := range v.Periods {
		p := &v.Periods[i]
		p.Grant = CloneRetailEntitlementEvent(p.Grant)
		p.GrantEventJSON = bytes.Clone(p.GrantEventJSON)
		p.RevocationEventJSON = bytes.Clone(p.RevocationEventJSON)
		if p.Revocation != nil {
			r := CloneRetailEntitlementEvent(*p.Revocation)
			p.Revocation = &r
		}
	}
	if v.Preferences != nil {
		p := *v.Preferences
		p.Definition = ClonePerformancePreferences(p.Definition)
		p.Metadata.UpdatedAt = cloneAccountPointer(p.Metadata.UpdatedAt)
		v.Preferences = &p
	}
	v.PreferenceDefinitionJSON = bytes.Clone(v.PreferenceDefinitionJSON)
	return v
}
func CloneRetailProduct(p RetailProduct) RetailProduct {
	if p.Benefits != nil {
		b := ClonePerformanceBenefits(*p.Benefits)
		p.Benefits = &b
	}
	if p.CreditSKU != nil {
		sku := *p.CreditSKU
		p.CreditSKU = &sku
	}
	return p
}
func CloneRetailOrder(o RetailOrder) RetailOrder {
	o.Binding.Product = CloneRetailProduct(o.Binding.Product)
	return o
}
