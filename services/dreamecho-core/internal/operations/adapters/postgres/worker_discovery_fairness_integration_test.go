//go:build integration

package postgres_test

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sort"
	"sync/atomic"
	"testing"
	"time"

	identityDB "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

type fairDiscoveryFixture struct {
	anchor    *fixture
	login     string
	pool      *pgxpool.Pool
	discovery *adapter.WorkerDiscovery
	available time.Time
	entries   map[string]*fixture
}

func newFairDiscoveryFixture(t *testing.T) *fairDiscoveryFixture {
	t.Helper()
	f := newScopedFixture(t, false, "fair-registry")
	login := "dreamecho_fair_" + digest(t.Name() + f.pool.Config().ConnConfig.Database)[7:23]
	f.tx(func(ctx context.Context) error {
		return adapter.NewStore().InitializeDevelopmentWorkerService(ctx, login, f.scope.Region, true)
	})
	pool := workerLoginPool(t, f, login)
	var available time.Time
	if err := f.pool.QueryRow(context.Background(), `SELECT clock_timestamp()-interval '1 minute'`).Scan(&available); err != nil {
		t.Fatal(err)
	}
	return &fairDiscoveryFixture{anchor: f, login: login, pool: pool, discovery: adapter.NewWorkerDiscovery(pool), available: available, entries: map[string]*fixture{}}
}

// These are actual accepted module records with original immutable scheduling
// timestamps, including legal timestamp/job-ID ties. They exercise discovery,
// not HTTP price authorization or end-to-end generated content acceptance.
func (f *fairDiscoveryFixture) add(t *testing.T, n int, valid bool, at time.Time, jobID string) core.WorkerLocator {
	t.Helper()
	item := newScopedFixture(t, false, fmt.Sprintf("fair-job-%d", n))
	c := item.command("accepted")
	if jobID == "" {
		jobID = fmt.Sprintf("de_job_%026x", n)
	}
	c.JobID = jobID
	item.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, err := item.config.Store.Authority(ctx, item.scope, true); err != nil {
			return err
		}
		if _, err := item.config.Memory.LockGovernance(ctx, memory.Scope(item.scope)); err != nil {
			return err
		}
		branch, err := item.config.World.LockBranch(ctx, world.Scope(item.scope))
		if err != nil {
			return err
		}
		if _, err = item.config.Memory.CreateInputSource(ctx, memory.Scope(item.scope), memory.InputSource{SourceID: c.InputSourceID, Kind: "message", BodyHash: digest(string(c.IntentJSON)), Text: string(c.IntentJSON)}); err != nil {
			return err
		}
		if _, err = item.config.Interaction.Accept(ctx, interaction.Scope(item.scope), interaction.Admission{Identity: c.Identity, OperationID: c.OperationID, ClientMessageID: c.ClientMessageID, IdempotencyKey: c.IdempotencyKey, ExpectedRevision: branch.Revision, AcceptedRevision: branch.Revision, InputSourceID: c.InputSourceID, Locale: "en", AuthorityGeneration: 1, Fence: 1}); err != nil {
			return err
		}
		if err = item.config.World.SetActiveTurn(ctx, world.Scope(item.scope), branch.Revision, "", c.Identity.TurnID); err != nil {
			return err
		}
		a := []any{item.scope.TenantID, item.scope.PrincipalID, item.scope.Region, item.scope.InstanceID, item.scope.BranchID, c.Identity.TurnID, c.Identity.RunID}
		if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_operations.resource_locators(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,operation_id,commit_key,input_fingerprint,resource_id,resource_kind) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$7,'RUN')`, append(a, c.OperationID, c.Identity.CommitKey, c.Identity.InputFingerprint)...); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_operations.jobs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,job_id,job_kind,execution_fence,state,retry_limit,available_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'TURN_EXECUTION',1,'PENDING',3,$9)`, append(a, jobID, at)...); err != nil {
			return err
		}
		if err = adapter.NewStore().AssignJob(ctx, item.scope, domain.Identity(c.Identity), jobID, f.login, 1); err != nil {
			return err
		}
		if err = item.config.Store.AppendEvent(ctx, item.scope, domain.Identity(c.Identity), domain.Event{ID: c.AcceptedEventID, Type: "dreamecho.interaction.turn_accepted.v1", Sequence: 0, Attempt: 1}); err != nil {
			return err
		}
		version := uint64(2)
		if valid {
			version = 1
		}
		if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls(tenant_id,principal_id,region,session_epoch,authorization_version,active) VALUES($1,$2,$3,0,$4,$5)`, item.scope.TenantID, item.scope.PrincipalID, item.scope.Region, version, valid); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until) VALUES($1,$2,$3,$4,'PLAYER',$5,clock_timestamp()+interval '1 hour')`, item.scope.TenantID, item.scope.PrincipalID, item.scope.Region, item.id("membership", "fair"), version)
		if err != nil {
			return err
		}
		if valid {
			return identity.NewService(nil, identityDB.NewMembershipReader()).AuthorizeAcceptedJob(ctx, identity.AcceptedJobAuthorization{TenantID: item.scope.TenantID, PrincipalID: item.scope.PrincipalID, Region: item.scope.Region, SessionEpoch: 0, AuthorizationVersion: 1})
		}
		return nil
	})
	f.entries[c.Identity.TurnID] = item
	return core.WorkerLocator{Scope: item.scope, Identity: domain.Identity(c.Identity), JobID: jobID}
}

