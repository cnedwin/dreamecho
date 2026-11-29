package domain

import "errors"

// These are logical capabilities and customer modes, never provider credentials.
type PerformanceCapabilityKey string
type ExperienceModeKey string

const (
	PerformanceChatText          PerformanceCapabilityKey = "chat_text"
	PerformanceChatTTS           PerformanceCapabilityKey = "chat_tts"
	PerformanceStoryImage        PerformanceCapabilityKey = "story_image"
	PerformanceStoryVideo        PerformanceCapabilityKey = "story_video"
	PerformanceUGCText           PerformanceCapabilityKey = "ugc_text"
	PerformanceUGCTags           PerformanceCapabilityKey = "ugc_tags"
	PerformanceUGCImage          PerformanceCapabilityKey = "ugc_image"
	PerformanceUGCVideo          PerformanceCapabilityKey = "ugc_video"
	PerformanceVoiceClone        PerformanceCapabilityKey = "voice_clone"
	PerformanceDirectorText      PerformanceCapabilityKey = "director_text"
	PerformanceMemoryExtract     PerformanceCapabilityKey = "memory_extract"
	PerformanceMemoryConsolidate PerformanceCapabilityKey = "memory_consolidate"
	PerformanceEmbedding         PerformanceCapabilityKey = "embedding"
	PerformanceModeration        PerformanceCapabilityKey = "moderation"
	ExperienceQuickChat          ExperienceModeKey        = "quick_chat"
	ExperienceDeepStory          ExperienceModeKey        = "deep_story"
	ExperienceSoulMate           ExperienceModeKey        = "soul_mate"
	MaxPerformancePolicyBytes                             = 262144
)

var (
	ErrPerformancePolicyInvalid    = errors.New("invalid performance policy")
	ErrPerformancePolicyBudget     = errors.New("performance policy body budget exceeded")
	ErrPerformanceRouteUnavailable = errors.New("performance route unavailable")
	ErrPerformanceModeUnavailable  = errors.New("performance mode unavailable")
	ErrPerformanceOfferUnavailable = errors.New("performance offer unavailable")
	ErrPerformanceBudgetExhausted  = errors.New("original performance dispatch budget exhausted")
	ErrPerformanceFallbackUnsafe   = errors.New("original performance attempt cannot be retried")
)

type PerformanceLabelV1 struct {
	EN string `json:"en"`
	ZH string `json:"zh"`
}
type PerformanceModelV1 struct {
	Key                        string                   `json:"key"`
	Capability                 PerformanceCapabilityKey `json:"capability"`
	Label                      PerformanceLabelV1       `json:"label"`
	ProviderProfileKey         string                   `json:"providerProfileKey"`
	ProviderModelKey           string                   `json:"providerModelKey"`
	Enabled                    bool                     `json:"enabled"`
	ProviderCostUpperBound     string                   `json:"providerCostUpperBound"`
	ProviderCostCurrency       string                   `json:"providerCostCurrency"`
	MaxInputTokens             uint64                   `json:"maxInputTokens"`
	MaxOutputTokens            uint64                   `json:"maxOutputTokens"`
	RequestTimeoutMs           uint64                   `json:"requestTimeoutMs"`
	PersonaLearningPolicy      string                   `json:"personaLearningPolicy,omitempty"`
	RelationshipLearningPolicy string                   `json:"relationshipLearningPolicy,omitempty"`
}
type PerformanceRouteV1 struct {
	Key                     string                   `json:"key"`
	Capability              PerformanceCapabilityKey `json:"capability"`
	PrimaryModelKey         string                   `json:"primaryModelKey"`
	BackupModelKeys         []string                 `json:"backupModelKeys"`
	KnownFailureMaxAttempts uint64                   `json:"knownFailureMaxAttempts"`
	FailureThreshold        uint64                   `json:"failureThreshold"`
	FailureWindowSeconds    uint64                   `json:"failureWindowSeconds"`
	CooldownSeconds         uint64                   `json:"cooldownSeconds"`
	HalfOpenLeaseSeconds    uint64                   `json:"halfOpenLeaseSeconds"`
	RetryBackoffMs          uint64                   `json:"retryBackoffMs"`
	OperationDeadlineMs     uint64                   `json:"operationDeadlineMs"`
}
type PerformanceQuotaPolicyV1 struct {
	Key              string                   `json:"key"`
	Capability       PerformanceCapabilityKey `json:"capability"`
	Scope            string                   `json:"scope"`
	ModeKey          *ExperienceModeKey       `json:"modeKey"`
	OfferKey         *string                  `json:"offerKey"`
	DailyHardLimit   *uint64                  `json:"dailyHardLimit"`
	MonthlyHardLimit *uint64                  `json:"monthlyHardLimit"`
	DailyFreeLimit   *uint64                  `json:"dailyFreeLimit"`
	MonthlyFreeLimit *uint64                  `json:"monthlyFreeLimit"`
}
type PerformanceOfferV1 struct {
	Key               string                   `json:"key"`
	Capability        PerformanceCapabilityKey `json:"capability"`
	Label             PerformanceLabelV1       `json:"label"`
	RouteKey          string                   `json:"routeKey"`
	Enabled           bool                     `json:"enabled"`
	UserSelectable    bool                     `json:"userSelectable"`
	FixedDiamondUnits string                   `json:"fixedDiamondUnits"`
	RequiredModeKeys  []ExperienceModeKey      `json:"requiredModeKeys"`
	QuotaPolicyKeys   []string                 `json:"quotaPolicyKeys"`
}
type ExperienceModeV1 struct {
	Key                 ExperienceModeKey  `json:"key"`
	Label               PerformanceLabelV1 `json:"label"`
	Enabled             bool               `json:"enabled"`
	DefaultTextOfferKey *string            `json:"defaultTextOfferKey"`
	DefaultTtsOfferKey  *string            `json:"defaultTtsOfferKey"`
	TextOfferKeys       []string           `json:"textOfferKeys"`
	TtsOfferKeys        []string           `json:"ttsOfferKeys"`
}
type SubscriptionOfferPriceV1 struct {
	Currency        string `json:"currency"`
	MinorUnits      string `json:"minorUnits"`
	BillingInterval string `json:"billingInterval"`
}
type SubscriptionOfferV1 struct {
	Key             string                   `json:"key"`
	Label           PerformanceLabelV1       `json:"label"`
	Enabled         bool                     `json:"enabled"`
	GrantedModeKeys []ExperienceModeKey      `json:"grantedModeKeys"`
	QuotaPolicyKeys []string                 `json:"quotaPolicyKeys"`
	Price           SubscriptionOfferPriceV1 `json:"price"`
}
type PerformanceQuotaCalendarV1 struct {
	Timezone          string `json:"timezone"`
	MonthKind         string `json:"monthKind"`
	CounterSettlement string `json:"counterSettlement"`
}
type PerformancePolicyDefinitionV1 struct {
	SchemaVersion string                     `json:"schemaVersion"`
	Models        []PerformanceModelV1       `json:"models"`
	Routes        []PerformanceRouteV1       `json:"routes"`
	Offers        []PerformanceOfferV1       `json:"offers"`
	Modes         []ExperienceModeV1         `json:"modes"`
	Subscriptions []SubscriptionOfferV1      `json:"subscriptions"`
	QuotaPolicies []PerformanceQuotaPolicyV1 `json:"quotaPolicies"`
	QuotaCalendar PerformanceQuotaCalendarV1 `json:"quotaCalendar"`
}

