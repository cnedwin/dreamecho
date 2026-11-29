package facade

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"dreamecho.local/core/internal/commerce/ports"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

type OwnerScope = ports.OwnerScope
type WalletSnapshot = ports.WalletSnapshot
type QuoteReceipt = ports.QuoteReceipt
type QuoteIssue struct {
	IdempotencyKey, RequestFingerprint string
	RequestJSON                        []byte
	Binding                            ActionBinding
	Price                              PinnedPrice
	Now                                time.Time
}

var originalKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

func canonicalReceiptHash(raw []byte) (string, error) {
	b, e := jsoncanonicalizer.Transform(raw)
	if e != nil {
		return "", ErrInvalid
	}
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}
func quoteRequest(raw []byte) (string, json.RawMessage, error) {
	if len(raw) == 0 || len(raw) > 262144 {
		return "", nil, ErrInvalid
	}
	canonical, e := jsoncanonicalizer.Transform(raw)
	if e != nil {
		return "", nil, ErrInvalid
	}
	raw = canonical
	var request struct {
		Action json.RawMessage `json:"action"`
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&request) != nil {
		return "", nil, ErrInvalid
	}
	var action struct {
		BranchID                         string          `json:"branchId"`
		Intent                           json.RawMessage `json:"intent"`
		ExpectedRevision                 *uint64         `json:"expectedWorldRevision"`
		PrivatePlaytestCompilerPolicy    json.RawMessage `json:"privatePlaytestCompilerPolicy"`
		ApprovedExperimentCompilerPolicy json.RawMessage `json:"approvedExperimentCompilerPolicy"`
	}
	d = json.NewDecoder(bytes.NewReader(request.Action))
	d.DisallowUnknownFields()
	if d.Decode(&action) != nil || !strings.HasPrefix(action.BranchID, "de_branch_") || !typedID.MatchString(action.BranchID) || len(action.Intent) < 2 || action.Intent[0] != '{' || action.ExpectedRevision == nil || *action.ExpectedRevision > 9007199254740991 {
		return "", nil, ErrInvalid
	}
	if len(action.PrivatePlaytestCompilerPolicy) != 0 {
		var policy string
		if json.Unmarshal(action.PrivatePlaytestCompilerPolicy, &policy) != nil || policy != "dreamecho.private_playtest.public_projection.v1" && policy != "dreamecho.private_playtest.public_projection.v2" && policy != "dreamecho.private_playtest.public_projection.v3" && policy != "dreamecho.private_playtest.public_projection.v4" && policy != "dreamecho.private_playtest.public_projection.v5" {
			return "", nil, ErrInvalid
		}
	}
	if len(action.ApprovedExperimentCompilerPolicy) != 0 {
		var policy string
		if len(action.PrivatePlaytestCompilerPolicy) != 0 || json.Unmarshal(action.ApprovedExperimentCompilerPolicy, &policy) != nil || policy != "dreamecho.approved_experiment.public_projection.v1" {
			return "", nil, ErrInvalid
		}
	}
	return action.BranchID, request.Action, nil
}

// QuoteRequestFingerprint binds the complete canonical public quotation body.
func QuoteRequestFingerprint(request []byte) (string, error) {
	branch, _, e := quoteRequest(request)
	if e != nil {
		return "", e
	}
	raw, e := json.Marshal(struct {
		Version   string          `json:"fingerprintVersion"`
		Operation string          `json:"operationType"`
		Target    string          `json:"targetId"`
		Body      json.RawMessage `json:"body"`
	}{"1", "quote.create", branch, request})
	if e != nil {
		return "", ErrInvalid
	}
	return canonicalReceiptHash(raw)
}

