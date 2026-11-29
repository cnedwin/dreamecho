package main

import (
	"context"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	operationsDB "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"net"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type authorSyntheticConfiguration struct {
	Enabled                               bool
	DatabaseURL, DiscoveryURL, ServiceKey string
	LeaseDuration, PollInterval           time.Duration
	Workers, QueueSize                    int
}

func authorSyntheticInitializationCommand(args []string) (bool, error) {
	if len(args) == 0 {
		return false, nil
	}
	if len(args) == 1 && args[0] == "--initialize-author-synthetic-fixture" {
		return true, nil
	}
	return false, errors.New("unsupported development command")
}

type authorSyntheticConnections struct {
	execution, discovery           *pgxpool.Pool
	base                           *operationsDB.UnitOfWork
	executionLogin, discoveryLogin string
}

func (c *authorSyntheticConnections) Close() {
	if c != nil {
		if c.discovery != nil {
			c.discovery.Close()
		}
		if c.execution != nil {
			c.execution.Close()
		}
	}
}

func openAuthorSyntheticConnections(ctx context.Context, c authorSyntheticConfiguration, expected domain.Attachment) (*authorSyntheticConnections, error) {
	bad := errors.New("independent local AUTHOR execution connection denied")
	parsed, e := pgxpool.ParseConfig(c.DatabaseURL)
	if e != nil {
		return nil, bad
	}
	parsed.MaxConns = 4
	parsed.MinConns = 1
	pool, e := pgxpool.NewWithConfig(ctx, parsed)
	if e != nil {
		return nil, bad
	}
	connections := &authorSyntheticConnections{execution: pool}
	ready := false
	defer func() {
		if !ready {
			connections.Close()
		}
	}()
	if e = composition.ValidateApplicationConnection(ctx, pool); e != nil {
		return nil, bad
	}
	var valid bool
	e = pool.QueryRow(ctx, `SELECT session_user,current_database()=$1 AND (SELECT oid FROM pg_database WHERE datname=current_database())=$2 AND pg_postmaster_start_time()=$3 AND NOT pg_is_in_recovery()`, expected.DatabaseName, expected.DatabaseOID, expected.PostmasterStartedAt).Scan(&connections.executionLogin, &valid)
	if e != nil || !valid || connections.executionLogin != parsed.ConnConfig.User {
		return nil, bad
	}
	connections.discovery, connections.discoveryLogin, e = discoveryPool(ctx, c.DiscoveryURL, expected)
	if e != nil || connections.executionLogin == connections.discoveryLogin {
		return nil, bad
	}
	manager, e := platform.NewManager(pool, platform.DefaultOptions())
	if e != nil {
		return nil, bad
	}
	connections.base = operationsDB.NewUnitOfWork(manager)
	ready = true
	return connections, nil
}

type authorSyntheticInstallation struct {
	Coordinator     *core.AuthorGenerationCoordinator
	WriteUnitOfWork ports.UnitOfWork
	Scheduler       *composition.AuthorExecutionScheduler
	connections     *authorSyntheticConnections
}

func (i *authorSyntheticInstallation) Close() {
	if i != nil {
		if i.Scheduler != nil {
			i.Scheduler.Close()
		}
		i.connections.Close()
	}
}

