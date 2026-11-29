package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	assetLocal "dreamecho.local/core/internal/asset/adapters/local"
	video "dreamecho.local/core/internal/asset/adapters/videoprobe"
	asset "dreamecho.local/core/internal/asset/application/facade"
	assetPorts "dreamecho.local/core/internal/asset/ports"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	operationsDB "dreamecho.local/core/internal/operations/adapters/postgres"
	"dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"github.com/jackc/pgx/v5/pgxpool"
)

type imageVideoExecutionConfiguration struct {
	Enabled                                                       bool
	WorkerID, Endpoint, Bearer, DatabaseURL, ProbePath, ProbeHash string
	SigningKey                                                    []byte
	ResolutionConfigurationJSON                                   string
}

var errImageVideoConfiguration = errors.New("complete independently registered image/video execution configuration required")

// This executable is the existing loopback development host. Production
// applications compose the same facade with their explicit mTLS Runtime client.
func loadImageVideoExecutionConfiguration(get func(string) string) (imageVideoExecutionConfiguration, error) {
	var c imageVideoExecutionConfiguration
	if get == nil {
		return c, errImageVideoConfiguration
	}
	names := []string{"DREAMECHO_IMAGE_VIDEO_WORKER_ID", "DREAMECHO_IMAGE_VIDEO_RUNTIME_ENDPOINT", "DREAMECHO_IMAGE_VIDEO_SERVICE_BEARER", "DREAMECHO_IMAGE_VIDEO_DATABASE_URL", "DREAMECHO_IMAGE_VIDEO_PROBE_PATH", "DREAMECHO_IMAGE_VIDEO_PROBE_SHA256", "DREAMECHO_IMAGE_VIDEO_SIGNING_KEY_BASE64", "DREAMECHO_IMAGE_VIDEO_EXECUTION_AUDIT_JSON"}
	v := make([]string, len(names))
	for i, n := range names {
		v[i] = get(n)
	}
	if get("DREAMECHO_DEVELOPMENT_IMAGE_VIDEO") == "" {
		for _, x := range v {
			if x != "" {
				return c, errImageVideoConfiguration
			}
		}
		return c, nil
	}
	k, e := base64.RawStdEncoding.Strict().DecodeString(v[6])
	if get("DREAMECHO_DEVELOPMENT_IMAGE_VIDEO") != "1" || get("DREAMECHO_MODE") != "development-loopback" || get("DREAMECHO_MEDIA_ENABLED") != "1" || runtime.GOOS != "windows" || !domain.ValidPerformancePolicyID(v[0], "worker") || v[1] == "" || len(v[2]) < 32 || len(v[2]) > 4096 || strings.ContainsAny(v[2], "\r\n") || v[3] == "" || e != nil || len(k) < 32 || len(k) > 64 || (v[4] == "") != (v[5] == "") {
		return c, errImageVideoConfiguration
	}
	return imageVideoExecutionConfiguration{Enabled: true, WorkerID: v[0], Endpoint: v[1], Bearer: v[2], DatabaseURL: v[3], ProbePath: v[4], ProbeHash: v[5], SigningKey: k, ResolutionConfigurationJSON: v[7]}, nil
}

type imageVideoExecutionInstallation struct {
	Service    *core.ImageVideoExecutionService
	runtime    *runtimebridge.ImageVideoRuntimeClient
	resolution *runtimebridge.CapabilityResolutionRegistry
	pool       *pgxpool.Pool
	cancel     context.CancelFunc
	done       <-chan struct{}
}

func (p *imageVideoExecutionInstallation) Close() {
	if p != nil {
		p.cancel()
		<-p.done
		p.runtime.Close()
		p.resolution.Close()
		p.pool.Close()
	}
}