// QuoteActionFingerprint is the acceptance binding displayed to the player.
func QuoteActionFingerprint(request []byte) (string, error) {
	_, action, e := quoteRequest(request)
	if e != nil {
		return "", e
	}
	return canonicalReceiptHash(action)
}
func (s *Service) receiptStore() (ports.ReceiptStore, error) {
	if s == nil || s.store == nil {
		return nil, ErrInvalid
	}
	r, ok := s.store.(ports.ReceiptStore)
	if !ok {
		return nil, ErrInvalid
	}
	return r, nil
}

func (s *Service) IssueOriginalQuote(ctx context.Context, scope Scope, c QuoteIssue) (QuoteReceipt, error) {
	r, e := s.receiptStore()
	if e != nil {
		return QuoteReceipt{}, e
	}
	if !validScope(scope) || !originalKey.MatchString(c.IdempotencyKey) || !digest.MatchString(c.RequestFingerprint) || !validBinding(c.Binding) {
		return QuoteReceipt{}, ErrInvalid
	}
	fingerprint, e := QuoteRequestFingerprint(c.RequestJSON)
	if e != nil || fingerprint != c.RequestFingerprint {
		return QuoteReceipt{}, ErrInvalid
	}
	branch, _, e := quoteRequest(c.RequestJSON)
	if e != nil || branch != scope.BranchID || c.Binding.TargetID != branch || c.Binding.ActionType != "TURN" {
		return QuoteReceipt{}, ErrInvalid
	}
	action, e := QuoteActionFingerprint(c.RequestJSON)
	if e != nil || action != c.Binding.ActionFingerprint {
		return QuoteReceipt{}, ErrInvalid
	}
	old, e := r.InspectOriginalQuote(ctx, scope, c.IdempotencyKey, c.RequestFingerprint)
	if e == nil {
		return old, nil
	}
	if !errors.Is(e, ErrNotFound) {
		return QuoteReceipt{}, e
	}
	price := c.Price
	now := c.Now.UTC().Truncate(time.Microsecond)
	expires := price.ExpiresAt.UTC().Truncate(time.Microsecond)
	if !currency.MatchString(price.Currency) || !digest.MatchString(price.Version) || price.Units.Validate() != nil || c.Now.IsZero() || !expires.After(now) {
		return QuoteReceipt{}, ErrInvalid
	}
	var entropy [16]byte
	if _, e = rand.Read(entropy[:]); e != nil {
		return QuoteReceipt{}, e
	}
	alphabet := base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding)
	q := Quote{ID: "de_quote_" + alphabet.EncodeToString(entropy[:]), Scope: scope, Binding: c.Binding, Currency: price.Currency, PriceVersion: price.Version, Units: price.Units, IssuedAt: now, ExpiresAt: expires}
	return r.InsertOriginalQuote(ctx, q, c.IdempotencyKey, c.RequestFingerprint)
}
func (s *Service) InspectOriginalQuote(ctx context.Context, scope Scope, key, fingerprint string) (QuoteReceipt, error) {
	r, e := s.receiptStore()
	if e != nil {
		return QuoteReceipt{}, e
	}
	if !validScope(scope) || !originalKey.MatchString(key) || !digest.MatchString(fingerprint) {
		return QuoteReceipt{}, ErrInvalid
	}
	return r.InspectOriginalQuote(ctx, scope, key, fingerprint)
}

// ReadWallet is an owner-only, non-locking, single-snapshot query. A missing
// account is explicit absence; GET never creates accounts or fixture credits.
func (s *Service) ReadWallet(ctx context.Context, owner OwnerScope, curr string) (WalletSnapshot, error) {
	r, e := s.receiptStore()
	if e != nil {
		return WalletSnapshot{}, e
	}
	if !strings.HasPrefix(owner.TenantID, "de_tenant_") || !typedID.MatchString(owner.TenantID) || !strings.HasPrefix(owner.PrincipalID, "de_principal_") || !typedID.MatchString(owner.PrincipalID) || len(owner.Region) == 0 || len(owner.Region) > 64 || !currency.MatchString(curr) {
		return WalletSnapshot{}, ErrInvalid
	}
	return r.ReadWallet(ctx, owner, curr)
}