func newAuthorSyntheticInstallation(ctx context.Context, c authorSyntheticConfiguration, expected domain.Attachment, scope core.Scope, base core.PublicCoreConfig, authorityStore ports.Store, verifier ports.AuthorityVerifier) (*authorSyntheticInstallation, error) {
	if !c.Enabled {
		return nil, nil
	}
	bad := errors.New("complete registered AUTHOR synthetic execution required")
	if ctx == nil || base.Coordinator == nil || base.Identity == nil || base.Validator == nil || base.GenerationSources == nil || base.PerformanceOperations == nil || authorityStore == nil || verifier == nil {
		return nil, bad
	}
	connections, e := openAuthorSyntheticConnections(ctx, c, expected)
	if e != nil {
		return nil, e
	}
	installed := false
	defer func() {
		if !installed {
			connections.Close()
		}
	}()
	store := operationsDB.NewAuthorExecutionStore()
	discovery := operationsDB.NewAuthorExecutionDiscovery(connections.discovery)
	handler := core.NewLocalSyntheticAuthorHandler()
	var registration domain.AuthorExecutionServiceRegistration
	knowledge, e := connections.base.Within(ctx, scope, func(tx context.Context) error {
		a, e := authorityStore.Authority(tx, scope, true)
		if e != nil {
			return e
		}
		proof, e := verifier.Verify(tx, scope, a)
		if e != nil {
			return e
		}
		registration, e = store.ReadService(tx, c.ServiceKey, scope.Region, 0)
		if e != nil {
			return e
		}
		if domain.ValidateAuthorExecutionService(registration) != nil || !registration.IsCurrent || registration.ExecutionLogin != connections.executionLogin || registration.DiscoveryLogin != connections.discoveryLogin || registration.AuthorityIdentityHash != proof.EvidenceHash || registration.HandlerVersion != handler.Describe().HandlerVersion || registration.RecipeVersion != handler.Describe().RecipeVersion {
			return bad
		}
		facts, e := store.ReadInfrastructure(tx, scope)
		if e != nil {
			return e
		}
		if !facts.ContentGovernance || !facts.OperationControl || !facts.NegativeRecovery || !facts.QuotaBackend || !facts.Funding || !facts.Execution {
			return bad
		}
		a, e = authorityStore.Authority(tx, scope, false)
		if e != nil {
			return e
		}
		_, e = verifier.Verify(tx, scope, a)
		return e
	})
	if e != nil || knowledge != core.Committed {
		return nil, bad
	}
	witness, e := discovery.DiscoveryWitness(ctx)
	if e != nil || witness.ExecutionLogin != registration.ExecutionLogin || witness.DiscoveryLogin != registration.DiscoveryLogin || witness.ServiceKey != registration.ServiceKey || witness.Region != registration.Region || witness.ServiceVersion != registration.Version {
		return nil, bad
	}
	editor := content.NewAuthorEditorProjectionService(contentDB.NewGenerationStore(), base.Validator)
	runner, e := typedID("worker")
	if e != nil {
		return nil, bad
	}
	execution, e := core.NewAuthorExecutionService(core.AuthorExecutionServiceConfig{Coordinator: base.Coordinator, BaseUnitOfWork: connections.base, Store: store, Discovery: discovery, Commerce: base.PerformanceOperations, Content: base.GenerationSources, EditorProjection: editor, Validator: base.Validator, Handler: handler, ServiceKey: c.ServiceKey, Region: scope.Region, RunnerID: runner, LeaseDuration: c.LeaseDuration})
	if e != nil {
		return nil, e
	}
	coordinator, e := core.NewAuthorGenerationCoordinator(core.AuthorGenerationCoordinatorConfig{Base: base, Execution: execution, EditorProjection: editor})
	if e != nil {
		return nil, e
	}
	scheduler, e := composition.NewAuthorExecutionScheduler(composition.AuthorExecutionSchedulerConfig{Context: ctx, Worker: execution, Workers: c.Workers, QueueSize: c.QueueSize, PollInterval: c.PollInterval})
	if e != nil {
		return nil, e
	}
	installed = true
	return &authorSyntheticInstallation{Coordinator: coordinator, WriteUnitOfWork: composition.NewGuardedUnitOfWork(connections.base, base.Identity, time.Now), Scheduler: scheduler, connections: connections}, nil
}

