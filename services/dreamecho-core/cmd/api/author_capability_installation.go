package main

import (
	"context"
	"crypto/hmac"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	operationsDB "dreamecho.local/core/internal/operations/adapters/postgres"
	"dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"dreamecho.local/core/platform/wire"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

var errAuthorCapabilityConfiguration = errors.New("complete explicit registered AUTHOR Runtime configuration required")

type authorCapabilityConfiguration struct {
	Enabled                                                         bool
	DatabaseURL, DiscoveryURL, ServiceKey, EndpointsJSON, AuditJSON string
	FirstSigningKey, FollowOnSigningKey                             []byte
}

func loadAuthorCapabilityConfiguration(get func(string) string) (authorCapabilityConfiguration, error) {
	var c authorCapabilityConfiguration
	if get == nil {
		return c, errAuthorCapabilityConfiguration
	}
	names := []string{"DREAMECHO_AUTHOR_CAPABILITY_DATABASE_URL", "DREAMECHO_AUTHOR_CAPABILITY_DISCOVERY_DATABASE_URL", "DREAMECHO_AUTHOR_CAPABILITY_SERVICE_KEY", "DREAMECHO_AUTHOR_CAPABILITY_CORE_ENDPOINTS_JSON", "DREAMECHO_AUTHOR_CAPABILITY_FIRST_SIGNING_KEY_BASE64", "DREAMECHO_AUTHOR_CAPABILITY_SIGNING_KEY_BASE64", "DREAMECHO_AUTHOR_CAPABILITY_AUDIT_JSON"}
	v := make([]string, len(names))
	for i, n := range names {
		v[i] = get(n)
	}
	if get("DREAMECHO_DEVELOPMENT_AUTHOR_CAPABILITY") == "" {
		for _, x := range v {
			if x != "" {
				return c, errAuthorCapabilityConfiguration
			}
		}
		return c, nil
	}
	first, e := base64.RawStdEncoding.Strict().DecodeString(v[4])
	follow, other := base64.RawStdEncoding.Strict().DecodeString(v[5])
	if get("DREAMECHO_DEVELOPMENT_AUTHOR_CAPABILITY") != "1" || get("DREAMECHO_MODE") != "development-loopback" || get("DREAMECHO_DEVELOPMENT_AUTHOR_SYNTHETIC") != "" || v[0] == "" || v[1] == "" || v[2] == "" || v[3] == "" || e != nil || other != nil || len(first) < 32 || len(first) > 64 || len(follow) < 32 || len(follow) > 64 || hmac.Equal(first, follow) {
		return c, errAuthorCapabilityConfiguration
	}
	return authorCapabilityConfiguration{Enabled: true, DatabaseURL: v[0], DiscoveryURL: v[1], ServiceKey: v[2], EndpointsJSON: v[3], FirstSigningKey: first, FollowOnSigningKey: follow, AuditJSON: v[6]}, nil
}

type authorCapabilityInstallation struct {
	Coordinator     *core.AuthorCapabilityCoordinator
	Quotes          *core.AuthorCapabilityQuoteService
	BusinessClosure *core.AuthorRuntimeBusinessClosureService
	WriteUnitOfWork ports.UnitOfWork
	Scheduler       *composition.AuthorCapabilityScheduler
	connections     *authorSyntheticConnections
	first           *runtimebridge.AuthorCapabilityInitialClients
	follow          *runtimebridge.AuthorCapabilityClients
	audit           *runtimebridge.CapabilityResolutionRegistry
}

func (i *authorCapabilityInstallation) Close() {
	if i != nil {
		if i.Scheduler != nil {
			i.Scheduler.Close()
		}
		i.first.Close()
		i.follow.Close()
		i.audit.Close()
		i.connections.Close()
	}
}

// The existing executable is explicitly a loopback development host. The same
// facade/client constructors support a separately configured mTLS production
// application; this function never invents registrations or provider endpoints.
func newAuthorCapabilityInstallation(ctx context.Context, c authorCapabilityConfiguration, expected domain.Attachment, scope core.Scope, base core.PublicCoreConfig, authority ports.Store, verifier ports.AuthorityVerifier, validator *wire.Validator) (*authorCapabilityInstallation, error) {
	if !c.Enabled {
		return nil, nil
	}
	bad := errAuthorCapabilityConfiguration
	if ctx == nil || base.Coordinator == nil || base.Identity == nil || base.GenerationSources == nil || base.PerformanceOperations == nil || base.PerformanceQuotes == nil || base.CustomerPerformance == nil || authority == nil || verifier == nil || validator == nil {
		return nil, bad
	}
	// This helper only verifies the actual independent execution/discovery
	// connections and database attachment. No fixture initialization is called.
	connections, e := openAuthorSyntheticConnections(ctx, authorSyntheticConfiguration{DatabaseURL: c.DatabaseURL, DiscoveryURL: c.DiscoveryURL}, expected)
	if e != nil {
		return nil, e
	}
	i := &authorCapabilityInstallation{connections: connections}
	installed := false
	defer func() {
		if !installed {
			i.Close()
		}
	}()
	var endpoints struct {
		SchemaVersion     string
		Initial, FollowOn []struct {
			Endpoint            string
			CredentialReference string
		}
	}
	if validator.Validate("#/$defs/AuthorCapabilityCoreEndpointsV2", []byte(c.EndpointsJSON)) != nil || json.Unmarshal([]byte(c.EndpointsJSON), &endpoints) != nil {
		return nil, bad
	}
	resolve := func(rows []struct {
		Endpoint            string
		CredentialReference string
	}) ([]runtimebridge.ClientConfig, error) {
		out := make([]runtimebridge.ClientConfig, 0, len(rows))
		for _, row := range rows {
			if !strings.HasPrefix(row.CredentialReference, "env:DREAMECHO_AUTHOR_CAPABILITY_SERVICE_") {
				return nil, bad
			}
			secret := os.Getenv(strings.TrimPrefix(row.CredentialReference, "env:"))
			if len(secret) < 32 || len(secret) > 4096 || strings.ContainsAny(secret, "\r\n") {
				return nil, bad
			}
			out = append(out, runtimebridge.ClientConfig{Endpoint: row.Endpoint, ServiceBearer: secret, DevelopmentLoopback: true, Timeout: 80 * time.Second})
		}
		return out, nil
	}
	first, e := resolve(endpoints.Initial)
	if e != nil {
		return nil, e
	}
	follow, e := resolve(endpoints.FollowOn)
	if e != nil {
		return nil, e
	}
	i.first, e = runtimebridge.NewAuthorCapabilityInitialClients(first, validator)
	if e != nil {
		return nil, e
	}
	i.follow, e = runtimebridge.NewAuthorCapabilityClients(follow, validator)
	if e != nil {
		return nil, e
	}
	var resolver ports.CapabilityExecutionResolutionReader
	if c.AuditJSON != "" {
		var configs []runtimebridge.CapabilityResolutionConfig
		if validator.Validate("#/$defs/CapabilityExecutionResolutionRegistryV2", []byte(c.AuditJSON)) != nil || json.Unmarshal([]byte(c.AuditJSON), &configs) != nil {
			return nil, bad
		}
		i.audit, e = runtimebridge.NewCapabilityResolutionRegistry(configs, validator, func(ctx context.Context, reference string, generation uint64) (string, error) {
			if ctx.Err() != nil || !strings.HasPrefix(reference, "env:DREAMECHO_EXECUTION_AUDIT_") {
				return "", bad
			}
			name := strings.TrimPrefix(reference, "env:")
			actual, e := strconv.ParseUint(os.Getenv(name+"_GENERATION"), 10, 64)
			if e != nil || actual != generation {
				return "", bad
			}
			return os.Getenv(name), nil
		})
		if e != nil {
			return nil, e
		}
		resolver = i.audit
	}
	tasks := operationsDB.NewAuthorExecutionStore()
	var registration domain.AuthorExecutionServiceRegistration
	k, e := connections.base.Within(ctx, scope, func(tx context.Context) error {
		var e error
		a, e := authority.Authority(tx, scope, true)
		if e != nil {
			return e
		}
		proof, e := verifier.Verify(tx, scope, a)
		if e != nil {
			return e
		}
		registration, e = tasks.ReadService(tx, c.ServiceKey, scope.Region, 0)
		if e != nil {
			return e
		}
		d := core.AuthorCapabilityProjectionDescription()
		if domain.ValidateAuthorExecutionService(registration) != nil || !registration.Active || !registration.IsCurrent || registration.ExecutionKind != "production" || registration.ExecutionLogin != connections.executionLogin || registration.DiscoveryLogin != connections.discoveryLogin || registration.AuthorityIdentityHash != proof.EvidenceHash || registration.HandlerKey != d.HandlerKey || registration.HandlerVersion != d.HandlerVersion || registration.RecipeVersion != d.RecipeVersion {
			return bad
		}
		return nil
	})
	if e != nil || k != domain.Committed {
		return nil, bad
	}
	store, e := operationsDB.NewAuthorCapabilityExecutionStore(registration.WorkerID, validator)
	if e != nil {
		return nil, e
	}
	discovery := operationsDB.NewAuthorExecutionDiscovery(connections.discovery)
	witness, e := discovery.DiscoveryWitness(ctx)
	if e != nil || witness.ExecutionLogin != registration.ExecutionLogin || witness.DiscoveryLogin != registration.DiscoveryLogin || witness.ServiceKey != registration.ServiceKey || witness.Region != registration.Region || witness.ServiceVersion != registration.Version {
		return nil, bad
	}
	editor := content.NewAuthorEditorProjectionService(contentDB.NewGenerationStore(), validator)
	runner, e := typedID("worker")
	if e != nil {
		return nil, e
	}
	execution, e := core.NewAuthorCapabilityExecutionService(core.AuthorExecutionServiceConfig{Coordinator: base.Coordinator, BaseUnitOfWork: connections.base, Store: tasks, Discovery: discovery, Commerce: base.PerformanceOperations, Content: base.GenerationSources, EditorProjection: editor, Validator: validator, ServiceKey: c.ServiceKey, Region: scope.Region, RunnerID: runner, LeaseDuration: 90 * time.Second}, store)
	if e != nil {
		return nil, e
	}
	routingStore, e := operationsDB.NewAuthorRuntimeRoutingStore(validator)
	if e != nil {
		return nil, e
	}
	routing, e := core.NewAuthorRuntimeRoutingService(core.PerformanceRoutingServiceConfig{BaseUnitOfWork: connections.base, Store: routingStore, AuthorityStore: authority, AuthorityVerifier: verifier, Commerce: base.PerformanceOperations, AuthorTasks: tasks, Validator: validator})
	if e != nil {
		return nil, e
	}
	runtime, e := core.NewAuthorRuntimeService(core.AuthorRuntimeServiceConfig{Execution: execution, Routing: routing, Store: routingStore, SigningKey: c.FirstSigningKey})
	if e != nil {
		return nil, e
	}
	completion, e := core.NewAuthorRuntimeCompletionService(core.AuthorRuntimeCompletionServiceConfig{Runtime: runtime, Sender: i.first, Store: routingStore})
	if e != nil {
		return nil, e
	}
	followOn, e := core.NewAuthorCapabilityService(core.AuthorCapabilityConfig{Enabled: true, Execution: execution, Store: store, Validator: validator, Sender: i.follow, ResolutionReader: resolver, SigningKey: c.FollowOnSigningKey})
	if e != nil {
		return nil, e
	}
	i.WriteUnitOfWork = composition.NewGuardedUnitOfWork(connections.base, base.Identity, time.Now)
	closureStore, e := operationsDB.NewAuthorRuntimeBusinessClosureStore(validator)
	if e != nil {
		return nil, e
	}
	i.BusinessClosure, e = core.NewAuthorRuntimeBusinessClosureService(core.AuthorRuntimeBusinessClosureServiceConfig{UnitOfWork: connections.base, UserUnitOfWork: i.WriteUnitOfWork, AuthorityStore: authority, AuthorityVerifier: verifier, Tasks: tasks, Clock: tasks, Commerce: base.PerformanceOperations, Identity: base.Identity, Store: closureStore, Validator: validator})
	if e != nil {
		return nil, e
	}
	coordinator, e := core.NewAuthorGenerationCoordinator(core.AuthorGenerationCoordinatorConfig{Base: base, Execution: execution, EditorProjection: editor})
	if e != nil {
		return nil, e
	}
	i.Coordinator = &core.AuthorCapabilityCoordinator{AuthorGenerationCoordinator: coordinator, Closure: i.BusinessClosure, Store: store}
	i.Quotes = &core.AuthorCapabilityQuoteService{Enabled: true, UnitOfWork: i.WriteUnitOfWork, Identity: base.Identity, Customer: base.CustomerPerformance, Quotes: base.PerformanceQuotes, Coordinator: base.Coordinator, Registry: store, Execution: followOn}
	worker := &core.AuthorCapabilityExecutionWorker{AuthorExecutionService: execution, Initial: &core.AuthorCapabilityInitialService{Execution: execution, Store: store, Runtime: runtime, Completion: completion}, FollowOn: followOn, BusinessClosure: i.BusinessClosure}
	i.Scheduler, e = composition.NewAuthorCapabilityScheduler(composition.AuthorCapabilitySchedulerConfig{Context: ctx, Worker: worker, Workers: 1, QueueSize: 16, PollInterval: time.Second})
	if e != nil {
		return nil, e
	}
	installed = true
	return i, nil
}