func imageVideoDrainScopes(primary core.Scope, additional ...core.Scope) ([]core.Scope, error) {
	valid := func(s core.Scope) bool {
		return s.TenantID != "" && s.PrincipalID != "" && s.Region != "" && s.InstanceID == "" && s.BranchID == ""
	}
	if !valid(primary) || len(additional) > 1 {
		return nil, errImageVideoConfiguration
	}
	scopes := []core.Scope{primary}
	for _, s := range additional {
		if s == (core.Scope{}) {
			continue
		}
		if !valid(s) || s.TenantID != primary.TenantID || s.Region != primary.Region || s.PrincipalID == primary.PrincipalID {
			return nil, errImageVideoConfiguration
		}
		scopes = append(scopes, s)
	}
	return scopes, nil
}

func newImageVideoExecutionInstallation(ctx context.Context, c imageVideoExecutionConfiguration, pc core.PublicCoreConfig, validator *wire.Validator, objects *assetLocal.Store, stageRootKey []byte, namespace core.Scope, expected domain.Attachment, additionalNamespaces ...core.Scope) (*imageVideoExecutionInstallation, error) {
	if !c.Enabled {
		return nil, nil
	}
	namespaces, e := imageVideoDrainScopes(namespace, additionalNamespaces...)
	if e != nil {
		return nil, e
	}
	if objects == nil || pc.UnitOfWork == nil || pc.Coordinator == nil || pc.Identity == nil || pc.GenerationSources == nil || len(stageRootKey) < 32 {
		return nil, errImageVideoConfiguration
	}
	parsed, e := pgxpool.ParseConfig(c.DatabaseURL)
	if e != nil {
		return nil, errImageVideoConfiguration
	}
	parsed.MaxConns = 4
	parsed.MinConns = 1
	pool, e := pgxpool.NewWithConfig(ctx, parsed)
	if e != nil {
		return nil, errImageVideoConfiguration
	}
	installed := false
	defer func() {
		if !installed {
			pool.Close()
		}
	}()
	if e = composition.ValidateApplicationConnection(ctx, pool); e != nil {
		return nil, errImageVideoConfiguration
	}
	var safe bool
	e = pool.QueryRow(ctx, `SELECT current_database()=$1 AND(SELECT oid FROM pg_database WHERE datname=current_database())=$2 AND pg_postmaster_start_time()=$3 AND NOT pg_is_in_recovery()AND session_user::text=$4 AND dreamecho_operations.author_execution_login_safe(session_user,false)`, expected.DatabaseName, expected.DatabaseOID, expected.PostmasterStartedAt, parsed.ConnConfig.User).Scan(&safe)
	if e != nil || !safe {
		return nil, errImageVideoConfiguration
	}
	manager, e := platform.NewManager(pool, platform.DefaultOptions())
	if e != nil {
		return nil, e
	}
	r, e := runtimebridge.NewImageVideoRuntimeClient(runtimebridge.ClientConfig{Endpoint: c.Endpoint, ServiceBearer: c.Bearer, DevelopmentLoopback: true, Timeout: 80 * time.Second}, validator)
	if e != nil {
		return nil, e
	}
	defer func() {
		if !installed {
			r.Close()
		}
	}()
	mac := hmac.New(sha256.New, stageRootKey)
	_, _ = mac.Write([]byte("dreamecho.generated_visual.stage.v2"))
	var probe assetPorts.ImageVideoActualProbe
	if c.ProbePath != "" {
		probe, e = video.New(video.Config{ExecutablePath: c.ProbePath, ExecutableHash: c.ProbeHash, Timeout: 10 * time.Second})
		if e != nil {
			return nil, e
		}
	}
	stages, e := asset.NewImageVideoAssetStageService(objects, probe, mac.Sum(nil))
	if e != nil {
		return nil, e
	}
	store, e := operationsDB.NewImageVideoExecutionStore(c.WorkerID, validator)
	if e != nil {
		return nil, e
	}
	var resolution *runtimebridge.CapabilityResolutionRegistry
	if c.ResolutionConfigurationJSON != "" {
		var configs []runtimebridge.CapabilityResolutionConfig
		if validator.Validate("#/$defs/CapabilityExecutionResolutionRegistryV2", []byte(c.ResolutionConfigurationJSON)) != nil || json.Unmarshal([]byte(c.ResolutionConfigurationJSON), &configs) != nil {
			return nil, errImageVideoConfiguration
		}
		resolution, e = runtimebridge.NewCapabilityResolutionRegistry(configs, validator, func(ctx context.Context, reference string, generation uint64) (string, error) {
			if e := ctx.Err(); e != nil {
				return "", e
			}
			if !strings.HasPrefix(reference, "env:DREAMECHO_EXECUTION_AUDIT_") {
				return "", errImageVideoConfiguration
			}
			name := strings.TrimPrefix(reference, "env:")
			actual, e := strconv.ParseUint(os.Getenv(name+"_GENERATION"), 10, 64)
			if e != nil || actual != generation {
				return "", errImageVideoConfiguration
			}
			return os.Getenv(name), nil
		})
		if e != nil {
			return nil, e
		}
		defer func() {
			if !installed {
				resolution.Close()
			}
		}()
	}
	source := &core.ImageVideoExistingSource{Coordinator: pc.Coordinator, Sources: pc.GenerationSources, Projections: content.NewAuthorEditorProjectionService(contentDB.NewGenerationStore(), validator), CreatorTargets: composition.AuthoringAssetTargetAuthority(pc.Content, pc.Characters), Validator: validator}
	funding := &core.ImageVideoExistingFunding{Customer: pc.CustomerPerformance, Quotes: pc.PerformanceQuotes, Operations: pc.PerformanceOperations, Sources: pc.GenerationSources, Coordinator: pc.Coordinator, Registry: store, Source: source, Validator: validator, FixtureBenefits: pc.PerformanceQuoteFixtureBenefits}
	workerUnitOfWork := operationsDB.NewUnitOfWork(manager)
	// Admission must use the independently registered execution login while
	// retaining the authenticated caller's before/after authorization checks.
	admissionUnitOfWork := composition.NewGuardedUnitOfWork(workerUnitOfWork, pc.Identity, time.Now)
	service, e := core.NewImageVideoExecutionService(core.ImageVideoExecutionConfig{Enabled: true, AdmissionUnitOfWork: admissionUnitOfWork, WorkerUnitOfWork: workerUnitOfWork, Store: store, Identity: pc.Identity, Source: source, Funding: funding, Runtime: r, ResolutionReader: resolution, Stages: stages, Validator: validator, SigningKey: c.SigningKey, WorkerID: c.WorkerID, LeaseDuration: 90 * time.Second, Now: time.Now})
	if e != nil {
		return nil, e
	}
	worker, cancel := context.WithCancel(ctx)
	p := &imageVideoExecutionInstallation{Service: service, runtime: r, resolution: resolution, pool: pool, cancel: cancel, done: startImageVideoDrainWorkers(worker, namespaces, 3*time.Second, service.Drain)}
	installed = true
	return p, nil
}

func startImageVideoDrainWorkers(ctx context.Context, namespaces []core.Scope, interval time.Duration, drain func(context.Context, core.Scope, uint32) error) <-chan struct{} {
	done := make(chan struct{})
	var workers sync.WaitGroup
	for index, namespace := range namespaces {
		workers.Add(1)
		go func(index int, scope core.Scope) {
			defer workers.Done()
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if ctx.Err() != nil {
						return
					}
					if err := drain(ctx, scope, uint32(8/len(namespaces))); err != nil && ctx.Err() == nil {
						// Keep provider errors, source bodies and account identifiers out of logs.
						slog.Warn("DreamEcho visual worker drain failed", "scopeIndex", index)
					}
				}
			}
		}(index, namespace)
	}
	go func() {
		workers.Wait()
		close(done)
	}()
	return done
}
