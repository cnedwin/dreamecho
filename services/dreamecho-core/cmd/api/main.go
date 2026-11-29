// Command api composes an explicit fresh local fixture. Production identity,
// content publication and authority continuity remain default-deny.
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	assetLocal "dreamecho.local/core/internal/asset/adapters/local"
	assetDB "dreamecho.local/core/internal/asset/adapters/postgres"
	asset "dreamecho.local/core/internal/asset/application/facade"
	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	contentDefinition "dreamecho.local/core/internal/content/adapters/definition"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	"dreamecho.local/core/internal/content/adapters/publicationhash"
	content "dreamecho.local/core/internal/content/application/facade"
	development "dreamecho.local/core/internal/identity/adapters/development"
	identityDB "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	interactionDB "dreamecho.local/core/internal/interaction/adapters/postgres"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	memoryDB "dreamecho.local/core/internal/memory/adapters/postgres"
	preferenceCodec "dreamecho.local/core/internal/memory/adapters/preference"
	memory "dreamecho.local/core/internal/memory/application/facade"
	actorPrivateHash "dreamecho.local/core/internal/operations/adapters/actorprivatehash"
	candidates "dreamecho.local/core/internal/operations/adapters/candidate"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	cursor "dreamecho.local/core/internal/operations/adapters/cursor"
	operationsDB "dreamecho.local/core/internal/operations/adapters/postgres"
	presentation "dreamecho.local/core/internal/operations/adapters/presentation"
	runtimebridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	operationsDomain "dreamecho.local/core/internal/operations/domain"
	transport "dreamecho.local/core/internal/operations/transport/http"
	worldDB "dreamecho.local/core/internal/world/adapters/postgres"
	worldPublicationHash "dreamecho.local/core/internal/world/adapters/publicationhash"
	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type configuration struct {
	root, databaseURL, address, runtimeEndpoint, attachmentJSON, nonce, issuerKey, runtimeKey, bearer string
	discoveryURL, startup, accountJSON                                                                string
	studioAddress, authorAccountJSON                                                                  string
	operatorAddress, operatorAccountJSON                                                              string
	privatePlaytest                                                                                   bool
	developmentEntitlementFixtures                                                                    bool
	workerLease, claimPause                                                                           time.Duration
	cursorKey                                                                                         []byte
	authorSynthetic                                                                                   authorSyntheticConfiguration
	authorCapability                                                                                  authorCapabilityConfiguration
	playerText                                                                                        playerTextInstallationConfiguration
	mediaEnabled                                                                                      bool
	authoringAssetsEnabled, authoringAssetReviewEnabled                                               bool
	portraitEnabled                                                                                   bool
	mediaRoot                                                                                         string
	mediaLeaseKey                                                                                     []byte
	playerMedia                                                                                       playerMediaExecutionConfiguration
	imageVideo                                                                                        imageVideoExecutionConfiguration
	providerBilling                                                                                   providerBillingConfiguration
	community                                                                                         communityConfiguration
	retailPurchases                                                                                   retailPurchaseConfiguration
	providerBuiltinVoices                                                                             bool
}

func loadConfiguration(get func(string) string) (configuration, error) {
	return loadConfigurationForPlatform(get, runtime.GOOS)
}

