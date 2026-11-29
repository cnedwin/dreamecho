package domain

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"time"
)

var (
	ErrRetailInvalid     = errors.New("invalid retail purchase")
	ErrRetailUnavailable = errors.New("retail payment is not configured or authorized")
	ErrRetailConflict    = errors.New("retail original identity or signed evidence conflict")
	ErrRetailUnknown     = errors.New("retail commit or external response unknown; original-only recovery")
)

const RetailAudience = "dreamecho.core.retail_payment.v1"
const RetailProtocol = "signed_retail_payment_v1"

var RetailKey = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)
var RetailOriginalKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
var RetailHash = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
var retailCurrency = regexp.MustCompile(`^[A-Z]{3}$`)

// Actor is the actual authenticated principal. Owner is the real purchaser;
// finance work must never impersonate that owner to acquire another role.
type RetailActor struct {
	TenantID             string `json:"tenantId"`
	PrincipalID          string `json:"principalId"`
	Region               string `json:"region"`
	Role                 string `json:"role"`
	SessionEpoch         uint64 `json:"sessionEpoch"`
	AuthorizationVersion uint64 `json:"authorizationVersion"`
	OwnerPrincipalID     string `json:"ownerPrincipalId"`
}
type RetailAuthority struct {
	AuthorityID         string `json:"authorityId"`
	Revision            uint64 `json:"revision"`
	ConfigurationHash   string `json:"configurationHash"`
	EndpointBindingHash string `json:"endpointBindingHash"`
	MerchantID          string `json:"merchantId"`
	MerchantAccount     string `json:"merchantAccount"`
	Issuer              string `json:"issuer"`
	KeyID               string `json:"keyId"`
	PublicKeyHash       string `json:"publicKeyHash"`
	Currency            string `json:"currency"`
	CheckoutOrigin      string `json:"checkoutOrigin"`
}
type RetailCreditSKU struct {
	Key          string           `json:"key"`
	Revision     uint64           `json:"revision"`
	Label        PerformanceLabel `json:"label"`
	Currency     string           `json:"currency"`
	AmountMinor  string           `json:"amountMinor"`
	CreditUnits  string           `json:"creditUnits"`
	ApprovalHash string           `json:"approvalHash"`
}
type RetailProduct struct {
	SchemaVersion string                      `json:"schemaVersion"`
	Kind          string                      `json:"kind"`
	ProductKey    string                      `json:"productKey"`
	PolicyTag     string                      `json:"policyTag"`
	BenefitsHash  string                      `json:"benefitsHash"`
	Benefits      *PerformanceBenefitSnapshot `json:"benefits"`
	Currency      string                      `json:"currency"`
	AmountMinor   string                      `json:"amountMinor"`
	CreditUnits   string                      `json:"creditUnits"`
	CreditSKU     *RetailCreditSKU            `json:"creditSku,omitempty"`
}
type RetailBinding struct {
	SchemaVersion    string          `json:"schemaVersion"`
	Audience         string          `json:"audience"`
	TenantID         string          `json:"tenantId"`
	OwnerPrincipalID string          `json:"ownerPrincipalId"`
	OwnerScopeHash   string          `json:"ownerScopeHash"`
	Region           string          `json:"region"`
	OrderID          string          `json:"orderId"`
	OriginalKey      string          `json:"originalKey"`
	ProviderKey      string          `json:"providerKey"`
	Fence            uint64          `json:"fence"`
	Authority        RetailAuthority `json:"authority"`
	Product          RetailProduct   `json:"product"`
}
type RetailCreateRequest struct {
	SchemaVersion string `json:"schemaVersion"`
	ProductKey    string `json:"productKey"`
	PolicyTag     string `json:"policyTag"`
	BenefitsHash  string `json:"benefitsHash"`
}
type RetailOrder struct {
	SchemaVersion    string        `json:"schemaVersion"`
	Kind             string        `json:"kind"`
	Binding          RetailBinding `json:"binding"`
	State            string        `json:"state"`
	Revision         uint64        `json:"revision"`
	CheckoutURL      string        `json:"checkoutUrl"`
	Cancellation     string        `json:"cancellation"`
	LastEvidenceHash string        `json:"lastEvidenceHash"`
	CreditDebt       string        `json:"creditDebt"`
	PendingAction    string        `json:"pendingAction"`
	CreatedAt        time.Time     `json:"createdAt"`
}
type RetailDispatch struct {
	SchemaVersion string        `json:"schemaVersion"`
	Kind          string        `json:"kind"`
	CommandID     string        `json:"commandId"`
	OriginalKey   string        `json:"originalKey"`
	Binding       RetailBinding `json:"binding"`
	InvoiceID     string        `json:"invoiceId"`
	Reason        string        `json:"reason"`
	PayloadHash   string        `json:"payloadHash"`
}
type RetailEvidence struct {
	SchemaVersion     string        `json:"schemaVersion"`
	Kind              string        `json:"kind"`
	Issuer            string        `json:"issuer"`
	KeyID             string        `json:"keyId"`
	Binding           RetailBinding `json:"binding"`
	CommandID         string        `json:"commandId"`
	EventID           string        `json:"eventId"`
	InvoiceID         string        `json:"invoiceId"`
	SubscriptionID    string        `json:"subscriptionId"`
	OriginalInvoiceID string        `json:"originalInvoiceId"`
	RefundID          string        `json:"refundId"`
	PeriodStart       string        `json:"periodStart"`
	PeriodEnd         string        `json:"periodEnd"`
	AmountMinor       string        `json:"amountMinor"`
	CheckoutURL       string        `json:"checkoutUrl"`
	CheckoutExpiresAt string        `json:"checkoutExpiresAt"`
	IssuedAt          time.Time     `json:"issuedAt"`
	ExpiresAt         time.Time     `json:"expiresAt"`
}
type RetailEnvelope struct {
	Payload   RetailEvidence `json:"payload"`
	Signature string         `json:"signature"`
}
type VerifiedRetailEvidence struct {
	Evidence          RetailEvidence
	CanonicalEnvelope []byte
	EvidenceHash      string
}
type RetailPaymentOrigin struct {
	AuthorityID  string `json:"authorityId"`
	OrderID      string `json:"orderId"`
	InvoiceID    string `json:"invoiceId"`
	EvidenceHash string `json:"evidenceHash"`
}