func TestWorkerDiscoveryFairSweepReachesAuthorizedTail(t *testing.T) {
	f := newFairDiscoveryFixture(t)
	for n := 0; n < 16; n++ {
		f.add(t, n, false, f.available, "")
	}
	valid := f.add(t, 16, true, f.available, "")
	first, err := f.discovery.Discover(context.Background(), 16)
	if err != nil || len(first) != 16 {
		t.Fatalf("first candidate page: %d %v", len(first), err)
	}
	second, err := f.discovery.Discover(context.Background(), 16)
	if err != nil || len(second) != 1 || second[0] != valid {
		t.Fatalf("revoked page head starved authorized tail: %+v %v", second, err)
	}
}

func TestWorkerDiscoveryFrozenSweepWrapsWithContinuousAdmissions(t *testing.T) {
	f := newFairDiscoveryFixture(t)
	original := make([]core.WorkerLocator, 3)
	for n := range original {
		original[n] = f.add(t, n, false, f.available, "")
	}
	admitted := []core.WorkerLocator{}
	for n := 0; n < 9; n++ {
		page, err := f.discovery.Discover(context.Background(), 1)
		want := original[n%3]
		if n >= 6 {
			want = admitted[n-6]
		}
		if err != nil || len(page) != 1 || page[0] != want {
			t.Fatalf("frozen sweep lost bounded rotation at page %d: %+v want=%+v err=%v", n, page, want, err)
		}
		var at time.Time
		if err = f.anchor.pool.QueryRow(context.Background(), `SELECT clock_timestamp()`).Scan(&at); err != nil {
			t.Fatal(err)
		}
		admitted = append(admitted, f.add(t, 100+n, true, at, ""))
	}
}

func TestWorkerDiscoveryTotalOrderRetainsRepeatedJobIDs(t *testing.T) {
	f := newFairDiscoveryFixture(t)
	same := fmt.Sprintf("de_job_%026x", 999)
	want := []core.WorkerLocator{}
	for n := 0; n < 3; n++ {
		want = append(want, f.add(t, n, true, f.available, same))
	}
	sort.Slice(want, func(i, j int) bool { return want[i].Identity.TurnID < want[j].Identity.TurnID })
	for n := range want {
		page, err := f.discovery.Discover(context.Background(), 1)
		if err != nil || len(page) != 1 || page[0] != want[n] {
			t.Fatalf("equal timestamp/job ID skipped a distinct original at %d: %+v want=%+v err=%v", n, page, want[n], err)
		}
	}
}

func TestWorkerDiscoveryConcurrentCallsShareOneCommittedCursor(t *testing.T) {
	f := newFairDiscoveryFixture(t)
	for n := 0; n < 8; n++ {
		f.add(t, n, true, f.available, "")
	}
	type result struct {
		page []domain.WorkerLocator
		err  error
	}
	results := make(chan result, 8)
	start := make(chan struct{})
	for n := 0; n < 8; n++ {
		go func() {
			<-start
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			page, err := f.discovery.Discover(ctx, 1)
			results <- result{page, err}
		}()
	}
	close(start)
	seen := map[string]bool{}
	for n := 0; n < 8; n++ {
		r := <-results
		if r.err != nil || len(r.page) != 1 || seen[r.page[0].Identity.TurnID] {
			t.Fatalf("concurrent cursor repeated or skipped a confirmed position: %+v %v", r.page, r.err)
		}
		seen[r.page[0].Identity.TurnID] = true
	}
}

