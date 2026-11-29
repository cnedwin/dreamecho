package paymenthttp

import "dreamecho.local/core/internal/commerce/domain"

// Descriptor prepares reviewable metadata only. The actual registry still
// requires an independently audited infrastructure approval and safe Core login.
func (s *RetailBridge) AuthorityDescriptor(revision uint64) domain.RetailAuthority {
	if s == nil {
		return domain.RetailAuthority{}
	}
	return domain.RetailAuthority{AuthorityID: s.config.AuthorityID, Revision: revision, ConfigurationHash: s.hash, EndpointBindingHash: s.endpointHash, MerchantID: s.config.MerchantID, MerchantAccount: s.config.MerchantAccount, Issuer: s.config.Issuer, KeyID: s.config.KeyID, PublicKeyHash: domain.BillingHash(s.config.PublicKey), Currency: s.config.Currency, CheckoutOrigin: s.config.CheckoutOrigin}
}
