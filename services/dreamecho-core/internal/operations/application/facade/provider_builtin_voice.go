package facade

import (
	"context"
	"encoding/json"

	asset "dreamecho.local/core/internal/asset/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

// Only the real committed-delivery authority can create this witness. A source
// body, speaker, World ID or provider voice key supplied by a client is not one.
type ProviderBuiltinVoiceCueAuthority struct{ Execution *PlayerMediaExecutionService }

func (a *ProviderBuiltinVoiceCueAuthority) LocateBuiltinVoiceCue(ctx context.Context, sub identity.Subject, q asset.ProviderBuiltinVoiceCue) (asset.Scope, error) {
	if a == nil || a.Execution == nil || a.Execution.ready() != nil {
		return asset.Scope{}, ErrPlayerMediaUnavailable
	}
	v, e := a.Execution.config.Source.Locate(ctx, sub, q.SourceRunID)
	return asset.Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, InstanceID: v.InstanceID, BranchID: v.BranchID}, e
}
func (a *ProviderBuiltinVoiceCueAuthority) CurrentBuiltinVoiceCue(ctx context.Context, v asset.Scope, q asset.ProviderBuiltinVoiceCue) (asset.ProviderBuiltinVoiceCueWitness, error) {
	var out asset.ProviderBuiltinVoiceCueWitness
	if a == nil || a.Execution == nil || a.Execution.ready() != nil {
		return out, ErrPlayerMediaUnavailable
	}
	source, e := a.Execution.config.Source.Current(ctx, Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, InstanceID: v.InstanceID, BranchID: v.BranchID}, PlayerMediaSelector{SourceRunID: q.SourceRunID, PlanID: q.PlanID, DeliveryHash: q.DeliveryHash, DialogueCueID: q.DialogueCueID, SpeakerCharacterID: q.SpeakerCharacterID})
	if e != nil {
		return out, e
	}
	world := map[string]any{"instanceId": source.Scope.InstanceID, "branchId": source.Scope.BranchID, "source": json.RawMessage(source.DeliverySource), "sourceManifest": json.RawMessage(source.SourceManifest), "sourceRunId": source.Selector.SourceRunID, "turnId": source.TurnID, "planId": source.Selector.PlanID, "deliveryHash": source.Selector.DeliveryHash, "approvedCueId": source.Selector.DialogueCueID, "speakerCharacterId": source.Selector.SpeakerCharacterID, "textHash": source.TextHash}
	raw, e := canonical(mustPolicyJSON(world))
	if e != nil {
		return out, e
	}
	return asset.ProviderBuiltinVoiceCueWitness{Scope: v, Source: q, Locale: source.Locale, WorldDelivery: raw, ValidUntil: source.ValidUntil}, nil
}

type playerMediaVoiceRegistryInspector interface {
	CheckPlayerMediaVoiceRegistry(context.Context, domain.Scope, string, domain.PlayerMediaRegistry) error
}

func requirePlayerMediaVoiceRegistry(ctx context.Context, store ports.PlayerMediaExecutionStore, v Scope, voice domain.PlayerMediaVoice, registry PlayerMediaRegistry) error {
	if voice.ProviderProfileKey != registry.ProviderProfileKey {
		return ErrPlayerMediaUnavailable
	}
	if inspect, ok := store.(playerMediaVoiceRegistryInspector); ok {
		return inspect.CheckPlayerMediaVoiceRegistry(ctx, v, voice.GrantID, registry)
	}
	// Legacy stores can read only their original sample table. The built-in
	// record adapter is explicitly composed with the checked registry port.
	return nil
}