func loadConfigurationForPlatform(get func(string) string, goos string) (configuration, error) {
	bad := errors.New("explicit complete local development configuration required")
	if get("DREAMECHO_MODE") != "development-loopback" {
		return configuration{}, bad
	}
	c := configuration{root: get("DREAMECHO_ROOT"), databaseURL: get("DREAMECHO_DATABASE_URL"), address: get("DREAMECHO_HTTP_ADDRESS"), runtimeEndpoint: get("DREAMECHO_RUNTIME_ENDPOINT"), attachmentJSON: get("DREAMECHO_DEVELOPMENT_ATTACHMENT_JSON"), nonce: get("DREAMECHO_DEVELOPMENT_BOOTSTRAP_NONCE"), issuerKey: get("DREAMECHO_ISSUER_SECRET"), runtimeKey: get("DREAMECHO_RUNTIME_HMAC_SECRET"), bearer: get("DREAMECHO_RUNTIME_SERVICE_BEARER")}
	c.discoveryURL = get("DREAMECHO_JOB_DISCOVERY_DATABASE_URL")
	c.startup = get("DREAMECHO_DEVELOPMENT_STARTUP")
	if c.startup == "" {
		c.startup = "fresh"
	}
	c.accountJSON = get("DREAMECHO_DEVELOPMENT_ACCOUNT_JSON")
	mediaFlag, mediaRoot, mediaKey := get("DREAMECHO_MEDIA_ENABLED"), get("DREAMECHO_MEDIA_OBJECT_ROOT"), get("DREAMECHO_MEDIA_LEASE_KEY_BASE64")
	if mediaFlag == "" {
		if mediaRoot != "" || mediaKey != "" {
			return configuration{}, bad
		}
	} else {
		decoded, mediaErr := base64.RawStdEncoding.Strict().DecodeString(mediaKey)
		if mediaFlag != "1" || !filepath.IsAbs(mediaRoot) || mediaErr != nil || len(decoded) < 32 || len(decoded) > 64 {
			return configuration{}, bad
		}
		c.mediaEnabled, c.mediaRoot, c.mediaLeaseKey = true, mediaRoot, decoded
	}
	ttsConfig, ttsConfigErr := loadPlayerMediaExecutionConfiguration(get)
	if ttsConfigErr != nil {
		return configuration{}, bad
	}
	c.playerMedia = ttsConfig
	visualConfig, visualErr := loadImageVideoExecutionConfiguration(get, goos)
	if visualErr != nil {
		return configuration{}, visualErr
	}
	c.imageVideo = visualConfig
	c.providerBuiltinVoices, ttsConfigErr = providerBuiltinVoiceEnabled(get, c.mediaEnabled)
	if ttsConfigErr != nil {
		return configuration{}, bad
	}
	billingConfig, billingConfigErr := loadProviderBillingConfiguration(get)
	if billingConfigErr != nil {
		return configuration{}, bad
	}
	c.providerBilling = billingConfig
	retailConfig, retailConfigErr := loadRetailPurchaseConfiguration(get)
	if retailConfigErr != nil {
		return configuration{}, bad
	}
	c.retailPurchases = retailConfig
	c.community, retailConfigErr = loadCommunityConfiguration(get)
	if retailConfigErr != nil {
		return configuration{}, bad
	}
	c.studioAddress = get("DREAMECHO_STUDIO_HTTP_ADDRESS")
	c.authorAccountJSON = get("DREAMECHO_DEVELOPMENT_AUTHOR_ACCOUNT_JSON")
	c.operatorAddress = get("DREAMECHO_OPERATOR_HTTP_ADDRESS")
	c.operatorAccountJSON = get("DREAMECHO_DEVELOPMENT_OPERATOR_ACCOUNT_JSON")
	if flag := get("DREAMECHO_AUTHORING_ASSETS_ENABLED"); flag != "" {
		if flag != "1" || !c.mediaEnabled || c.studioAddress == "" || c.authorAccountJSON == "" {
			return configuration{}, bad
		}
		c.authoringAssetsEnabled = true
	}
	if flag := get("DREAMECHO_PORTRAIT_PERFORMANCE_ENABLED"); flag != "" {
		if flag != "1" || !c.authoringAssetsEnabled {
			return configuration{}, bad
		}
		c.portraitEnabled = true
	}
	if flag := get("DREAMECHO_AUTHORING_ASSET_REVIEW_ENABLED"); flag != "" {
		if flag != "1" || !c.authoringAssetsEnabled || c.operatorAddress == "" || c.operatorAccountJSON == "" {
			return configuration{}, bad
		}
		c.authoringAssetReviewEnabled = true
	}
	if (c.operatorAddress == "") != (c.operatorAccountJSON == "") || (c.operatorAddress != "" && c.studioAddress == "") {
		return configuration{}, bad
	}
	if (c.studioAddress == "") != (c.authorAccountJSON == "") {
		return configuration{}, bad
	}
	if flag := get("DREAMECHO_PRIVATE_PLAYTEST"); flag != "" {
		if flag != "1" || c.studioAddress == "" {
			return configuration{}, bad
		}
		c.privatePlaytest = true
	}
	if flag := get("DREAMECHO_DEVELOPMENT_ENTITLEMENT_FIXTURES"); flag != "" {
		if flag != "1" || c.operatorAddress == "" {
			return configuration{}, bad
		}
		c.developmentEntitlementFixtures = true
	}
	if c.discoveryURL == "" || c.accountJSON == "" || (c.startup != "fresh" && c.startup != "resume") {
		return configuration{}, bad
	}
	lease := "60000"
	if raw := get("DREAMECHO_DEVELOPMENT_WORKER_LEASE_MS"); raw != "" {
		lease = raw
	}
	leaseMS, e := strconv.ParseUint(lease, 10, 32)
	if e != nil || leaseMS < 1000 || leaseMS > 90000 {
		return configuration{}, bad
	}
	c.workerLease = time.Duration(leaseMS) * time.Millisecond
	if raw := get("DREAMECHO_DEVELOPMENT_WORKER_CLAIM_PAUSE_MS"); raw != "" {
		pause, e := strconv.ParseUint(raw, 10, 32)
		if e != nil || pause > 30000 {
			return configuration{}, bad
		}
		c.claimPause = time.Duration(pause) * time.Millisecond
	}
	if c.address == "" {
		c.address = "127.0.0.1:8080"
	}
	if c.runtimeEndpoint == "" {
		c.runtimeEndpoint = "http://127.0.0.1:9090/internal/dreamecho/v1/runtime-executions"
	}
	host, port, e := net.SplitHostPort(c.address)
	ip := net.ParseIP(host)
	if e != nil || ip == nil || !ip.IsLoopback() || port == "" || c.root == "" || c.databaseURL == "" || c.attachmentJSON == "" || len(c.nonce) < 32 || len(c.issuerKey) < 32 || len(c.runtimeKey) < 32 || len(c.bearer) < 32 {
		return configuration{}, bad
	}
	if c.studioAddress != "" {
		host, port, err := net.SplitHostPort(c.studioAddress)
		studioIP := net.ParseIP(host)
		if err != nil || studioIP == nil || !studioIP.IsLoopback() || port == "" || c.studioAddress == c.address {
			return configuration{}, bad
		}
	}
	if c.operatorAddress != "" {
		endpoint, err := url.Parse(c.runtimeEndpoint)
		if err != nil {
			return configuration{}, bad
		}
		seen := map[uint64]bool{}
		for _, address := range []string{c.address, c.studioAddress, c.operatorAddress, endpoint.Host} {
			host, port, err := net.SplitHostPort(address)
			ip := net.ParseIP(host)
			n, parseErr := strconv.ParseUint(port, 10, 16)
			if err != nil || ip == nil || !ip.IsLoopback() || parseErr != nil || n < 1024 || strconv.FormatUint(n, 10) != port || seen[n] {
				return configuration{}, bad
			}
			seen[n] = true
		}
	}
	c.cursorKey, e = base64.RawURLEncoding.DecodeString(get("DREAMECHO_CURSOR_KEY"))
	if e != nil || len(c.cursorKey) != 32 {
		return configuration{}, bad
	}
	c.playerText, e = loadPlayerTextInstallationConfiguration(get)
	if e != nil {
		return configuration{}, e
	}
	c.authorSynthetic, e = loadAuthorSyntheticConfiguration(get, c.databaseURL, c.studioAddress != "")
	if e != nil {
		return configuration{}, bad
	}
	c.authorCapability, e = loadAuthorCapabilityConfiguration(get)
	if e != nil || c.authorCapability.Enabled && c.studioAddress == "" {
		return configuration{}, errAuthorCapabilityConfiguration
	}
	return c, nil
}
func typedID(kind string) (string, error) {
	var raw [16]byte
	if _, e := rand.Read(raw[:]); e != nil {
		return "", e
	}
	return "de_" + kind + "_" + base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(raw[:]), nil
}
func identityHash(v any) string {
	raw, _ := json.Marshal(v)
	hash, _ := wire.CanonicalHash(raw)
	return hash
}

// Single-host markers retain their original hash. Dual-host fixtures bind both
// exact account records and cannot be upgraded or renewed by a resume request.
func developmentAccountsHash(playerJSON, authorJSON string) (string, error) {
	if _, e := wire.CanonicalHash([]byte(playerJSON)); e != nil {
		return "", errors.New("invalid fixed PLAYER metadata")
	}
	if authorJSON == "" {
		return wire.CanonicalHash([]byte(playerJSON))
	}
	if _, e := wire.CanonicalHash([]byte(authorJSON)); e != nil {
		return "", errors.New("invalid fixed AUTHOR metadata")
	}
	var player, author identity.DevelopmentAccount
	if json.Unmarshal([]byte(playerJSON), &player) != nil || json.Unmarshal([]byte(authorJSON), &author) != nil || author.TenantID != player.TenantID || author.Region != player.Region || author.PrincipalID == player.PrincipalID || author.MembershipID == player.MembershipID || author.ExpiresAt.IsZero() || !author.ExpiresAt.Equal(player.ExpiresAt) {
		return "", errors.New("independent original AUTHOR account required")
	}
	var p, a any
	_ = json.Unmarshal([]byte(playerJSON), &p)
	_ = json.Unmarshal([]byte(authorJSON), &a)
	raw, e := json.Marshal(map[string]any{"kind": "dreamecho.development.accounts.v1", "player": p, "author": a})
	if e != nil {
		return "", e
	}
	return wire.CanonicalHash(raw)
}