// This separate fresh-fixture initialization command runs after a real OPERATOR
// has published a zero-price synthetic S1 policy. Ordinary resume never invokes
// it. The original development bootstrap/attachment is verified by run first.
func initializeAuthorSyntheticFixture(ctx context.Context, c authorSyntheticConfiguration, expected domain.Attachment, scope core.Scope, validator core.CanonicalValidator, authorityStore ports.Store, verifier ports.AuthorityVerifier) error {
	bad := errors.New("fresh zero-price AUTHOR synthetic registration denied")
	if !c.Enabled || validator == nil || authorityStore == nil || verifier == nil {
		return bad
	}
	connections, e := openAuthorSyntheticConnections(ctx, c, expected)
	if e != nil {
		return e
	}
	defer connections.Close()
	store := operationsDB.NewAuthorExecutionStore()
	policy := core.NewCustomerPerformanceService(operationsDB.NewCustomerPerformancePolicyStore(), validator)
	handler := core.NewLocalSyntheticAuthorHandler().Describe()
	knowledge, e := connections.base.Within(ctx, scope, func(tx context.Context) error {
		a, e := authorityStore.Authority(tx, scope, true)
		if e != nil {
			return e
		}
		proof, e := verifier.Verify(tx, scope, a)
		if e != nil {
			return e
		}
		if e = policy.LockPublishedPolicyRead(tx, scope); e != nil {
			return e
		}
		_, source, e := policy.Current(tx, scope)
		if e != nil || source == nil {
			return bad
		}
		var definition domain.PerformancePolicyDefinitionV1
		if json.Unmarshal(source.DefinitionJSON, &definition) != nil {
			return bad
		}
		caps := []string{}
		seen := map[string]bool{}
		offers := []string{}
		for _, offer := range definition.Offers {
			if offer.Capability != domain.PerformanceUGCText && offer.Capability != domain.PerformanceUGCTags {
				continue
			}
			if !offer.Enabled || !offer.UserSelectable || offer.FixedDiamondUnits != "0" || len(offer.RequiredModeKeys) != 0 {
				return bad
			}
			offers = append(offers, offer.Key)
			if !seen[string(offer.Capability)] {
				seen[string(offer.Capability)] = true
				caps = append(caps, string(offer.Capability))
			}
		}
		if len(caps) != 2 || len(offers) != 2 {
			return bad
		}
		for _, model := range definition.Models {
			if model.Capability == domain.PerformanceUGCText || model.Capability == domain.PerformanceUGCTags {
				if !model.Enabled || model.ProviderProfileKey != "dreamecho_local_synthetic" || model.ProviderModelKey != "dreamecho_local_author_echo_v1" || model.ProviderCostUpperBound != "0" || model.ProviderCostCurrency != "USD" {
					return bad
				}
			}
		}
		configuration, hash, e := core.AuthorExecutionConfiguration(*source, handler, caps, offers)
		if e != nil {
			return e
		}
		worker, e := typedID("worker")
		if e != nil {
			return e
		}
		writer, e := typedID("writer")
		if e != nil {
			return e
		}
		registration := domain.AuthorExecutionServiceRegistration{ServiceKey: c.ServiceKey, Region: scope.Region, ExecutionLogin: connections.executionLogin, DiscoveryLogin: connections.discoveryLogin, WorkerID: worker, WriterID: writer, AuthorityIdentityHash: proof.EvidenceHash, Version: 1, AuthorizationVersion: 1, Active: true, IsCurrent: true, ExecutionKind: "synthetic_fixture", HandlerKey: handler.HandlerKey, HandlerVersion: handler.HandlerVersion, RecipeVersion: handler.RecipeVersion, ConfigurationHash: hash, CanonicalConfigurationJSON: configuration, Capabilities: caps, OfferKeys: offers}
		if e = store.InitializeDevelopmentAuthorExecutionService(tx, registration, true); e != nil {
			return e
		}
		a, e = authorityStore.Authority(tx, scope, false)
		if e != nil {
			return e
		}
		_, e = verifier.Verify(tx, scope, a)
		return e
	})
	if e != nil || knowledge != core.Committed {
		return bad
	}
	return nil
}