func TestWorkerDiscoveryEmptySweepAndRestartHaveNoExecutionAuthority(t *testing.T) {
	f := newFairDiscoveryFixture(t)
	a := f.add(t, 0, true, f.available, "")
	b := f.add(t, 1, true, f.available, "")
	page, err := f.discovery.Discover(context.Background(), 1)
	if err != nil || len(page) != 1 || page[0] != a {
		t.Fatal(page, err)
	}
	restarted := adapter.NewWorkerDiscovery(f.pool)
	page, err = restarted.Discover(context.Background(), 1)
	if err != nil || len(page) != 1 || page[0] != a {
		t.Fatalf("restart did not start a fresh metadata sweep: %+v %v", page, err)
	}
	page, err = f.discovery.Discover(context.Background(), 1)
	if err != nil || len(page) != 1 || page[0] != b {
		t.Fatalf("independent reader changed another cursor: %+v %v", page, err)
	}
	for _, job := range []core.WorkerLocator{a, b} {
		item := f.entries[job.Identity.TurnID]
		closed, err := item.service.Abort(context.Background(), job.Scope, core.AbortCommand{Identity: core.Identity(job.Identity), DecisionID: item.id("decision", "fair-cancel"), AbortDecisionID: item.id("abortdecision", "fair-cancel"), OutboxEventID: item.id("event", "fair-cancel"), Reason: "CANCELED"})
		if err != nil || closed.Snapshot.BusinessOutcome != "ABORTED" {
			t.Fatal("actual original closure", closed, err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	page, err = f.discovery.Discover(ctx, 1)
	if err != nil || len(page) != 0 {
		t.Fatalf("empty sweep did not stop after bounded wrap: %+v %v", page, err)
	}
	newJob := f.add(t, 2, true, f.available, "")
	page, err = f.discovery.Discover(context.Background(), 1)
	if err != nil || len(page) != 1 || page[0] != newJob {
		t.Fatalf("empty cursor prevented future metadata discovery: %+v %v", page, err)
	}
	for _, job := range []core.WorkerLocator{a, b, newJob} {
		item := f.entries[job.Identity.TurnID]
		item.tx(func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			var sends int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7`, job.Scope.TenantID, job.Scope.PrincipalID, job.Scope.Region, job.Scope.InstanceID, job.Scope.BranchID, job.Identity.TurnID, job.Identity.RunID).Scan(&sends); err != nil {
				return err
			}
			if sends != 0 {
				t.Fatalf("metadata replay created a dispatch for original turn %s: %d", job.Identity.TurnID, sends)
			}
			return nil
		})
	}
}

func TestWorkerDiscoveryObservedRegionChangeStartsIndependentSweep(t *testing.T) {
	f := newFairDiscoveryFixture(t)
	a := f.add(t, 0, true, f.available, "")
	f.add(t, 1, true, f.available, "")
	page, err := f.discovery.Discover(context.Background(), 1)
	if err != nil || len(page) != 1 || page[0] != a {
		t.Fatal(page, err)
	}
	for _, region := range []string{"different-region", f.anchor.scope.Region} {
		f.anchor.tx(func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, err := tx.Exec(ctx, `UPDATE dreamecho_operations.worker_services SET region=$2 WHERE service_login=$1`, f.login, region)
			return err
		})
		page, err = f.discovery.Discover(context.Background(), 1)
		if region == "different-region" {
			if err != nil || len(page) != 0 {
				t.Fatalf("old region metadata escaped current RLS: %+v %v", page, err)
			}
		} else if err != nil || len(page) != 1 || page[0] != a {
			t.Fatalf("region return reused another scope's cursor: %+v %v", page, err)
		}
	}
	for _, limit := range []uint32{0, 33} {
		if page, err = f.discovery.Discover(context.Background(), limit); err == nil || len(page) != 0 {
			t.Fatalf("out-of-budget discovery admitted limit %d: %+v %v", limit, page, err)
		}
	}
}

func TestWorkerDiscoveryCancellationDoesNotSkipCommittedPosition(t *testing.T) {
	f := newFairDiscoveryFixture(t)
	a := f.add(t, 0, true, f.available, "")
	b := f.add(t, 1, true, f.available, "")
	page, err := f.discovery.Discover(context.Background(), 1)
	if err != nil || len(page) != 1 || page[0] != a {
		t.Fatal(page, err)
	}
	locker, err := f.anchor.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer locker.Rollback(context.Background())
	if _, err = locker.Exec(context.Background(), `LOCK TABLE dreamecho_operations.jobs IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	firstContext, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := f.discovery.Discover(firstContext, 1); done <- err }()
	blocked := false
	end := time.Now().Add(time.Second)
	for time.Now().Before(end) {
		if err = f.anchor.pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE usename=$1 AND wait_event_type='Lock')`, f.login).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !blocked {
		t.Fatal("real metadata query did not wait for the table lock")
	}
	short, stop := context.WithTimeout(context.Background(), 50*time.Millisecond)
	started := time.Now()
	_, secondErr := f.discovery.Discover(short, 1)
	stop()
	if secondErr == nil || time.Since(started) > 500*time.Millisecond {
		t.Fatalf("cursor gate ignored canceled waiter: %v", secondErr)
	}
	cancel()
	select {
	case err = <-done:
		if err == nil {
			t.Fatal("canceled read committed a page")
		}
	case <-time.After(time.Second):
		t.Fatal("canceled metadata read did not finish")
	}
	if err = locker.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	page, err = f.discovery.Discover(context.Background(), 1)
	if err != nil || len(page) != 1 || page[0] != b {
		t.Fatalf("canceled page changed last confirmed cursor: %+v %v", page, err)
	}
}

// Packet framing is a fault on the actual PostgreSQL connection. It never
// supplies a query answer. The server's real COMMIT reply is withheld once.
type discoveryCommitAckConn struct {
	net.Conn
	armed, fired  *atomic.Bool
	input, output []byte
	terminal      error
}

func (c *discoveryCommitAckConn) Read(dst []byte) (int, error) {
	for len(c.output) == 0 {
		for len(c.input) >= 5 {
			size := int(binary.BigEndian.Uint32(c.input[1:5]))
			if size < 4 || size > 1024*1024 {
				return 0, io.ErrUnexpectedEOF
			}
			total := size + 1
			if len(c.input) < total {
				break
			}
			if c.input[0] == 'C' && string(c.input[5:total]) == "COMMIT\x00" && c.armed.CompareAndSwap(true, false) {
				c.fired.Store(true)
				c.input = nil
				c.terminal = io.EOF
				_ = c.Conn.Close()
				break
			}
			c.output = append(c.output, c.input[:total]...)
			c.input = c.input[total:]
		}
		if len(c.output) > 0 {
			break
		}
		if c.terminal != nil {
			return 0, c.terminal
		}
		buffer := make([]byte, 8192)
		n, err := c.Conn.Read(buffer)
		if n > 0 {
			c.input = append(c.input, buffer[:n]...)
		}
		if err != nil {
			c.terminal = err
		}
	}
	n := copy(dst, c.output)
	c.output = c.output[n:]
	return n, nil
}
func TestWorkerDiscoveryUnknownCommitReturnsNoPageAndDoesNotAdvance(t *testing.T) {
	f := newFairDiscoveryFixture(t)
	a := f.add(t, 0, true, f.available, "")
	b := f.add(t, 1, true, f.available, "")
	var armed, fired atomic.Bool
	config := f.pool.Config().Copy()
	config.ConnConfig.DialFunc = func(ctx context.Context, network, address string) (net.Conn, error) {
		connection, err := (&net.Dialer{}).DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		return &discoveryCommitAckConn{Conn: connection, armed: &armed, fired: &fired}, nil
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	discovery := adapter.NewWorkerDiscovery(pool)
	page, err := discovery.Discover(context.Background(), 1)
	if err != nil || len(page) != 1 || page[0] != a {
		t.Fatal(page, err)
	}
	armed.Store(true)
	page, err = discovery.Discover(context.Background(), 1)
	if err == nil || len(page) != 0 || !fired.Load() {
		t.Fatalf("unknown real COMMIT acknowledgement delivered a page: %+v %v fired=%t", page, err, fired.Load())
	}
	page, err = discovery.Discover(context.Background(), 1)
	if err != nil || len(page) != 1 || page[0] != b {
		t.Fatalf("unknown read COMMIT skipped original candidate: %+v %v", page, err)
	}
}