// PerformancePolicy owns a detached validated definition. It grants no account,
// provider, subscription, dispatch, wallet or quota authority by itself.
type PerformancePolicy struct{ definition PerformancePolicyDefinitionV1 }

func NewPerformancePolicy(definition PerformancePolicyDefinitionV1) (*PerformancePolicy, error) {
	if err := ValidatePerformancePolicyDefinitionV1(definition); err != nil {
		return nil, err
	}
	return &PerformancePolicy{definition: clonePerformancePolicy(definition)}, nil
}
func (p *PerformancePolicy) Definition() PerformancePolicyDefinitionV1 {
	if p == nil {
		return PerformancePolicyDefinitionV1{}
	}
	return clonePerformancePolicy(p.definition)
}
func clonePerformancePointer[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
func clonePerformanceQuota(q PerformanceQuotaPolicyV1) PerformanceQuotaPolicyV1 {
	q.ModeKey = clonePerformancePointer(q.ModeKey)
	q.OfferKey = clonePerformancePointer(q.OfferKey)
	q.DailyHardLimit = clonePerformancePointer(q.DailyHardLimit)
	q.MonthlyHardLimit = clonePerformancePointer(q.MonthlyHardLimit)
	q.DailyFreeLimit = clonePerformancePointer(q.DailyFreeLimit)
	q.MonthlyFreeLimit = clonePerformancePointer(q.MonthlyFreeLimit)
	return q
}
func clonePerformanceOffer(o PerformanceOfferV1) PerformanceOfferV1 {
	o.RequiredModeKeys = append([]ExperienceModeKey{}, o.RequiredModeKeys...)
	o.QuotaPolicyKeys = append([]string{}, o.QuotaPolicyKeys...)
	return o
}
func clonePerformanceRoute(r PerformanceRouteV1) PerformanceRouteV1 {
	r.BackupModelKeys = append([]string{}, r.BackupModelKeys...)
	return r
}
func clonePerformancePolicy(d PerformancePolicyDefinitionV1) PerformancePolicyDefinitionV1 {
	d.Models = append([]PerformanceModelV1{}, d.Models...)
	d.Routes = append([]PerformanceRouteV1{}, d.Routes...)
	for i := range d.Routes {
		d.Routes[i] = clonePerformanceRoute(d.Routes[i])
	}
	d.Offers = append([]PerformanceOfferV1{}, d.Offers...)
	for i := range d.Offers {
		d.Offers[i] = clonePerformanceOffer(d.Offers[i])
	}
	d.Modes = append([]ExperienceModeV1{}, d.Modes...)
	for i := range d.Modes {
		m := &d.Modes[i]
		m.DefaultTextOfferKey = clonePerformancePointer(m.DefaultTextOfferKey)
		m.DefaultTtsOfferKey = clonePerformancePointer(m.DefaultTtsOfferKey)
		m.TextOfferKeys = append([]string{}, m.TextOfferKeys...)
		m.TtsOfferKeys = append([]string{}, m.TtsOfferKeys...)
	}
	d.Subscriptions = append([]SubscriptionOfferV1{}, d.Subscriptions...)
	for i := range d.Subscriptions {
		s := &d.Subscriptions[i]
		s.GrantedModeKeys = append([]ExperienceModeKey{}, s.GrantedModeKeys...)
		s.QuotaPolicyKeys = append([]string{}, s.QuotaPolicyKeys...)
	}
	d.QuotaPolicies = append([]PerformanceQuotaPolicyV1{}, d.QuotaPolicies...)
	for i := range d.QuotaPolicies {
		d.QuotaPolicies[i] = clonePerformanceQuota(d.QuotaPolicies[i])
	}
	return d
}