func loadAuthorSyntheticConfiguration(get func(string) string, httpDatabase string, authorHost bool) (authorSyntheticConfiguration, error) {
	bad := errors.New("explicit independent local AUTHOR synthetic configuration required")
	c := authorSyntheticConfiguration{}
	flag := get("DREAMECHO_DEVELOPMENT_AUTHOR_SYNTHETIC")
	keys := []string{"DREAMECHO_AUTHOR_EXECUTION_DATABASE_URL", "DREAMECHO_AUTHOR_EXECUTION_DISCOVERY_DATABASE_URL", "DREAMECHO_AUTHOR_EXECUTION_SERVICE_KEY", "DREAMECHO_AUTHOR_EXECUTION_LEASE_MS", "DREAMECHO_AUTHOR_EXECUTION_POLL_MS", "DREAMECHO_AUTHOR_EXECUTION_WORKERS", "DREAMECHO_AUTHOR_EXECUTION_QUEUE_SIZE"}
	if flag == "" {
		for _, key := range keys {
			if get(key) != "" {
				return c, bad
			}
		}
		return c, nil
	}
	if flag != "1" || get("DREAMECHO_MODE") != "development-loopback" || !authorHost {
		return c, bad
	}
	c.Enabled = true
	c.DatabaseURL = get(keys[0])
	c.DiscoveryURL = get(keys[1])
	c.ServiceKey = get(keys[2])
	if c.DatabaseURL == "" || c.DiscoveryURL == "" || !regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`).MatchString(c.ServiceKey) {
		return authorSyntheticConfiguration{}, bad
	}
	app, e := pgxpool.ParseConfig(httpDatabase)
	if e != nil {
		return authorSyntheticConfiguration{}, bad
	}
	exec, e := pgxpool.ParseConfig(c.DatabaseURL)
	if e != nil {
		return authorSyntheticConfiguration{}, bad
	}
	discovery, e := pgxpool.ParseConfig(c.DiscoveryURL)
	if e != nil {
		return authorSyntheticConfiguration{}, bad
	}
	for _, p := range []*pgxpool.Config{exec, discovery} {
		ip := net.ParseIP(p.ConnConfig.Host)
		if ip == nil || !ip.IsLoopback() || p.ConnConfig.Host != app.ConnConfig.Host || p.ConnConfig.Port != app.ConnConfig.Port || p.ConnConfig.Database != app.ConnConfig.Database || p.ConnConfig.User == "" || p.ConnConfig.User == app.ConnConfig.User {
			return authorSyntheticConfiguration{}, bad
		}
	}
	if exec.ConnConfig.User == discovery.ConnConfig.User {
		return authorSyntheticConfiguration{}, bad
	}
	read := func(key string, fallback, minimum, maximum uint64) (uint64, error) {
		raw := get(key)
		if raw == "" {
			return fallback, nil
		}
		value, e := strconv.ParseUint(raw, 10, 32)
		if e != nil || value < minimum || value > maximum || strconv.FormatUint(value, 10) != raw {
			return 0, bad
		}
		return value, nil
	}
	lease, e := read(keys[3], 30000, 1000, 90000)
	if e != nil {
		return authorSyntheticConfiguration{}, e
	}
	poll, e := read(keys[4], 500, 50, 10000)
	if e != nil {
		return authorSyntheticConfiguration{}, e
	}
	workers, e := read(keys[5], 1, 1, 4)
	if e != nil {
		return authorSyntheticConfiguration{}, e
	}
	queue, e := read(keys[6], 16, 1, 64)
	if e != nil {
		return authorSyntheticConfiguration{}, e
	}
	c.LeaseDuration = time.Duration(lease) * time.Millisecond
	c.PollInterval = time.Duration(poll) * time.Millisecond
	c.Workers = int(workers)
	c.QueueSize = int(queue)
	return c, nil
}
