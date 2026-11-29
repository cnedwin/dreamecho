package domain

import (
	"encoding/json"
	"strings"
)

func ValidatePerformanceChargeActor(a PerformanceChargeActor) error {
	if !performanceAccountValidID(a.TenantID, "tenant") || !performanceAccountValidID(a.PrincipalID, "principal") || !performanceAccountText(a.Region, 64, false) || a.AuthorizationVersion == 0 || a.AuthorizationVersion > MaxPerformanceAccountCounter || a.SessionEpoch > MaxPerformanceAccountCounter || (a.RequiredRole != "PLAYER" && a.RequiredRole != "AUTHOR") {
		return ErrPerformanceQuoteInvalid
	}
	if (a.InstanceID == "") != (a.BranchID == "") {
		return ErrPerformanceQuoteInvalid
	}
	if a.InstanceID != "" && (!performanceAccountValidID(a.InstanceID, "instance") || !performanceAccountValidID(a.BranchID, "branch")) {
		return ErrPerformanceQuoteInvalid
	}
	switch a.Intent {
	case "account_view":
		if a.PurposeKind != "" || a.InstanceID != "" {
			return ErrPerformanceQuoteInvalid
		}
	case "quote_original":
		if a.PurposeKind != "" || (a.RequiredRole == "AUTHOR" && a.InstanceID != "") {
			return ErrPerformanceQuoteInvalid
		}
	case "quote_create":
		if a.RequiredRole == "AUTHOR" {
			if a.PurposeKind != "account_generation" || a.InstanceID != "" {
				return ErrPerformanceQuoteInvalid
			}
		} else if (a.PurposeKind != "world_turn" && a.PurposeKind != "world_derivative") || a.InstanceID == "" {
			return ErrPerformanceQuoteInvalid
		}
	default:
		return ErrPerformanceQuoteInvalid
	}
	return nil
}

func PerformanceQuoteTaskPurpose(t PerformanceQuoteTask) (kind, branch, locale string, err error) {
	var p struct {
		Kind     string `json:"kind"`
		BranchID string `json:"branchId"`
		Locale   string `json:"locale"`
	}
	if json.Unmarshal(t.Purpose, &p) != nil || p.Kind == "" || !performanceAccountText(p.Locale, 64, false) {
		return "", "", "", ErrPerformanceQuoteInvalid
	}
	return p.Kind, p.BranchID, p.Locale, nil
}
func validPerformanceQuoteSelection(s PerformanceOfferSelection) bool {
	if !performanceAccountKey.MatchString(s.OfferKey) {
		return false
	}
	switch s.Capability {
	case "chat_text", "chat_tts":
		return s.ModeKey != nil && validPerformanceMode(*s.ModeKey)
	case "story_image", "story_video":
		return s.ModeKey == nil || validPerformanceMode(*s.ModeKey)
	case "ugc_text", "ugc_tags", "ugc_image", "ugc_video", "voice_clone":
		return s.ModeKey == nil
	default:
		return false
	}
}
func ValidatePerformanceQuoteTask(t PerformanceQuoteTask, role string) error {
	if t.Quantity != 1 || !performanceAccountHash.MatchString(t.InputHash) || t.InputCanonicalBytes < 1 || t.InputCanonicalBytes > 262144 || len(t.Purpose) == 0 || len(t.Purpose) > 8192 || len(t.Parameters) == 0 || len(t.Parameters) > 8192 {
		return ErrPerformanceQuoteInvalid
	}
	if !validPerformanceQuoteSelection(t.Selection) {
		return ErrPerformanceQuoteInvalid
	}
	kind, branch, _, e := PerformanceQuoteTaskPurpose(t)
	if e != nil {
		return e
	}
	var p struct {
		Kind string `json:"kind"`
	}
	if json.Unmarshal(t.Parameters, &p) != nil {
		return ErrPerformanceQuoteInvalid
	}
	c := t.Selection.Capability
	if role == "PLAYER" {
		if !performanceAccountValidID(branch, "branch") {
			return ErrPerformanceQuoteInvalid
		}
		if kind == "world_turn" {
			if c != "chat_text" || p.Kind != "text" {
				return ErrPerformanceQuoteInvalid
			}
		} else if kind == "world_derivative" {
			if c != "chat_tts" && c != "story_image" && c != "story_video" {
				return ErrPerformanceQuoteInvalid
			}
		} else {
			return ErrPerformanceQuoteInvalid
		}
	} else if role == "AUTHOR" {
		if kind != "account_generation" || branch != "" || (!strings.HasPrefix(c, "ugc_") && c != "voice_clone") {
			return ErrPerformanceQuoteInvalid
		}
	} else {
		return ErrPerformanceQuoteInvalid
	}
	want := map[string]string{"chat_text": "text", "chat_tts": "speech", "story_image": "image", "story_video": "video", "ugc_text": "text", "ugc_tags": "tags", "ugc_image": "image", "ugc_video": "video", "voice_clone": "voice_clone"}[c]
	if want == "" || p.Kind != want {
		return ErrPerformanceQuoteInvalid
	}
	return nil
}

func ClonePerformanceQuoteTask(v PerformanceQuoteTask) PerformanceQuoteTask {
	v.Purpose = append(json.RawMessage{}, v.Purpose...)
	v.Parameters = append(json.RawMessage{}, v.Parameters...)
	v.Selection.ModeKey = cloneAccountPointer(v.Selection.ModeKey)
	return v
}
func cloneQuoteRule(q PerformanceQuotaSnapshot) PerformanceQuotaSnapshot {
	q.ModeKey = cloneAccountPointer(q.ModeKey)
	q.OfferKey = cloneAccountPointer(q.OfferKey)
	q.DailyHardLimit = cloneAccountPointer(q.DailyHardLimit)
	q.MonthlyHardLimit = cloneAccountPointer(q.MonthlyHardLimit)
	q.DailyFreeLimit = cloneAccountPointer(q.DailyFreeLimit)
	q.MonthlyFreeLimit = cloneAccountPointer(q.MonthlyFreeLimit)
	return q
}