// Triple-host fixtures use a distinct immutable envelope. Omitting an operator
// delegates to the original hash function, preserving every single/dual marker.
func developmentAccountsHashWithOperator(playerJSON, authorJSON, operatorJSON string) (string, error) {
	legacy, err := developmentAccountsHash(playerJSON, authorJSON)
	if err != nil || operatorJSON == "" {
		return legacy, err
	}
	if authorJSON == "" {
		return "", errors.New("original AUTHOR required for third host")
	}
	if _, err = wire.CanonicalHash([]byte(operatorJSON)); err != nil {
		return "", errors.New("invalid fixed OPERATOR metadata")
	}
	var player, author, operator identity.DevelopmentAccount
	if json.Unmarshal([]byte(playerJSON), &player) != nil || json.Unmarshal([]byte(authorJSON), &author) != nil || json.Unmarshal([]byte(operatorJSON), &operator) != nil || operator.TenantID != player.TenantID || operator.Region != player.Region || operator.PrincipalID == player.PrincipalID || operator.PrincipalID == author.PrincipalID || operator.MembershipID == player.MembershipID || operator.MembershipID == author.MembershipID || operator.ExpiresAt.IsZero() || !operator.ExpiresAt.Equal(player.ExpiresAt) {
		return "", errors.New("independent original OPERATOR account required")
	}
	var p, a, o any
	_ = json.Unmarshal([]byte(playerJSON), &p)
	_ = json.Unmarshal([]byte(authorJSON), &a)
	_ = json.Unmarshal([]byte(operatorJSON), &o)
	raw, err := json.Marshal(map[string]any{"kind": "dreamecho.development.accounts.v2", "player": p, "author": a, "operator": o})
	if err != nil {
		return "", err
	}
	return wire.CanonicalHash(raw)
}

// Bind every owned listener before serving either workspace. Startup failure
// closes all handles and cannot leave an independently running half-host.
func serveDevelopmentServers(ctx context.Context, servers ...*http.Server) error {
	listeners := make([]net.Listener, 0, len(servers))
	defer func() {
		for _, listener := range listeners {
			_ = listener.Close()
		}
	}()
	for _, server := range servers {
		listener, e := net.Listen("tcp", server.Addr)
		if e != nil {
			return e
		}
		listeners = append(listeners, listener)
	}
	fmt.Println("DreamEcho Core development-loopback ready; durable worker enabled, turn price=1 fixture credit, model fixtureOnly=true.")
	errs := make(chan error, len(servers))
	for i, server := range servers {
		go func(s *http.Server, l net.Listener) { errs <- s.Serve(l) }(server, listeners[i])
	}
	var result error
	select {
	case <-ctx.Done():
	case e := <-errs:
		if !errors.Is(e, http.ErrServerClosed) {
			result = e
		}
	}
	shutdown, done := context.WithTimeout(context.Background(), 10*time.Second)
	defer done()
	for _, server := range servers {
		if e := server.Shutdown(shutdown); e != nil {
			_ = server.Close()
			if result == nil {
				result = e
			}
		}
	}
	return result
}

var developmentDatabase = regexp.MustCompile(`^dreamecho_d1_dev_[0-9a-f]{32}$`)

