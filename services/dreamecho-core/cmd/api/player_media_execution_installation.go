package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"regexp"
	"time"

	assetLocal "dreamecho.local/core/internal/asset/adapters/local"
	assetDB "dreamecho.local/core/internal/asset/adapters/postgres"
	asset "dreamecho.local/core/internal/asset/application/facade"
	operationsDB "dreamecho.local/core/internal/operations/adapters/postgres"
	"dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
)

type playerMediaExecutionConfiguration struct {
	Enabled                    bool
	WorkerID, Endpoint, Bearer string
	SigningKey                 []byte
}

var errPlayerMediaConfiguration = errors.New("explicit complete PLAYER TTS configuration required")

func loadPlayerMediaExecutionConfiguration(get func(string) string) (playerMediaExecutionConfiguration, error) {
	var c playerMediaExecutionConfiguration
	if get == nil {
		return c, errPlayerMediaConfiguration
	}
	flag, worker, endpoint, bearer, key := get("DREAMECHO_DEVELOPMENT_PLAYER_TTS"), get("DREAMECHO_PLAYER_TTS_WORKER_ID"), get("DREAMECHO_PLAYER_TTS_RUNTIME_ENDPOINT"), get("DREAMECHO_PLAYER_TTS_SERVICE_BEARER"), get("DREAMECHO_PLAYER_TTS_SIGNING_KEY_BASE64")
	if flag == "" {
		if worker != "" || endpoint != "" || bearer != "" || key != "" {
			return c, errPlayerMediaConfiguration
		}
		return c, nil
	}
	decoded, e := base64.RawStdEncoding.Strict().DecodeString(key)
	if flag != "1" || get("DREAMECHO_MODE") != "development-loopback" || get("DREAMECHO_MEDIA_ENABLED") != "1" || !regexp.MustCompile(`^de_worker_[0-9a-hjkmnp-tv-z]{26}$`).MatchString(worker) || e != nil || len(decoded) < 32 || len(decoded) > 64 || len(bearer) < 32 || len(bearer) > 4096 {
		return c, errPlayerMediaConfiguration
	}
	return playerMediaExecutionConfiguration{Enabled: true, WorkerID: worker, Endpoint: endpoint, Bearer: bearer, SigningKey: decoded}, nil
}

type playerMediaExecutionInstallation struct {
	Service *core.PlayerMediaExecutionService
	runtime *runtimebridge.PlayerMediaRuntimeClient
	cancel  context.CancelFunc
}

func (p *playerMediaExecutionInstallation) Close() {
	if p == nil {
		return
	}
	p.cancel()
	p.runtime.Close()
}
func newPlayerMediaExecutionInstallation(ctx context.Context, c playerMediaExecutionConfiguration, pc core.PublicCoreConfig, validator *wire.Validator, objects *assetLocal.Store, stageRootKey []byte, namespace core.Scope) (*playerMediaExecutionInstallation, error) {
	if !c.Enabled {
		return nil, nil
	}
	if objects == nil || pc.UnitOfWork == nil || pc.Coordinator == nil || pc.Identity == nil || len(stageRootKey) < 32 {
		return nil, errPlayerMediaConfiguration
	}
	runtime, e := runtimebridge.NewPlayerMediaRuntimeClient(runtimebridge.ClientConfig{Endpoint: c.Endpoint, ServiceBearer: c.Bearer, DevelopmentLoopback: true, Timeout: 80 * time.Second}, validator)
	if e != nil {
		return nil, errPlayerMediaConfiguration
	}
	mac := hmac.New(sha256.New, stageRootKey)
	_, _ = mac.Write([]byte("dreamecho.player_media.stage.v1"))
	generated, e := asset.NewGeneratedService(objects, assetDB.NewRepository(), validator, mac.Sum(nil))
	if e != nil {
		runtime.Close()
		return nil, e
	}
	source := &core.PlayerMediaCommittedSource{Coordinator: pc.Coordinator, Validator: validator}
	store := operationsDB.NewProviderBuiltinVoiceExecutionStore(operationsDB.NewPlayerMediaExecutionStore(c.WorkerID))
	funding := &core.PlayerMediaExistingFunding{Customer: pc.CustomerPerformance, Quotes: pc.PerformanceQuotes, Operations: pc.PerformanceOperations, Sources: pc.GenerationSources, Coordinator: pc.Coordinator, Validator: validator, FixtureBenefits: pc.PerformanceQuoteFixtureBenefits, Negative: &core.PlayerMediaNoSendExclusion{Store: store, Source: source}}
	service, e := core.NewPlayerMediaExecutionService(core.PlayerMediaExecutionConfig{Enabled: true, AdmissionUnitOfWork: pc.UnitOfWork, WorkerUnitOfWork: pc.UnitOfWork, Store: store, Identity: pc.Identity, Source: source, Policies: funding, Funding: funding, Assets: &core.PlayerMediaAssetBridge{Service: generated}, Runtime: runtime, Validator: validator, SigningKey: c.SigningKey, WorkerID: c.WorkerID, LeaseDuration: 90 * time.Second, Now: time.Now})
	if e != nil {
		runtime.Close()
		return nil, e
	}
	worker, cancel := context.WithCancel(ctx)
	p := &playerMediaExecutionInstallation{Service: service, runtime: runtime, cancel: cancel}
	// One local runner, no route fallback or automatic second purchase. Durable
	// metadata discovery restores work after a Core process restart.
	go func() {
		timer := time.NewTicker(3 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-worker.Done():
				return
			case <-timer.C:
				_ = service.RunPending(worker, namespace, 1)
			}
		}
	}()
	return p, nil
}