func RetailCanonical(codec EvidenceCodec, v any) ([]byte, error) {
	raw, e := json.Marshal(v)
	if e != nil {
		return nil, e
	}
	return BillingCanonical(codec, raw)
}
func ValidRetailActor(a RetailActor) bool {
	return performanceAccountValidID(a.TenantID, "tenant") && performanceAccountValidID(a.PrincipalID, "principal") && performanceAccountValidID(a.OwnerPrincipalID, "principal") && len(a.Region) > 0 && len(a.Region) <= 64 && (a.Role == "PLAYER" && a.OwnerPrincipalID == a.PrincipalID || a.Role == "OPERATOR") && a.AuthorizationVersion > 0 && a.AuthorizationVersion <= MaxPerformanceAccountCounter && a.SessionEpoch <= MaxPerformanceAccountCounter
}
func ValidRetailProduct(codec EvidenceCodec, p RetailProduct) bool {
	amount, e := ParseCreditUnits(p.AmountMinor)
	if e != nil || amount == 0 || p.SchemaVersion != "1" || !performanceAccountKey.MatchString(p.ProductKey) || !retailCurrency.MatchString(p.Currency) || !RetailHash.MatchString(p.BenefitsHash) {
		return false
	}
	if p.Kind == "subscription" {
		if p.CreditSKU != nil || p.Benefits == nil || p.CreditUnits != "0" || ValidatePerformanceBenefitSnapshot(*p.Benefits) != nil || p.ProductKey != p.Benefits.Subscription.Key || p.Currency != p.Benefits.Subscription.Price.Currency || p.AmountMinor != p.Benefits.Subscription.Price.MinorUnits {
			return false
		}
		raw, e := RetailCanonical(codec, p.Benefits)
		return e == nil && BillingHash(raw) == p.BenefitsHash && p.PolicyTag != ""
	}
	if p.Kind == "credit_topup" && p.Benefits == nil && p.CreditSKU != nil {
		sku := p.CreditSKU
		units, e := ParseCreditUnits(p.CreditUnits)
		raw, re := RetailCanonical(codec, sku)
		return e == nil && units > 0 && re == nil && BillingHash(raw) == p.BenefitsHash && sku.Key == p.ProductKey && sku.Revision > 0 && sku.Currency == p.Currency && sku.AmountMinor == p.AmountMinor && sku.CreditUnits == p.CreditUnits && RetailHash.MatchString(sku.ApprovalHash) && sku.Label.EN != "" && sku.Label.ZH != "" && p.PolicyTag != ""
	}
	return false
}
func ValidRetailBinding(codec EvidenceCodec, b RetailBinding) bool {
	return b.SchemaVersion == "1" && b.Audience == RetailAudience && performanceAccountValidID(b.TenantID, "tenant") && performanceAccountValidID(b.OwnerPrincipalID, "principal") && performanceAccountValidID(b.OrderID, "purchase") && RetailHash.MatchString(b.OwnerScopeHash) && len(b.Region) > 0 && len(b.Region) <= 64 && RetailOriginalKey.MatchString(b.OriginalKey) && RetailKey.MatchString(b.ProviderKey) && b.Fence == 1 && ValidRetailProduct(codec, b.Product) && performanceAccountValidID(b.Authority.AuthorityID, "paymentauth") && b.Authority.Revision > 0 && RetailHash.MatchString(b.Authority.ConfigurationHash) && RetailHash.MatchString(b.Authority.EndpointBindingHash) && RetailHash.MatchString(b.Authority.PublicKeyHash) && RetailKey.MatchString(b.Authority.MerchantID) && RetailKey.MatchString(b.Authority.MerchantAccount) && b.Authority.Currency == b.Product.Currency
}
func VerifyRetailEnvelope(codec EvidenceCodec, raw []byte, key ed25519.PublicKey, binding RetailBinding, now time.Time) (VerifiedRetailEvidence, error) {
	var out VerifiedRetailEvidence
	var envelope RetailEnvelope
	if codec.Canonical == nil || codec.CheckoutURL == nil {
		return out, ErrRetailInvalid
	}
	canonical, e := BillingCanonical(codec, raw)
	if e != nil || len(raw) < 2 || len(raw) > 131072 || BillingClosedJSON(canonical, &envelope) != nil || len(key) != ed25519.PublicKeySize || !ValidRetailBinding(codec, binding) {
		return out, ErrRetailInvalid
	}
	complete, ce := RetailCanonical(codec, envelope)
	if ce != nil || !bytes.Equal(complete, canonical) {
		return out, ErrRetailInvalid
	}
	p := envelope.Payload
	a := binding.Authority
	actual, actualErr := RetailCanonical(codec, p.Binding)
	expected, expectedErr := RetailCanonical(codec, binding)
	if actualErr != nil || expectedErr != nil || p.SchemaVersion != "1" || p.Issuer != a.Issuer || p.KeyID != a.KeyID || a.PublicKeyHash != BillingHash(key) || !bytes.Equal(actual, expected) || !RetailKey.MatchString(p.EventID) || p.AmountMinor != binding.Product.AmountMinor || p.IssuedAt.After(now.Add(10*time.Second)) || !p.ExpiresAt.After(now) || p.ExpiresAt.Sub(p.IssuedAt) > 5*time.Minute || !p.ExpiresAt.After(p.IssuedAt) {
		return out, ErrRetailConflict
	}
	switch p.Kind {
	case "checkout":
		actualExpiry, expiryErr := ParsePerformanceTimestamp(p.CheckoutExpiresAt)
		if expiryErr != nil || actualExpiry.After(p.IssuedAt.Add(24*time.Hour)) {
			return out, ErrRetailInvalid
		}
		if !performanceAccountValidID(p.CommandID, "purchasecommand") || (codec.CheckoutURL == nil || !codec.CheckoutURL(p.CheckoutURL, a.CheckoutOrigin)) || p.InvoiceID != "" || p.PeriodStart != "" || p.PeriodEnd != "" || p.RefundID != "" || p.OriginalInvoiceID != "" {
			return out, ErrRetailInvalid
		}
	case "invoice_paid":
		if p.CheckoutExpiresAt != "" {
			return out, ErrRetailInvalid
		}
		from, e := ParsePerformanceTimestamp(p.PeriodStart)
		until, ue := ParsePerformanceTimestamp(p.PeriodEnd)
		if (binding.Product.Kind == "subscription" && (e != nil || ue != nil || !until.After(from) || until.Sub(from) > 366*24*time.Hour)) || (binding.Product.Kind == "credit_topup" && (p.PeriodStart != "" || p.PeriodEnd != "" || p.SubscriptionID != "")) || !RetailKey.MatchString(p.InvoiceID) || (binding.Product.Kind == "subscription" && !RetailKey.MatchString(p.SubscriptionID)) || p.OriginalInvoiceID != "" || p.RefundID != "" || p.CheckoutURL != "" {
			return out, ErrRetailInvalid
		}
	case "refund", "revoked":
		if p.CheckoutExpiresAt != "" {
			return out, ErrRetailInvalid
		}
		if !RetailKey.MatchString(p.OriginalInvoiceID) || !RetailKey.MatchString(p.InvoiceID) || p.PeriodStart != "" || p.PeriodEnd != "" || p.CheckoutURL != "" || p.Kind == "refund" && !RetailKey.MatchString(p.RefundID) {
			return out, ErrRetailInvalid
		}
	case "cancelled", "unpaid":
		if p.CheckoutExpiresAt != "" {
			return out, ErrRetailInvalid
		}
		if p.PeriodStart != "" || p.PeriodEnd != "" || p.CheckoutURL != "" || p.RefundID != "" {
			return out, ErrRetailInvalid
		}
	default:
		return out, ErrRetailInvalid
	}
	payload, e := RetailCanonical(codec, p)
	signature, se := base64.RawURLEncoding.Strict().DecodeString(envelope.Signature)
	if e != nil || se != nil || len(signature) != ed25519.SignatureSize || !ed25519.Verify(key, append([]byte("dreamecho.retail.receipt.v1\n"), payload...), signature) {
		return out, ErrRetailInvalid
	}
	out = VerifiedRetailEvidence{Evidence: p, CanonicalEnvelope: canonical, EvidenceHash: BillingHash(canonical)}
	return out, nil
}