func consumeBootstrap(ctx context.Context, pool *pgxpool.Pool, a operationsDomain.Attachment, nonce, accountHash, discoveryLogin string) error {
	if !developmentDatabase.MatchString(a.DatabaseName) || a.DatabaseOID == 0 || a.PostmasterStartedAt.IsZero() || a.InRecovery {
		return errors.New("fresh local attachment required")
	}
	sum := sha256.Sum256([]byte(nonce))
	tx, e := pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(context.Background())
	tag, e := tx.Exec(ctx, `UPDATE public.dreamecho_development_bootstrap SET consumed_at=clock_timestamp() WHERE singleton AND consumed_at IS NULL AND nonce_hash=$1 AND database_name=current_database() AND database_name=$2 AND database_oid=$3 AND database_oid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND postmaster_started_at=$4 AND postmaster_started_at=pg_postmaster_start_time() AND account_hash=$5 AND discovery_login=$6 AND service_version=1`, "sha256:"+hex.EncodeToString(sum[:]), a.DatabaseName, a.DatabaseOID, a.PostmasterStartedAt, accountHash, discoveryLogin)
	if e != nil || tag.RowsAffected() != 1 {
		return errors.New("local bootstrap absent or already consumed")
	}
	// Unknown COMMIT fails startup. The marker is never reset or retried.
	if e = tx.Commit(ctx); e != nil {
		return errors.New("local bootstrap consumption unknown")
	}
	return nil
}
func verifyBootstrap(ctx context.Context, pool *pgxpool.Pool, a operationsDomain.Attachment, nonce, accountHash, discoveryLogin string) error {
	if !developmentDatabase.MatchString(a.DatabaseName) || a.DatabaseOID == 0 || a.PostmasterStartedAt.IsZero() || a.InRecovery {
		return errors.New("original development attachment required")
	}
	sum := sha256.Sum256([]byte(nonce))
	var valid bool
	e := pool.QueryRow(ctx, `SELECT consumed_at IS NOT NULL AND nonce_hash=$1 AND database_name=current_database() AND database_name=$2 AND database_oid=$3 AND database_oid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND postmaster_started_at=$4 AND postmaster_started_at=pg_postmaster_start_time() AND account_hash=$5 AND discovery_login=$6 AND service_version=1 FROM public.dreamecho_development_bootstrap WHERE singleton`, "sha256:"+hex.EncodeToString(sum[:]), a.DatabaseName, a.DatabaseOID, a.PostmasterStartedAt, accountHash, discoveryLogin).Scan(&valid)
	if e != nil || !valid {
		return errors.New("read-only resume proof denied")
	}
	return nil
}
func discoveryPool(ctx context.Context, dsn string, expected operationsDomain.Attachment) (*pgxpool.Pool, string, error) {
	parsed, e := pgxpool.ParseConfig(dsn)
	if e != nil {
		return nil, "", errors.New("invalid discovery connection")
	}
	ip := net.ParseIP(parsed.ConnConfig.Host)
	if ip == nil || !ip.IsLoopback() {
		return nil, "", errors.New("discovery must be literal loopback")
	}
	parsed.MaxConns = 4
	parsed.MinConns = 0
	pool, e := pgxpool.NewWithConfig(ctx, parsed)
	if e != nil {
		return nil, "", e
	}
	var valid bool
	var login string
	e = pool.QueryRow(ctx, `SELECT session_user,session_user=current_user AND r.rolcanlogin AND NOT(r.rolsuper OR r.rolbypassrls OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication) AND pg_has_role(r.oid,'dreamecho_job_discovery','MEMBER') AND d.datdba<>r.oid AND NOT EXISTS(SELECT 1 FROM pg_roles other WHERE other.oid<>r.oid AND other.rolname<>'dreamecho_job_discovery' AND pg_has_role(r.oid,other.oid,'MEMBER')) AND d.datname=$1 AND d.oid=$2 AND pg_postmaster_start_time()=$3 AND NOT pg_is_in_recovery() FROM pg_roles r CROSS JOIN pg_database d WHERE r.rolname=session_user AND d.datname=current_database()`, expected.DatabaseName, expected.DatabaseOID, expected.PostmasterStartedAt).Scan(&login, &valid)
	if e != nil || !valid {
		pool.Close()
		return nil, "", errors.New("separate least-privilege discovery login required")
	}
	return pool, login, nil
}
func run() (result error) {
	stage := "configuration"
	defer func() {
		if result != nil {
			result = errors.New("development startup stage: " + stage)
		}
	}()
	config, e := loadConfiguration(os.Getenv)
	if e != nil {
		return e
	}
	initializeAuthorSynthetic, e := authorSyntheticInitializationCommand(os.Args[1:])
	if e != nil || (initializeAuthorSynthetic && (!config.authorSynthetic.Enabled || config.startup != "resume")) {
		return errors.New("explicit verified fresh AUTHOR initialization command required")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	stage = "contract admission"
	schema, e := os.ReadFile(filepath.Join(config.root, "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		return e
	}
	validator, e := wire.NewValidator(schema)
	if e != nil {
		return errors.New("canonical contract admission failed")
	}
	apiJSON, e := os.ReadFile(filepath.Join(config.root, "contracts/openapi/public.openapi.json"))
	if e != nil {
		return e
	}
	storyJSON, e := os.ReadFile(filepath.Join(config.root, "contracts/examples/accepted/D1DevelopmentStory.json"))
	if e != nil {
		return e
	}
	admitter := presentation.NewAdmitter(validator, time.Now)
	story, e := composition.NewDevelopmentStory(true, storyJSON, validator, admitter)
	if e != nil {
		return e
	}
	stage = "application login admission"
	parsed, e := pgxpool.ParseConfig(config.databaseURL)
	if e != nil {
		return errors.New("invalid application connection")
	}
	dbIP := net.ParseIP(parsed.ConnConfig.Host)
	if dbIP == nil || !dbIP.IsLoopback() {
		return errors.New("development database must be literal loopback")
	}
	parsed.MaxConns = 12
	parsed.MinConns = 1
	parsed.MaxConnLifetime = 20 * time.Minute
	pool, e := pgxpool.NewWithConfig(ctx, parsed)
	if e != nil {
		return errors.New("application connection failed")
	}
	defer pool.Close()
	if e = composition.ValidateApplicationConnection(ctx, pool); e != nil {
		return e
	}
	if _, e = wire.CanonicalHash([]byte(config.attachmentJSON)); e != nil {
		return errors.New("invalid external attachment")
	}
	var expected operationsDomain.Attachment
	if json.Unmarshal([]byte(config.attachmentJSON), &expected) != nil {
		return errors.New("invalid external attachment")
	}
	stage = "separate discovery login admission"
	discoveryConnection, discoveryLogin, e := discoveryPool(ctx, config.discoveryURL, expected)
	if e != nil {
		return e
	}
	defer discoveryConnection.Close()
	accountHash, e := developmentAccountsHashWithOperator(config.accountJSON, config.authorAccountJSON, config.operatorAccountJSON)
	if e != nil {
		return errors.New("invalid fixed account metadata")
	}
	var account identity.DevelopmentAccount
	if json.Unmarshal([]byte(config.accountJSON), &account) != nil {
		return errors.New("invalid fixed account metadata")
	}
	var author identity.DevelopmentAccount
	if config.authorAccountJSON != "" && json.Unmarshal([]byte(config.authorAccountJSON), &author) != nil {
		return errors.New("invalid fixed AUTHOR metadata")
	}
	var operator identity.DevelopmentAccount
	if config.operatorAccountJSON != "" && json.Unmarshal([]byte(config.operatorAccountJSON), &operator) != nil {
		return errors.New("invalid fixed OPERATOR metadata")
	}
	stage = "single-use fresh attachment admission"
	if config.startup == "fresh" {
		e = consumeBootstrap(ctx, pool, expected, config.nonce, accountHash, discoveryLogin)
	} else {
		stage = "read-only existing attachment admission"
		e = verifyBootstrap(ctx, pool, expected, config.nonce, accountHash, discoveryLogin)
	}
	if e != nil {
		return e
	}
	manager, e := platform.NewManager(pool, platform.DefaultOptions())
	if e != nil {
		return e
	}
	base := operationsDB.NewUnitOfWork(manager)
	now := time.Now().UTC()
	remaining := account.ExpiresAt.Sub(now)
	if remaining <= 0 || remaining > time.Hour {
		return errors.New("fixed original account expiry required")
	}
	issuer, e := development.NewIssuer([]byte(config.issuerKey), true, remaining)
	if e != nil {
		return e
	}
	identityService := identity.NewService(issuer, identityDB.NewMembershipReader())
	scope := core.Scope{TenantID: account.TenantID, PrincipalID: account.PrincipalID, Region: account.Region}
	commerceService := commerce.New(commerceDB.New())
	worldService := world.NewServiceWithPublicationHasher(worldDB.NewRepository(), worldPublicationHash.Hasher{})
	memoryRepository := memoryDB.NewRepository(validator)
	memoryService := memory.NewService(memoryRepository)
	preferenceService := memory.NewPreferenceService(memoryRepository, preferenceCodec.NewDecoder(validator))
	interactionService := interaction.NewService(interactionDB.NewRepository())
	store := operationsDB.NewStore()
	witness, e := operationsDB.NewAttachedPrimaryWitness(expected, 1, true)
	if e != nil {
		return e
	}
	stage = "fresh fixture account and wallet seed"
	if config.startup == "resume" {
		stage = "read-only existing account and worker verification"
	}
	knowledge, e := base.Within(ctx, scope, func(tx context.Context) error {
		actual, e := operationsDB.PrimaryAttachment(tx)
		if e != nil || actual.DatabaseName != expected.DatabaseName || actual.DatabaseOID != expected.DatabaseOID || !actual.PostmasterStartedAt.Equal(expected.PostmasterStartedAt) || actual.InRecovery {
			return errors.New("external attachment mismatch")
		}
		if config.startup == "fresh" {
			if e = identityService.InitializeDevelopmentAccount(tx, account, true, now); e != nil {
				return e
			}
			if _, e = commerceService.SeedDevelopmentWallet(tx, commerce.OwnerScope{TenantID: account.TenantID, PrincipalID: account.PrincipalID, Region: account.Region}, "CREDIT", "dreamecho-local-initial-credit", 100, true); e != nil {
				return e
			}
			if e = witness.InitializeDevelopmentAuthority(tx, scope, account.ExpiresAt); e != nil {
				return e
			}
			return store.InitializeDevelopmentWorkerService(tx, discoveryLogin, account.Region, true)
		}
		if e = identityService.VerifyDevelopmentAccount(tx, account, true); e != nil {
			return e
		}
		if e = store.VerifyDevelopmentWorkerService(tx, discoveryLogin, account.Region, 1, true); e != nil {
			return e
		}
		authority, e := store.Authority(tx, scope, false)
		if e != nil {
			return e
		}
		if _, e = witness.Verify(tx, scope, authority); e != nil {
			return e
		}
		_, e = commerceService.ReadWallet(tx, commerce.OwnerScope{TenantID: account.TenantID, PrincipalID: account.PrincipalID, Region: account.Region}, "CREDIT")
		return e
	})
	if e != nil || knowledge != core.Committed {
		return errors.New("fresh fixture seed was not acknowledged")
	}
	if config.studioAddress != "" {
		stage = "independent original AUTHOR admission"
		authorScope := core.Scope{TenantID: author.TenantID, PrincipalID: author.PrincipalID, Region: author.Region}
		knowledge, e = base.Within(ctx, authorScope, func(tx context.Context) error {
			if config.startup == "fresh" {
				if e := identityService.InitializeDevelopmentAuthorAccount(tx, author, true, now); e != nil {
					return e
				}
				return witness.InitializeDevelopmentAuthority(tx, authorScope, author.ExpiresAt)
			}
			if e := identityService.VerifyDevelopmentAuthorAccount(tx, author, true); e != nil {
				return e
			}
			authority, e := store.Authority(tx, authorScope, false)
			if e != nil {
				return e
			}
			_, e = witness.Verify(tx, authorScope, authority)
			return e
		})
		if e != nil || knowledge != core.Committed {
			return errors.New("independent AUTHOR admission was not acknowledged")
		}
	}
	if config.operatorAddress != "" {
		stage = "independent original OPERATOR admission"
		operatorScope := core.Scope{TenantID: operator.TenantID, PrincipalID: operator.PrincipalID, Region: operator.Region}
		knowledge, e = base.Within(ctx, operatorScope, func(tx context.Context) error {
			if config.startup == "fresh" {
				if e := identityService.InitializeDevelopmentOperatorAccount(tx, operator, true, now); e != nil {
					return e
				}
				return witness.InitializeDevelopmentAuthority(tx, operatorScope, operator.ExpiresAt)
			}
			if e := identityService.VerifyDevelopmentOperatorAccount(tx, operator, true); e != nil {
				return e
			}
			authority, e := store.Authority(tx, operatorScope, false)
			if e != nil {
				return e
			}
			_, e = witness.Verify(tx, operatorScope, authority)
			return e
		})
		if e != nil || knowledge != core.Committed {
			return errors.New("independent OPERATOR admission was not acknowledged")
		}
	}
	if initializeAuthorSynthetic {
		stage = "fresh AUTHOR synthetic service registration"
		return initializeAuthorSyntheticFixture(ctx, config.authorSynthetic, expected, core.Scope{TenantID: author.TenantID, PrincipalID: author.PrincipalID, Region: author.Region}, validator, store, witness)
	}
	stage = "registered discovery witness admission"
	workerDiscovery := operationsDB.NewWorkerDiscovery(discoveryConnection)
	discoveryWitness, e := workerDiscovery.DiscoveryWitness(ctx)
	if e != nil || discoveryWitness.ServiceLogin != discoveryLogin || discoveryWitness.Region != account.Region {
		return errors.New("registered discovery witness differs from original service")
	}
	stage = "guarded runtime composition"
	if config.privatePlaytest {
		stage = "original private playtest participant admission"
		if e = admitDevelopmentPlaytestParticipants(ctx, base, identityService, issuer, account, author, accountHash, config.startup, now); e != nil {
			return e
		}
	}
	contentService := content.NewService(contentDB.NewStore(), contentDefinition.NewDecoder(validator))
	entryGate := core.NewDisabledPrivatePlaytestGate(worldService)
	if config.privatePlaytest {
		entryGate = core.NewPrivatePlaytestGate(identityService, contentService, worldService, store, witness)
	}
	// Retirement of already anchored grants remains independent of the active
	// feature switch. Disabling new playtests must not disable lawful erasure.
	cleanupUOW, e := composition.NewPlaytestCleanupUnitOfWork(ctx, pool)
	if e != nil {
		return e
	}
	cleanup := core.NewPlaytestCleanupService(operationsDB.NewPlaytestCleanupStore(pool), cleanupUOW)
	stopCleanup := superviseDevelopmentPlaytestCleanup(ctx, cleanup)
	defer stopCleanup()
	guard := composition.NewGuardedUnitOfWork(base, identityService, time.Now)
	price, e := composition.NewDevelopmentPricePolicy(true)
	if e != nil {
		return e
	}
	decoder := candidates.NewDecoder(validator)
	var mediaDelivery *asset.Service
	var playerMediaInstallation *playerMediaExecutionInstallation
	var imageVideoInstallation *imageVideoExecutionInstallation
	coordinator := core.New(core.Config{UnitOfWork: guard, Store: store, Authority: witness, PricePolicy: price, CandidateDecoder: decoder, ActorPrivateHasher: actorPrivateHash.Hasher{}, PresentationCompiler: presentation.NewCompiler(validator, presentation.Config{DevelopmentFixture: true, ContentVersion: story.ContentHash()}), World: worldService, Memory: memoryService, Commerce: commerceService, Interaction: interactionService, Now: time.Now, WorkerServiceLogin: discoveryLogin, EntryGate: entryGate, CommittedExperienceCaptureEnabled: true, PresentationMediaBinder: func(tx context.Context, v core.Scope, raw []byte) ([]byte, error) {
		if mediaDelivery == nil {
			return raw, nil
		}
		mediaScope := asset.Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, InstanceID: v.InstanceID, BranchID: v.BranchID}
		bound, mediaErr := mediaDelivery.AttachPresentationMedia(tx, mediaScope, raw)
		if mediaErr != nil {
			return nil, mediaErr
		}
		if !config.portraitEnabled {
			return bound, nil
		}
		return mediaDelivery.AttachPortraitPerformance(tx, mediaScope, bound)
	}})
	runtime, e := runtimebridge.NewClient(runtimebridge.ClientConfig{Endpoint: config.runtimeEndpoint, ServiceBearer: config.bearer, DevelopmentLoopback: true, Timeout: 30 * time.Second}, validator)
	if e != nil {
		return e
	}
	defer runtime.Close()
	playerResources, e := preparePlayerTextInstallation(config.playerText, runtimebridge.ClientConfig{Endpoint: config.runtimeEndpoint, ServiceBearer: config.bearer, DevelopmentLoopback: true, Timeout: 90 * time.Second}, validator, []byte(config.runtimeKey))
	if e != nil {
		return e
	}
	if playerResources != nil {
		defer playerResources.Close()
	}
	playerExecution, e := playerResources.service(store, config.playerText.FinalizationReserve)
	if e != nil {
		return e
	}
	engineFactory := func(executionCoordinator *core.Service) (*core.TurnEngine, error) {
		return core.NewTurnEngine(core.TurnEngineConfig{Coordinator: executionCoordinator, Runtime: runtime, PlayerText: playerExecution, Candidates: decoder, PolicyVersion: identityHash(map[string]any{"policy": "dreamecho.development.actor.v1"}), BudgetVersion: identityHash(memory.ContextBudgetPolicy(65536)), RouteHash: identityHash(map[string]any{"provider": "deterministic-fixture:test-only", "endpoint": "loopback"}), MaxContextBytes: 65536, Deadline: 90 * time.Second, PrepareStep: func(s core.RuntimeStepSnapshot, command core.DispatchCommand) (core.DispatchCommand, core.DispatchAssembler, memory.SourceManifest, error) {
			a, e := runtimebridge.NewAssembler(validator, []byte(config.runtimeKey), runtimebridge.StepInput{Context: s.Context, Input: s.Input, IntentJSON: s.IntentJSON, ProviderIdentity: "deterministic-fixture:test-only", ProviderIdempotencyKey: "dreamecho-provider-" + command.ProviderCallID, CostUpperBound: "0", CostCurrency: "USD", Lifetime: 90 * time.Second})
			if e != nil {
				return command, nil, memory.SourceManifest{}, e
			}
			return a.Bind(command), a, a.Manifest(), nil
		}})
	}
	workerID, e := typedID("worker")
	if e == nil && playerResources != nil {
		registeredWorker := ""
		k, readErr := base.Within(ctx, scope, func(tx context.Context) error {
			for _, authorizationID := range config.playerText.ModelAuthorizations {
				a, readErr := store.ReadPlayerTextAuthorization(tx, scope, authorizationID)
				if readErr != nil {
					return readErr
				}
				if registeredWorker != "" && registeredWorker != a.WorkerID {
					return errPlayerTextInstallationConfiguration
				}
				registeredWorker = a.WorkerID
			}
			return nil
		})
		if readErr != nil || k != core.Committed || registeredWorker == "" {
			return errPlayerTextInstallationConfiguration
		}
		workerID = registeredWorker
	}
	if e != nil {
		return e
	}
	worker, e := core.NewWorkerService(core.WorkerServiceConfig{Coordinator: coordinator, BaseUnitOfWork: base, Identity: identityService, Discovery: workerDiscovery, WorkerID: workerID, LeaseDuration: config.workerLease, Engine: engineFactory})
	if e != nil {
		return e
	}
	memoryLearning, e := installMemoryLearning(ctx, worker, discoveryConnection, memoryService)
	if e != nil {
		return e
	}
	defer memoryLearning.Close()
	renewEvery := config.workerLease / 3
	if renewEvery > 20*time.Second {
		renewEvery = 20 * time.Second
	}
	scheduler, e := composition.NewDurableScheduler(composition.DurableSchedulerConfig{Context: ctx, Worker: worker, Workers: 2, QueueSize: 32, PollInterval: 500 * time.Millisecond, RenewInterval: renewEvery, BeforeExecute: func(execution context.Context, job core.WorkerJob) error {
		if config.claimPause == 0 {
			return nil
		}
		timer := time.NewTimer(config.claimPause)
		defer timer.Stop()
		select {
		case <-execution.Done():
			return execution.Err()
		case <-timer.C:
			return nil
		}
	}, Observe: func(event composition.DurableSchedulerEvent) {
		if event.Phase == "execute" || event.Phase == "close_exhausted" {
			fmt.Printf("DreamEcho durable worker phase: %s / %s\n", event.Phase, event.Knowledge)
		}
	}})
	if e != nil {
		return e
	}
	defer scheduler.Close()
	cursors, e := cursor.NewCodec(config.cursorKey, validator)
	if e != nil {
		return e
	}
	characterCursors, e := contentDefinition.NewCharacterCursorCodec(config.cursorKey, 10*time.Minute)
	if e != nil {
		return e
	}
	characterService := content.NewCharacterService(contentDB.NewStore(), contentDefinition.NewDecoder(validator), characterCursors)
	draftCursors, e := contentDefinition.NewDraftCatalogCursorCodec(config.cursorKey, 10*time.Minute)
	if e != nil {
		return e
	}
	draftCatalog := content.NewDraftCatalogService(contentDB.NewStore(), draftCursors)
	publicConfig := core.PublicCoreConfig{UnitOfWork: guard, RetailPurchaseAuthority: operationsDB.NewRetailPurchaseAuthorityStore(), BIAsyncStore: operationsDB.NewBIAsyncStore(), CommunityAuthority: operationsDB.NewCommunityAuthorityStore(), World: worldService, Memory: memoryService, Preferences: preferenceService, Commerce: commerceService, Content: contentService, Characters: characterService, DraftCatalog: draftCatalog, PerformancePolicies: core.NewPerformancePolicyCatalogService(operationsDB.NewPerformancePolicyCatalogStore(), validator), CustomerPerformance: core.NewCustomerPerformanceService(operationsDB.NewCustomerPerformancePolicyStore(), validator), PerformanceAccounts: commerce.NewPerformanceAccountService(commerceDB.NewPerformanceAccountStore(), validator, commerce.PerformanceAccountOptions{DevelopmentFixtureGrantsEnabled: config.developmentEntitlementFixtures}), PerformanceQuotes: commerce.NewPerformanceQuoteService(commerceDB.NewPerformanceQuoteStore(), validator, commerce.PerformanceQuoteOptions{DevelopmentFixtureBenefitsEnabled: config.developmentEntitlementFixtures}), PerformanceQuoteFixtureBenefits: config.developmentEntitlementFixtures, PerformanceOperations: commerce.NewPerformanceOperationService(commerceDB.NewPerformanceOperationStore(), validator, commerce.PerformanceOperationOptions{DevelopmentFixtureBenefitsEnabled: config.developmentEntitlementFixtures}), GenerationSources: content.NewGenerationSourceService(contentDB.NewGenerationStore(), validator), Identity: identityService, WalletCurrency: "CREDIT", Coordinator: coordinator, WorldEntries: story, Quotes: core.NewQuoteIssuer(commerceService, price, time.Now), Validator: validator, PresentationAdmitter: admitter, StreamCursors: cursors, PrivatePlaytestEnabled: config.privatePlaytest, EntryGate: entryGate, OnAccepted: func(request context.Context, s core.Scope, a interaction.Accepted) {
		scheduler.Wake()
	}}
	if playerExecution != nil {
		publicConfig.PlayerRetailTurns = core.NewPlayerRetailTurnService(publicConfig.CustomerPerformance, publicConfig.PerformanceQuotes, commerce.NewPlayerTurnService(commerceDB.NewPlayerTurnStore(), publicConfig.PerformanceQuotes, validator), validator)
	}
	publicConfig.WorldSourceArchives = content.NewWorldSourceArchiveService(contentDB.NewStore(), validator)
	publicConfig.UsageAnalytics = store
	stage = "registered AUTHOR synthetic composition"
	publicConfig.PublicationUGC = content.NewPublicationUGCService(contentDB.NewStore(), contentService, characterService, contentDefinition.NewDecoder(validator), publicationhash.Hasher{})
	entryGate.ConfigureApprovedExperiment(publicConfig.PublicationUGC, coordinator)
	publicConfig.GenerationAdoptions = content.NewGenerationAdoptionService(contentDB.NewStore(), validator, publicConfig.GenerationSources, characterService, contentService)
	authorSynthetic, e := newAuthorSyntheticInstallation(ctx, config.authorSynthetic, expected, core.Scope{TenantID: author.TenantID, PrincipalID: author.PrincipalID, Region: author.Region}, publicConfig, store, witness)
	if e != nil {
		return e
	}
	if authorSynthetic != nil {
		defer authorSynthetic.Close()
		publicConfig.AuthorGenerationAdmitter = authorSynthetic.Coordinator
		publicConfig.AuthorGenerationCanceller = authorSynthetic.Coordinator
		publicConfig.AuthorGenerationReadinessInspector = authorSynthetic.Coordinator
		publicConfig.AuthorGenerationWriteUnitOfWork = authorSynthetic.WriteUnitOfWork
	}
	stage = "registered AUTHOR capability composition"
	authorCapability, e := newAuthorCapabilityInstallation(ctx, config.authorCapability, expected, core.Scope{TenantID: author.TenantID, PrincipalID: author.PrincipalID, Region: author.Region}, publicConfig, store, witness, validator)
	if e != nil {
		return e
	}
	if authorCapability != nil {
		defer authorCapability.Close()
		publicConfig.AuthorGenerationAdmitter = authorCapability.Coordinator
		publicConfig.AuthorGenerationCanceller = authorCapability.Coordinator
		publicConfig.AuthorGenerationReadinessInspector = authorCapability.Coordinator
		publicConfig.AuthorGenerationWriteUnitOfWork = authorCapability.WriteUnitOfWork
	}
	billingInstallation, billingErr := newProviderBillingInstallation(ctx, config.providerBilling, manager, coordinator, commerce.ProviderBillingScope{TenantID: account.TenantID, PrincipalID: account.PrincipalID, Region: account.Region})
	if billingErr != nil {
		return billingErr
	}
	if billingInstallation != nil {
		defer billingInstallation.Close()
	}
	runtimeMetrics, metricsErr := newRuntimeMetrics()
	if metricsErr != nil {
		return metricsErr
	}
	application, e := core.NewInteractionEvidenceApplication(guard, store, identityService, validator, config.cursorKey, core.NewPublicCore(publicConfig), core.InspectionAuthorityConfig{CurrentAuthorityCheck: coordinator.CheckInspectionAuthority, RuntimeMetrics: runtimeMetrics})
	if e != nil {
		return e
	}
	requestAdmission, e := transport.NewAdmissionBudget(transport.AdmissionBudgetConfig{})
	if e != nil {
		return e
	}
	retailInstallation, retailErr := newRetailPurchaseInstallation(config.retailPurchases, manager, core.NewPublicCore(publicConfig), identityService, requestAdmission)
	if retailErr != nil {
		return retailErr
	}
	defer retailInstallation.Close()
	var authorCapabilityQuotes *core.AuthorCapabilityQuoteService
	if authorCapability != nil {
		authorCapabilityQuotes = authorCapability.Quotes
	}
	authorCapabilityHTTP, e := transport.NewAuthorCapabilityQuoteHandler(authorCapabilityQuotes, composition.NewSessionAuthorizer(manager, identityService, time.Now), schema, requestAdmission)
	if e != nil {
		return e
	}
	api, e := transport.New(transport.Config{Metrics: runtimeMetrics, Admission: requestAdmission, SchemaJSON: schema, OpenAPIJSON: apiJSON, Authorizer: composition.NewSessionAuthorizer(manager, identityService, time.Now), Application: application})
	if e != nil {
		return e
	}
	if config.mediaEnabled {
		mediaObjects, mediaErr := assetLocal.Open(config.mediaRoot)
		if mediaErr != nil {
			return mediaErr
		}
		defer mediaObjects.Close()
		playerMediaInstallation, mediaErr = newPlayerMediaExecutionInstallation(ctx, config.playerMedia, publicConfig, validator, mediaObjects, config.mediaLeaseKey, core.Scope{TenantID: account.TenantID, PrincipalID: account.PrincipalID, Region: account.Region})
		if mediaErr != nil {
			return mediaErr
		}
		if playerMediaInstallation != nil {
			defer playerMediaInstallation.Close()
		}
		imageVideoInstallation, mediaErr = newImageVideoExecutionInstallation(ctx, config.imageVideo, publicConfig, validator, mediaObjects, config.mediaLeaseKey, core.Scope{TenantID: account.TenantID, PrincipalID: account.PrincipalID, Region: account.Region}, expected, core.Scope{TenantID: author.TenantID, PrincipalID: author.PrincipalID, Region: author.Region})
		if mediaErr != nil {
			return mediaErr
		}
		if imageVideoInstallation != nil {
			defer imageVideoInstallation.Close()
		}
		mediaPresentation := asset.PresentationAuthority(transport.MediaPresentationAuthority{Application: application})
		if playerMediaInstallation != nil {
			mediaPresentation = transport.PlayerMediaPresentationAuthority{Base: mediaPresentation, Execution: playerMediaInstallation.Service}
		}
		mediaDelivery, mediaErr = asset.NewService(asset.Config{Enabled: true, PortraitEnabled: config.portraitEnabled, PortraitPresentation: transport.MediaPresentationAuthority{Application: application}, AuthoringEnabled: config.authoringAssetsEnabled, AuthoringReviewEnabled: config.authoringAssetReviewEnabled, AuthoringTargets: composition.AuthoringAssetTargetAuthority(contentService, characterService), Authority: func(tx context.Context, v asset.Scope) error {
			return coordinator.CheckInspectionAuthority(tx, core.Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, InstanceID: v.InstanceID, BranchID: v.BranchID})
		}, UnitOfWork: assetDB.NewUnitOfWork(manager), Repository: assetDB.NewRepository(), Objects: mediaObjects, Identity: identityService, Memory: memoryService, Presentation: mediaPresentation, Validator: validator, LeaseKey: config.mediaLeaseKey, Now: time.Now})
		if mediaErr != nil {
			return mediaErr
		}
	}
	mediaHTTP, e := transport.NewMediaHandler(transport.MediaHandlerConfig{Enabled: config.mediaEnabled, Authorizer: composition.NewSessionAuthorizer(manager, identityService, time.Now), Media: mediaDelivery, SchemaJSON: schema})
	if e != nil {
		return e
	}
	var ttsService *core.PlayerMediaExecutionService
	if playerMediaInstallation != nil {
		ttsService = playerMediaInstallation.Service
	}
	ttsHTTP, ttsHTTPErr := transport.NewPlayerMediaExecutionHandler(ttsService, composition.NewSessionAuthorizer(manager, identityService, time.Now), schema)
	if ttsHTTPErr != nil {
		return ttsHTTPErr
	}
	var imageVideoService *core.ImageVideoExecutionService
	if imageVideoInstallation != nil {
		imageVideoService = imageVideoInstallation.Service
	}
	imageVideoHTTP, imageVideoHTTPErr := transport.NewImageVideoExecutionHandler(imageVideoService, composition.NewSessionAuthorizer(manager, identityService, time.Now), schema)
	if imageVideoHTTPErr != nil {
		return imageVideoHTTPErr
	}
	builtinVoiceService, builtinVoiceErr := newProviderBuiltinVoiceService(config.providerBuiltinVoices, publicConfig, ttsService, validator, assetDB.NewUnitOfWork(manager))
	if builtinVoiceErr != nil {
		return builtinVoiceErr
	}
	builtinVoiceHTTP, builtinVoiceHTTPErr := transport.NewProviderBuiltinVoiceHandler(builtinVoiceService, composition.NewSessionAuthorizer(manager, identityService, time.Now), schema)
	if builtinVoiceHTTPErr != nil {
		return builtinVoiceHTTPErr
	}
	authoringAssetHTTP, authoringAssetHTTPErr := transport.NewAuthoringAssetV2Handler(transport.AuthoringAssetV2HandlerConfig{Enabled: config.authoringAssetsEnabled, Authorizer: composition.NewSessionAuthorizer(manager, identityService, time.Now), Assets: mediaDelivery, SchemaJSON: schema})
	if authoringAssetHTTPErr != nil {
		return authoringAssetHTTPErr
	}
	portraitHTTP, portraitHTTPErr := transport.NewPortraitPerformanceV1Handler(transport.PortraitPerformanceV1HandlerConfig{Enabled: config.portraitEnabled, Authorizer: composition.NewSessionAuthorizer(manager, identityService, time.Now), Assets: mediaDelivery, SchemaJSON: schema})
	if portraitHTTPErr != nil {
		return portraitHTTPErr
	}
	communityHTTP, communityErr := newCommunityInstallation(config.community, manager, core.NewPublicCore(publicConfig), identityService, requestAdmission)
	if communityErr != nil {
		return communityErr
	}
	mountMedia := func(fallback http.Handler) http.Handler {
		fallback = mountAuthorCapabilityRoute(fallback, authorCapabilityHTTP)
		fallback = mountImageVideoExecutionRoute(fallback, imageVideoHTTP)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, transport.CommunityPrefix) {
				communityHTTP.ServeHTTP(w, r)
				return
			}
			if strings.HasPrefix(r.URL.Path, transport.RetailPurchasePrefix) {
				retailInstallation.Handler.ServeHTTP(w, r)
				return
			}
			if strings.HasPrefix(r.URL.Path, transport.PortraitPerformanceV1Prefix) {
				portraitHTTP.ServeHTTP(w, r)
				return
			}
			if strings.HasPrefix(r.URL.Path, "/api/dreamecho/v1/authoring-assets/v2/") {
				authoringAssetHTTP.ServeHTTP(w, r)
				return
			}
			if strings.HasPrefix(r.URL.Path, transport.ProviderBuiltinVoicePrefix) {
				builtinVoiceHTTP.ServeHTTP(w, r)
				return
			}
			if strings.HasPrefix(r.URL.Path, transport.PlayerMediaExecutionPrefix) {
				ttsHTTP.ServeHTTP(w, r)
				return
			}
			if strings.HasPrefix(r.URL.Path, "/api/dreamecho/v1/media/") {
				mediaHTTP.ServeHTTP(w, r)
				return
			}
			fallback.ServeHTTP(w, r)
		})
	}
	token, e := issuer.IssuePlayer(account, now)
	if e != nil {
		return e
	}
	bootstrap, _ := json.Marshal(map[string]any{"principalId": account.PrincipalID, "sessionEpoch": account.SessionEpoch, "accessToken": token, "contentHash": story.ContentHash()})
	stage = "loopback development host"
	host, e := composition.NewDevelopmentHostHandler(composition.DevelopmentHostConfig{ExplicitDevelopmentLoopback: true, Host: config.address, StudioHost: config.studioAddress, PlayerDirectory: filepath.Join(config.root, "apps/dreamecho-player-web/dist"), BootstrapJSON: bootstrap, API: mountMedia(api), PrivatePlaytestEnabled: config.privatePlaytest, PlayerRetailTurnsEnabled: playerExecution != nil, MediaEnabled: config.mediaEnabled, RetailPurchasesEnabled: config.retailPurchases.Enabled, CommunityEnabled: config.community.Enabled})
	if e != nil {
		return e
	}
	if closer, ok := host.(io.Closer); ok {
		defer closer.Close()
	}
	stage = "loopback listener"
	server, e := composition.NewLoopbackHTTPServer(config.address, host)
	if e != nil {
		return e
	}
	servers := []*http.Server{server}
	if config.studioAddress != "" {
		authoringAPI, e := transport.New(transport.Config{Metrics: runtimeMetrics, Admission: requestAdmission, SchemaJSON: schema, OpenAPIJSON: apiJSON, Authorizer: composition.NewSessionAuthorizer(manager, identityService, time.Now), Application: application, WorldSourceArchivesEnabled: true})
		if e != nil {
			return e
		}
		token, e := issuer.IssueAuthor(author, now)
		if e != nil {
			return e
		}
		bootstrap, _ := json.Marshal(map[string]any{"kind": "authoring", "principalId": author.PrincipalID, "sessionEpoch": author.SessionEpoch, "accessToken": token})
		studioHost, e := composition.NewDevelopmentStudioHostHandler(composition.DevelopmentStudioHostConfig{ExplicitDevelopmentLoopback: true, Host: config.studioAddress, PlayerHost: config.address, StudioDirectory: filepath.Join(config.root, "apps/dreamecho-studio/dist"), BootstrapJSON: bootstrap, API: mountMedia(authoringAPI), PrivatePlaytestEnabled: config.privatePlaytest, AuthorSyntheticEnabled: authorSynthetic != nil})
		if e != nil {
			return e
		}
		if closer, ok := studioHost.(io.Closer); ok {
			defer closer.Close()
		}
		studioServer, e := composition.NewLoopbackHTTPServer(config.studioAddress, studioHost)
		if e != nil {
			return e
		}
		servers = append(servers, studioServer)
	}
	if config.operatorAddress != "" {
		token, e := issuer.IssueOperator(operator, now)
		if e != nil {
			return e
		}
		bootstrap, _ := json.Marshal(map[string]any{"kind": "operations", "principalId": operator.PrincipalID, "sessionEpoch": operator.SessionEpoch, "accessToken": token})
		operatorHost, e := composition.NewDevelopmentOperationsHostHandler(composition.DevelopmentOperationsHostConfig{ExplicitDevelopmentLoopback: true, Host: config.operatorAddress, PlayerHost: config.address, StudioHost: config.studioAddress, StudioDirectory: filepath.Join(config.root, "apps/dreamecho-studio/dist"), BootstrapJSON: bootstrap, API: mountMedia(api), RetailPurchasesEnabled: config.retailPurchases.Enabled, CommunityEnabled: config.community.Enabled})
		if e != nil {
			return e
		}
		if closer, ok := operatorHost.(io.Closer); ok {
			defer closer.Close()
		}
		operatorServer, e := composition.NewLoopbackHTTPServer(config.operatorAddress, operatorHost)
		if e != nil {
			return e
		}
		servers = append(servers, operatorServer)
	}
	return serveDevelopmentServers(ctx, servers...)
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "DreamEcho Core refused startup or stopped:", e)
		os.Exit(2)
	}
}
