package facade

import (
	"bytes"
	"crypto/sha256"
	"dreamecho.local/core/internal/commerce/domain"
	"encoding/hex"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"io"
	"regexp"
	"unicode/utf8"
)

var accountOriginalKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
var accountHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
var accountSuffix = regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{26}$`)

func accountValidID(v, kind string) bool {
	prefix := "de_" + kind + "_"
	return len(v) == len(prefix)+26 && v[:len(prefix)] == prefix && accountSuffix.MatchString(v[len(prefix):])
}
func accountHashBytes(raw []byte) string {
	h := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(h[:])
}
func accountJSON(v any) []byte { raw, _ := json.Marshal(v); return raw }
func accountCanonical(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, ErrPerformanceAccountInvalid
	}
	return accountCanonicalRaw(raw)
}
func accountCanonicalRaw(raw []byte) ([]byte, error) {
	v, err := jsoncanonicalizer.Transform(raw)
	if err != nil {
		return nil, ErrPerformanceAccountInvalid
	}
	return v, nil
}

// Raw tokens are inspected before binding or JCS: repeated decoded keys, bad
// UTF-8, non-scalars, and structural budgets cannot be normalized into validity.
func accountRawBudget(raw []byte, max int) error {
	if len(raw) == 0 || len(raw) > max || !utf8.Valid(raw) || bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) {
		return ErrPerformanceAccountInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	nodes := 0
	var walk func(int) error
	walk = func(depth int) error {
		if depth > 24 {
			return ErrPerformanceAccountInvalid
		}
		nodes++
		if nodes > 100000 {
			return ErrPerformanceAccountInvalid
		}
		t, e := d.Token()
		if e != nil {
			return ErrPerformanceAccountInvalid
		}
		if delim, ok := t.(json.Delim); ok {
			switch delim {
			case '{':
				seen := map[string]bool{}
				for d.More() {
					k, e := d.Token()
					if e != nil {
						return ErrPerformanceAccountInvalid
					}
					s, ok := k.(string)
					if !ok || seen[s] {
						return ErrPerformanceAccountInvalid
					}
					seen[s] = true
					if e = walk(depth + 1); e != nil {
						return e
					}
				}
				end, e := d.Token()
				if e != nil || end != json.Delim('}') {
					return ErrPerformanceAccountInvalid
				}
			case '[':
				for d.More() {
					if e := walk(depth + 1); e != nil {
						return e
					}
				}
				end, e := d.Token()
				if e != nil || end != json.Delim(']') {
					return ErrPerformanceAccountInvalid
				}
			default:
				return ErrPerformanceAccountInvalid
			}
		}
		return nil
	}
	if walk(1) != nil {
		return ErrPerformanceAccountInvalid
	}
	if _, e := d.Token(); e != io.EOF {
		return ErrPerformanceAccountInvalid
	}
	_, e := accountCanonicalRaw(raw)
	return e
}
func (s *PerformanceAccountService) decode(raw []byte, name string, max int, out any) ([]byte, error) {
	if !s.ready() {
		return nil, ErrPerformanceAccountUnavailable
	}
	if accountRawBudget(raw, max) != nil || s.validator.Validate("#/$defs/"+name, raw) != nil {
		return nil, ErrPerformanceAccountInvalid
	}
	canonical, e := accountCanonicalRaw(raw)
	if e != nil || json.Unmarshal(canonical, out) != nil {
		return nil, ErrPerformanceAccountInvalid
	}
	return canonical, nil
}
func accountFingerprint(kind, tag, period string, request []byte) (string, error) {
	v := map[string]any{"kind": kind, "request": json.RawMessage(request)}
	if tag != "" {
		v["ifMatch"] = tag
	}
	if period != "" {
		v["periodId"] = period
	}
	raw, e := accountCanonical(v)
	if e != nil {
		return "", e
	}
	return accountHashBytes(raw), nil
}
func (s *PerformanceAccountService) DecodePreferences(raw []byte, key, tag string) (ReplacePerformancePreferencesCommand, error) {
	c := ReplacePerformancePreferencesCommand{IdempotencyKey: key, IfMatch: tag}
	if !accountOriginalKey.MatchString(key) || !s.validSchema("PerformancePreferenceTagV1", tag) {
		return c, ErrPerformanceAccountInvalid
	}
	v, e := s.decode(raw, "ReplacePerformancePreferencesRequest", 16384, &c.Request)
	if e != nil {
		return c, e
	}
	if domain.ValidatePerformancePreferenceShape(c.Request.Definition) != nil {
		return c, ErrPerformanceAccountInvalid
	}
	def, e := accountCanonical(c.Request.Definition)
	if e != nil || len(def) > 8192 {
		return c, ErrPerformanceAccountInvalid
	}
	c.CanonicalRequestJSON = v
	c.RequestFingerprint, e = accountFingerprint("dreamecho.commerce.performance_preferences.replace.v1", tag, "", v)
	return c, e
}
func (s *PerformanceAccountService) DecodeGrant(raw []byte, key, tag string) (GrantAccountEntitlementCommand, error) {
	c := GrantAccountEntitlementCommand{IdempotencyKey: key, IfMatch: tag}
	if !accountOriginalKey.MatchString(key) || !s.validSchema("EntityTag", tag) {
		return c, ErrPerformanceAccountInvalid
	}
	v, e := s.decode(raw, "GrantAccountEntitlementRequest", 4096, &c.Request)
	if e != nil {
		return c, e
	}
	if _, e = domain.ParsePerformanceTimestamp(c.Request.ValidFrom); e != nil {
		return c, e
	}
	if _, e = domain.ParsePerformanceTimestamp(c.Request.ValidUntil); e != nil {
		return c, e
	}
	c.CanonicalRequestJSON = v
	c.RequestFingerprint, e = accountFingerprint("dreamecho.commerce.entitlement.grant.v1", tag, "", v)
	return c, e
}
func (s *PerformanceAccountService) DecodeRevoke(raw []byte, period, key string) (RevokeAccountEntitlementCommand, error) {
	c := RevokeAccountEntitlementCommand{PeriodID: period, IdempotencyKey: key}
	if !accountOriginalKey.MatchString(key) || !accountValidID(period, "entitlement_period") {
		return c, ErrPerformanceAccountInvalid
	}
	v, e := s.decode(raw, "RevokeAccountEntitlementRequest", 4096, &c.Request)
	if e != nil {
		return c, e
	}
	c.CanonicalRequestJSON = v
	c.RequestFingerprint, e = accountFingerprint("dreamecho.commerce.entitlement.revoke.v1", "", period, v)
	return c, e
}
func (s *PerformanceAccountService) validSchema(name string, v any) bool {
	return s != nil && s.validator != nil && s.validator.Validate("#/$defs/"+name, accountJSON(v)) == nil
}
func (s *PerformanceAccountService) DecodePreferenceOriginal(raw []byte) (PerformanceAccountOriginalQuery, error) {
	var v struct {
		OperationType      string `json:"operationType"`
		TargetID           string `json:"targetId"`
		IdempotencyKey     string `json:"idempotencyKey"`
		RequestFingerprint string `json:"requestFingerprint"`
		OwnerScopeHash     string `json:"ownerScopeHash"`
	}
	_, e := s.decode(raw, "PerformancePreferenceOriginalReadQueryV1", 4096, &v)
	return PerformanceAccountOriginalQuery{OperationType: v.OperationType, TargetID: v.TargetID, IdempotencyKey: v.IdempotencyKey, RequestFingerprint: v.RequestFingerprint, OwnerScopeHash: v.OwnerScopeHash}, e
}
func (s *PerformanceAccountService) DecodeEntitlementOriginal(raw []byte) (PerformanceAccountOriginalQuery, error) {
	var v struct {
		OperationType      string `json:"operationType"`
		TargetID           string `json:"targetId"`
		IdempotencyKey     string `json:"idempotencyKey"`
		RequestFingerprint string `json:"requestFingerprint"`
		IssuerScopeHash    string `json:"issuerScopeHash"`
	}
	_, e := s.decode(raw, "AccountEntitlementOriginalReadQueryV1", 4096, &v)
	return PerformanceAccountOriginalQuery{OperationType: v.OperationType, TargetID: v.TargetID, IdempotencyKey: v.IdempotencyKey, RequestFingerprint: v.RequestFingerprint, IssuerScopeHash: v.IssuerScopeHash}, e
}
func accountScope(a PerformanceActor, principal string) (string, error) {
	b, e := accountCanonical(map[string]string{"tenantId": a.TenantID, "principalId": principal, "region": a.Region})
	if e != nil {
		return "", e
	}
	return accountHashBytes(b), nil
}
func accountPreferenceMetadata(principal, scope string, revision uint64, definition PerformancePreferenceDefinition, updated *string) (PerformancePreferenceMetadata, error) {
	raw, e := accountCanonical(definition)
	if e != nil || len(raw) > 8192 {
		return PerformancePreferenceMetadata{}, ErrPerformanceAccountInvalid
	}
	m := PerformancePreferenceMetadata{PrincipalID: principal, Revision: revision, ContentHash: accountHashBytes(raw), UpdatedAt: updated, OwnerScopeHash: scope}
	envelope, e := accountCanonical(map[string]any{"contentHash": m.ContentHash, "ownerScopeHash": scope, "principalId": principal, "revision": revision})
	if e != nil {
		return m, e
	}
	m.ETag = `"dreamecho-performance-preferences-` + accountHashBytes(envelope)[7:] + `"`
	return m, nil
}
func accountPreferenceTag(m PerformancePreferenceMetadata) string {
	raw, e := accountCanonical(map[string]any{"contentHash": m.ContentHash, "ownerScopeHash": m.OwnerScopeHash, "principalId": m.PrincipalID, "revision": m.Revision})
	if e != nil {
		return ""
	}
	return `"dreamecho-performance-preferences-` + accountHashBytes(raw)[7:] + `"`
}
func accountPolicyTag(p PerformancePolicyReference) string {
	if !accountValidID(p.PolicyID, "policy") || p.Revision == 0 || p.Revision > domain.MaxPerformanceAccountCounter || !accountHash.MatchString(p.ContentHash) {
		return ""
	}
	raw, e := accountCanonical(p)
	if e != nil {
		return ""
	}
	return `"dreamecho-performance-policy-` + accountHashBytes(raw)[7:] + `"`
}
func accountTypedResponseMatches(v any, raw []byte) bool {
	typed, e := accountCanonical(v)
	return e == nil && bytes.Equal(typed, raw)
}
func accountPreferenceMetadataValid(m PerformancePreferenceMetadata) bool {
	if m.ETag != accountPreferenceTag(m) {
		return false
	}
	if m.Revision == 0 {
		empty := PerformancePreferenceDefinition{SchemaVersion: "1", OfferSelections: []PerformanceOfferSelection{}}
		expected, e := accountPreferenceMetadata(m.PrincipalID, m.OwnerScopeHash, 0, empty, nil)
		return e == nil && bytes.Equal(accountJSON(m), accountJSON(expected))
	}
	return true
}
