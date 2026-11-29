//go:build integration

package postgres_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	platform "dreamecho.local/core/platform/postgres"
)

// Exercises only real Core source APIs and a real owned PG scoped clock.
func TestProjectionClockConcurrentSourcesActualPostgres(t *testing.T) {
	ctx := context.Background()
	f := newLineageFixture(t)
	var initial int64
	var initialClocks int
	f.within(func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		return tx.QueryRow(ctx, `SELECT count(*),coalesce(max(head),0) FROM dreamecho_memory.projection_clocks WHERE (tenant_id,principal_id,region,instance_id,branch_id)=($1,$2,$3,$4,$5)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.scope.InstanceID, f.scope.BranchID).Scan(&initialClocks, &initial)
	})
	if initialClocks > 1 {
		t.Fatal("duplicate scoped clocks")
	}
	// On a fresh fixture the first real source exercises the initialization path.
	labels := make([]string, 20)
	ids := make([]string, 20)
	for i := range labels {
		labels[i] = fmt.Sprintf("%s-clock-source-%02d", t.Name(), i)
		ids[i] = lineageID("source", labels[i])
	}
	start := make(chan struct{})
	failures := make(chan error, len(labels))
	var wg sync.WaitGroup
	for _, label := range labels {
		label := label
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			k, e := f.manager.Within(ctx, f.scope, func(ctx context.Context) error { _, err := f.source(ctx, label); return err })
			if e != nil || k != platform.Committed {
				failures <- fmt.Errorf("source transaction %s: %v", k, e)
			}
		}()
	}
	close(start)
	wg.Wait()
	close(failures)
	for e := range failures {
		t.Error(e)
	}
	if t.Failed() {
		return
	}
	f.within(func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		var clocks, changes, uniqueIDs, uniqueSeq int
		var head, minSeq, maxSeq int64
		e = tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_memory.projection_clocks WHERE (tenant_id,principal_id,region,instance_id,branch_id)=($1,$2,$3,$4,$5)),(SELECT coalesce(max(head),0) FROM dreamecho_memory.projection_clocks WHERE (tenant_id,principal_id,region,instance_id,branch_id)=($1,$2,$3,$4,$5)),count(*),count(DISTINCT source_id),count(DISTINCT sequence),coalesce(min(sequence),0),coalesce(max(sequence),0) FROM dreamecho_memory.source_changes WHERE (tenant_id,principal_id,region,instance_id,branch_id)=($1,$2,$3,$4,$5) AND source_id=ANY($6::text[]) AND change_kind='ACTIVE'`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.scope.InstanceID, f.scope.BranchID, ids).Scan(&clocks, &head, &changes, &uniqueIDs, &uniqueSeq, &minSeq, &maxSeq)
		if e != nil {
			return e
		}
		if clocks != 1 || head != initial+20 || changes != 20 || uniqueIDs != 20 || uniqueSeq != 20 || minSeq != initial+1 || maxSeq != initial+20 {
			return fmt.Errorf("clock initialRows=%d initial=%d rows=%d head=%d changes=%d sourceIDs=%d sequences=%d min=%d max=%d", initialClocks, initial, clocks, head, changes, uniqueIDs, uniqueSeq, minSeq, maxSeq)
		}
		return nil
	})
}
