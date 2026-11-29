package main

import (
	"context"
	"errors"
	"time"

	assetDB "dreamecho.local/core/internal/asset/adapters/postgres"
	asset "dreamecho.local/core/internal/asset/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
)

// Explicit optional configuration: real supplier catalogues/licences and TTS
// authorizations are provisioned separately. This never creates a sample asset.
func providerBuiltinVoiceEnabled(get func(string) string, mediaEnabled bool) (bool, error) {
	v := get("DREAMECHO_PROVIDER_BUILTIN_VOICES")
	if v == "" {
		return false, nil
	}
	if v != "1" || !mediaEnabled {
		return false, errors.New("explicit media configuration required for provider builtin voices")
	}
	return true, nil
}
func newProviderBuiltinVoiceService(enabled bool, pc core.PublicCoreConfig, tts *core.PlayerMediaExecutionService, validator *wire.Validator, uow *assetDB.UnitOfWork) (*asset.ProviderBuiltinVoiceService, error) {
	if !enabled {
		return nil, nil
	}
	var cues asset.ProviderBuiltinVoiceCueAuthority
	if tts != nil {
		cues = &core.ProviderBuiltinVoiceCueAuthority{Execution: tts}
	}
	return asset.NewProviderBuiltinVoiceService(asset.ProviderBuiltinVoiceConfig{Enabled: true, UnitOfWork: uow, Repository: assetDB.NewProviderBuiltinVoiceRepository(), Identity: pc.Identity, Validator: validator, Cues: cues, Now: time.Now, Authority: func(ctx context.Context, v asset.Scope) error {
		return pc.Coordinator.CheckInspectionAuthority(ctx, core.Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, InstanceID: v.InstanceID, BranchID: v.BranchID})
	}})
}
