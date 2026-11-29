package domain

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"time"
)

// Supplier accounting never changes the customer's retail reservation or wallet.
// A complete signed call-total is the only new monetary fact accepted here.
const ProviderBillingAudience = "dreamecho.core.supplier_cost.v1"
const ProviderBillingKind = "dreamecho.supplier_cost.lookup.v1"

var (
	ErrProviderBillingInvalid       = errors.New("provider billing evidence invalid")
	ErrProviderBillingUnavailable   = errors.New("provider billing unavailable")
	ErrProviderBillingUnknownCommit = errors.New("provider billing commit unknown; inspect original")
	billingToken                    = regexp.MustCompile(`^[A-Za-z0-9_.:/-]{1,128}$`)
	billingIdentity                 = regexp.MustCompile(`^http-(text|speech|media):[0-9a-f]{64}$`)
	billingUnits                    = regexp.MustCompile(`^(0|[1-9][0-9]{0,17})$`)
	billingDigest                   = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

type ProviderBillingScope struct{ TenantID, PrincipalID, Region string }

// This record is derived from the original committed dispatch, not a request
// body, a user session, a Runtime observation, or a successful sidecar.
type ProviderBillingCall struct {
	CapabilityExecution     *ProviderBillingCapabilitySource `json:"capabilityExecution,omitempty"`
	SchemaVersion           string                           `json:"schemaVersion"`
	TenantID                string                           `json:"tenantId"`
	PrincipalID             string                           `json:"principalId"`
	Region                  string                           `json:"region"`
	Origin                  string                           `json:"origin"`
	ProviderCallID          string                           `json:"providerCallId"`
	OperationID             string                           `json:"operationId,omitempty"`
	InstanceID              string                           `json:"instanceId,omitempty"`
	BranchID                string                           `json:"branchId,omitempty"`
	TurnID                  string                           `json:"turnId,omitempty"`
	RunID                   string                           `json:"runId,omitempty"`
	ProviderIdentity        string                           `json:"providerIdentity"`
	ProviderProfileKey      string                           `json:"providerProfileKey"`
	ProviderModelKey        string                           `json:"providerModelKey"`
	ProviderIdempotencyKey  string                           `json:"providerIdempotencyKey"`
	RequestHash             string                           `json:"requestHash"`
	SupplierCurrency        string                           `json:"supplierCurrency"`
	SupplierUpperBoundMinor string                           `json:"supplierUpperBoundMinor"`
	ConsumedAt              time.Time                        `json:"consumedAt"`
}

func (c ProviderBillingCall) Scope() ProviderBillingScope {
	return ProviderBillingScope{c.TenantID, c.PrincipalID, c.Region}
}
func ValidProviderBillingScope(s ProviderBillingScope) bool {
	return validID(s.TenantID, "tenant") && validID(s.PrincipalID, "principal") && len(s.Region) > 0 && len(s.Region) <= 64
}
func ValidProviderBillingCall(c ProviderBillingCall) bool {
	if c.SchemaVersion != "1" || !ValidProviderBillingScope(c.Scope()) || !validID(c.ProviderCallID, "providercall") || !billingIdentity.MatchString(c.ProviderIdentity) || !billingToken.MatchString(c.ProviderProfileKey) || len(c.ProviderModelKey) == 0 || len(c.ProviderModelKey) > 256 || !billingToken.MatchString(c.ProviderIdempotencyKey) || !billingDigest.MatchString(c.RequestHash) || !currencyPattern.MatchString(c.SupplierCurrency) || !billingUnits.MatchString(c.SupplierUpperBoundMinor) || c.ConsumedAt.IsZero() {
		return false
	}
	if c.Origin == "capability_execution" {
		return validCapabilityBillingCall(c)
	}
	if c.CapabilityExecution != nil {
		return false
	}
	if c.Origin == "world" {
		return c.OperationID == "" && validID(c.InstanceID, "instance") && validID(c.BranchID, "branch") && validID(c.TurnID, "turn") && validID(c.RunID, "run")
	}
	return (c.Origin == "author" || c.Origin == "player_media") && validID(c.OperationID, "perfop") && c.InstanceID == "" && c.BranchID == "" && c.TurnID == "" && c.RunID == ""
}

// Authority is a live registered billing backend, distinct from the Runtime
// execution authorization and from an end-user role. Its configuration hash
// binds a fixed endpoint, supplier account and independent receipt public key.
type ProviderBillingAuthority struct {
	AuthorityID         string
	Revision            uint64
	ConfigurationHash   string
	EndpointBindingHash string
	Issuer              string
	Audience            string
	KeyID               string
	PublicKeyHash       string
	SupplierKey         string
	BillingAccountKey   string
	ProviderIdentity    string
	Currency            string
	MinorExponent       uint32
	ValidFrom           time.Time
	ValidUntil          time.Time
}
type ProviderBillingBinding struct {
	Call              ProviderBillingCall `json:"call"`
	SupplierKey       string              `json:"supplierKey"`
	BillingAccountKey string              `json:"billingAccountKey"`
}
type ProviderBillingInvoiceItem struct {
	InvoiceID     string    `json:"invoiceId"`
	ItemID        string    `json:"itemId"`
	DocumentHash  string    `json:"documentHash"`
	Currency      string    `json:"currency"`
	AmountMinor   string    `json:"amountMinor"`
	MinorExponent uint32    `json:"minorExponent"`
	NoFurtherCost bool      `json:"noFurtherCost"`
	BilledAt      time.Time `json:"billedAt"`
}
type ProviderBillingEvidence struct {
	SchemaVersion string                      `json:"schemaVersion"`
	Kind          string                      `json:"kind"`
	Issuer        string                      `json:"issuer"`
	Audience      string                      `json:"audience"`
	KeyID         string                      `json:"keyId"`
	IssuedAt      time.Time                   `json:"issuedAt"`
	ExpiresAt     time.Time                   `json:"expiresAt"`
	Binding       ProviderBillingBinding      `json:"binding"`
	State         string                      `json:"state"`
	Invoice       *ProviderBillingInvoiceItem `json:"invoice,omitempty"`
}
type ProviderBillingEnvelope struct {
	SchemaVersion string          `json:"schemaVersion"`
	Evidence      json.RawMessage `json:"evidence"`
	Signature     string          `json:"signature"`
}
type ProviderBillingLookup struct {
	SchemaVersion string                 `json:"schemaVersion"`
	Kind          string                 `json:"kind"`
	Audience      string                 `json:"audience"`
	Binding       ProviderBillingBinding `json:"binding"`
}

// A caller cannot construct a verified value by populating exported fields.
// Only VerifyProviderBillingEvidence can initialize its private proof bytes.
type VerifiedProviderBillingEvidence struct {
	evidence ProviderBillingEvidence
	envelope []byte
	hash     string
}

func (v VerifiedProviderBillingEvidence) Evidence() ProviderBillingEvidence {
	e := v.evidence
	if e.Invoice != nil {
		x := *e.Invoice
		e.Invoice = &x
	}
	return e
}
func (v VerifiedProviderBillingEvidence) Envelope() []byte { return bytes.Clone(v.envelope) }
func (v VerifiedProviderBillingEvidence) Hash() string     { return v.hash }
func BillingHash(b []byte) string                          { s := sha256.Sum256(b); return "sha256:" + hex.EncodeToString(s[:]) }

type EvidenceCodec struct {
	Canonical   func([]byte) ([]byte, error)
	CheckoutURL func(string, string) bool
}

func BillingCanonical(codec EvidenceCodec, b []byte) ([]byte, error) {
	if codec.Canonical == nil {
		return nil, ErrProviderBillingInvalid
	}
	return codec.Canonical(b)
}
func BillingClosedJSON(raw []byte, value any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(value) != nil {
		return ErrProviderBillingInvalid
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return ErrProviderBillingInvalid
	}
	return nil
}
func VerifyProviderBillingEvidence(codec EvidenceCodec, raw []byte, key ed25519.PublicKey, a ProviderBillingAuthority, c ProviderBillingCall, now time.Time) (VerifiedProviderBillingEvidence, error) {
	var out VerifiedProviderBillingEvidence
	if len(raw) == 0 || len(raw) > 65536 || len(key) != ed25519.PublicKeySize || BillingHash(key) != a.PublicKeyHash || a.Audience != ProviderBillingAudience || a.ProviderIdentity != c.ProviderIdentity || a.Currency != c.SupplierCurrency || a.MinorExponent > 9 || !ValidProviderBillingCall(c) || !now.Before(a.ValidUntil) || now.Before(a.ValidFrom) {
		return out, ErrProviderBillingInvalid
	}
	canonical, err := BillingCanonical(codec, raw)
	if err != nil || !bytes.Equal(raw, canonical) {
		return out, ErrProviderBillingInvalid
	}
	var envelope ProviderBillingEnvelope
	if BillingClosedJSON(raw, &envelope) != nil || envelope.SchemaVersion != "1" {
		return out, ErrProviderBillingInvalid
	}
	var e ProviderBillingEvidence
	if BillingClosedJSON(envelope.Evidence, &e) != nil {
		return out, ErrProviderBillingInvalid
	}
	boundCall := e.Binding.Call
	boundAt := boundCall.ConsumedAt
	boundCall.ConsumedAt = c.ConsumedAt
	if e.SchemaVersion != "1" || e.Kind != ProviderBillingKind || e.Issuer != a.Issuer || e.Audience != a.Audience || e.KeyID != a.KeyID || !equalProviderBillingCall(boundCall, c) || !boundAt.Equal(c.ConsumedAt) || e.Binding.SupplierKey != a.SupplierKey || e.Binding.BillingAccountKey != a.BillingAccountKey || e.IssuedAt.IsZero() || e.ExpiresAt.IsZero() || e.IssuedAt.After(now.Add(time.Second)) || now.Before(e.IssuedAt.Add(-time.Second)) || !now.Before(e.ExpiresAt) || !e.IssuedAt.Before(e.ExpiresAt) || e.ExpiresAt.Sub(e.IssuedAt) > 15*time.Minute || e.IssuedAt.Before(a.ValidFrom) || e.ExpiresAt.After(a.ValidUntil) {
		return out, ErrProviderBillingInvalid
	}
	if e.State == "pending" {
		if e.Invoice != nil {
			return out, ErrProviderBillingInvalid
		}
	} else if e.State == "final" {
		i := e.Invoice
		var evidenceFields map[string]json.RawMessage
		var invoiceFields map[string]json.RawMessage
		if json.Unmarshal(envelope.Evidence, &evidenceFields) != nil || json.Unmarshal(evidenceFields["invoice"], &invoiceFields) != nil || invoiceFields["minorExponent"] == nil {
			return out, ErrProviderBillingInvalid
		}
		if i == nil || !billingToken.MatchString(i.InvoiceID) || !billingToken.MatchString(i.ItemID) || !billingDigest.MatchString(i.DocumentHash) || i.Currency != a.Currency || i.MinorExponent != a.MinorExponent || !billingUnits.MatchString(i.AmountMinor) || !i.NoFurtherCost || i.BilledAt.Before(c.ConsumedAt.Add(-time.Second)) || i.BilledAt.After(e.IssuedAt.Add(time.Second)) {
			return out, ErrProviderBillingInvalid
		}
	} else {
		return out, ErrProviderBillingInvalid
	}
	sig, err := base64.RawURLEncoding.Strict().DecodeString(envelope.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize || !ed25519.Verify(key, append([]byte("dreamecho.supplier_cost.evidence.v1\n"), envelope.Evidence...), sig) {
		return out, ErrProviderBillingInvalid
	}
	out.evidence = e
	out.envelope = bytes.Clone(raw)
	out.hash = BillingHash(raw)
	return out, nil
}

type ProviderBillingWriteResult struct {
	ProviderCallID string `json:"providerCallId"`
	EvidenceHash   string `json:"evidenceHash"`
	State          string `json:"state"`
	Replayed       bool   `json:"replayed"`
}
type ProviderBillingWork struct {
	Scope          ProviderBillingScope
	ProviderCallID string
}
type ProviderBillingOriginal struct {
	Found  bool
	Result ProviderBillingWriteResult
}
