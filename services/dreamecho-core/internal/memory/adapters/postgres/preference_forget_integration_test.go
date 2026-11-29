//go:build integration

package postgres_test

import (
	"context"
	"dreamecho.local/core/internal/memory/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func forgetCommand(fact string, revision uint64, key string) facade.ForgetAddressPreferenceCommand {
	raw, _ := json.Marshal(map[string]any{"factId": fact, "expectedProfileRevision": revision, "reason": "user_requested"})
	return facade.ForgetAddressPreferenceCommand{OperationID: prefID("operation"), SuppressionID: prefID("suppression"), IdempotencyKey: key, RequestJSON: raw, SessionEpoch: 1, AuthorizationVersion: 1}
}
func (f *addressFixture) forget(c facade.ForgetAddressPreferenceCommand) (facade.PreferenceForgetWriteResult, error) {
	var out facade.PreferenceForgetWriteResult
	err := f.tx(func(ctx context.Context) error {
		var e error
		out, e = f.service.ForgetAddressPreference(ctx, f.account, c)
		return e
	})
	return out, err
}
func TestAccountAddressPreferenceForgetClearsTrueHistoryAndAllowsNewSameText(t *testing.T) {
	f := newAddressFixture(t)
	first := addressCommand("Initial", 0, "dreamecho_forget_initial_01")
	if _, e := f.set(first); e != nil {
		t.Fatal(e)
	}
	second := correctionCommand(first.FactID, 1, "Chosen same name", "dreamecho_forget_correct_01")
	if _, e := f.correct(second); e != nil {
		t.Fatal(e)
	}
	before, e := f.current()
	if e != nil {
		t.Fatal(e)
	}
	c := forgetCommand(second.FactID, 2, "dreamecho_forget_original_01")
	forgot, e := f.forget(c)
	if e != nil {
		t.Fatal("explicit current withdrawal was not accepted", e)
	}
	current, e := f.current()
	if e != nil {
		t.Fatal(e)
	}
	if current.Availability != "cleared" || current.ProfileID != before.ProfileID || current.ProfileRevision != 3 || current.Fact != nil || current.SourceManifest.Sources == nil || len(current.SourceManifest.Sources) != 0 || current.Watermark.SourceSequence != 2 || current.GovernanceRevision.ScopeRevision != 3 || current.GovernanceRevision.SourceEpoch != 3 || current.GovernanceRevision.DeletionEpoch != 2 || current.GovernanceRevision.SuppressionEpoch != 2 || current.Watermark.CutoffAt != forgot.Receipt.CreatedAt {
		t.Fatal("withdrawal fabricated empty account or clock", current)
	}
	if current.SourceManifest.ManifestHash != "sha256:49e707e2e8ed354fd1a65adb3be67220718ad5f87f359d3f458a5823037a891f" {
		t.Fatal("empty manifest is not the canonical actual clock", current.SourceManifest.ManifestHash)
	}
	var sources, facts, remainingBodies, world, wallet, dispatch int
	if e = f.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_memory.account_sources WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND lifecycle='ERASED' AND private_body IS NULL),(SELECT count(*) FROM dreamecho_memory.account_preference_facts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND body_state='ERASED' AND text_value IS NULL),(SELECT count(*) FROM dreamecho_memory.account_sources s JOIN dreamecho_memory.account_preference_facts f USING(tenant_id,principal_id,region,source_id) WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND (s.private_body IS NOT NULL OR f.text_value IS NOT NULL)),(SELECT count(*) FROM dreamecho_world.events WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_commerce.ledger_entries WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, f.account.TenantID, f.account.PrincipalID, f.account.Region).Scan(&sources, &facts, &remainingBodies, &world, &wallet, &dispatch); e != nil || sources != 2 || facts != 2 || remainingBodies != 0 || world != 0 || wallet != 0 || dispatch != 0 {
		t.Fatal("withdrawal retained a body or affected another authority", sources, facts, remainingBodies, world, wallet, dispatch, e)
	}
	if forgot.Receipt.ErasedFactID != second.FactID || forgot.Receipt.ErasedSourceID != second.SourceID || forgot.Receipt.ErasedSourceRevision != 1 || forgot.Receipt.SuppressionID != c.SuppressionID || forgot.Receipt.OperationType != facade.PreferenceForgetOperation || forgot.Receipt.ProfileRevision != 3 {
		t.Fatal("withdrawal proof did not identify its retired source", forgot)
	}
	fresh := addressCommand("Chosen same name", 3, "dreamecho_forget_fresh_01")
	created, e := f.set(fresh)
	if e != nil {
		t.Fatal(e)
	}
	if len(created.Receipt.SupersededFactIDs) != 0 || len(created.Receipt.SuppressionIDs) != 0 {
		t.Fatal("fresh set fabricated an old active fact", created)
	}
	after, e := f.current()
	if e != nil || after.ProfileID != before.ProfileID || after.ProfileRevision != 4 || after.Watermark.SourceSequence != 3 || after.GovernanceRevision.SuppressionEpoch != 2 || after.Fact == nil || after.Fact.Source.SourceID == second.SourceID || after.Fact.Text != "Chosen same name" {
		t.Fatal("fresh same text was blocked or clock was fabricated", after, e)
	}
	replay, e := f.forget(c)
	if e != nil || !replay.Replayed || !reflect.DeepEqual(replay.Receipt, forgot.Receipt) {
		t.Fatal("forget original was replaced by latest head", e)
	}
	final, e := f.current()
	if e != nil || final.Fact == nil || final.Fact.Source.SourceID != fresh.SourceID {
		t.Fatal("old forget replay erased a newer source", e)
	}
}

func TestAccountAddressPreferenceForgetTwentyOriginalsAndTwoDeviceCAS(t *testing.T) {
	f := newAddressFixture(t)
	first := addressCommand("Before", 0, "dreamecho_forget_parallel_initial")
	if _, e := f.set(first); e != nil {
		t.Fatal(e)
	}
	c := forgetCommand(first.FactID, 1, "dreamecho_forget_parallel_original")
	var wg sync.WaitGroup
	results := make(chan facade.PreferenceForgetWriteResult, 20)
	failures := make(chan error, 20)
	for range 20 {
		wg.Add(1)
		go func() { defer wg.Done(); out, e := f.forget(c); results <- out; failures <- e }()
	}
	wg.Wait()
	close(results)
	close(failures)
	for e := range failures {
		if e != nil {
			t.Fatal(e)
		}
	}
	var original *facade.PreferenceForgetReceipt
	for out := range results {
		if original == nil {
			receipt := out.Receipt
			original = &receipt
		}
		if !reflect.DeepEqual(*original, out.Receipt) || out.Receipt.ProfileRevision != 2 {
			t.Fatal("twenty originals produced different results")
		}
	}
	fresh := addressCommand("Next", 2, "dreamecho_forget_parallel_fresh")
	if _, e := f.set(fresh); e != nil {
		t.Fatal(e)
	}
	errs := make(chan error, 2)
	start := make(chan struct{})
	go func() {
		<-start
		_, e := f.forget(forgetCommand(fresh.FactID, 3, "dreamecho_forget_competing_01"))
		errs <- e
	}()
	go func() {
		<-start
		_, e := f.correct(correctionCommand(fresh.FactID, 3, "Corrected", "dreamecho_forget_competing_02"))
		errs <- e
	}()
	close(start)
	wins, conflicts := 0, 0
	for range 2 {
		e := <-errs
		if e == nil {
			wins++
		} else if errors.Is(e, facade.ErrPreferenceRevisionConflict) {
			conflicts++
		} else {
			t.Fatal(e)
		}
	}
	if wins != 1 || conflicts != 1 {
		t.Fatal("two devices changed the same current source", wins, conflicts)
	}
	current, e := f.current()
	if e != nil || current.ProfileRevision != 4 {
		t.Fatal("CAS did not leave a single next event", e)
	}
	var commands, journal int
	if e = f.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_memory.account_preference_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_memory.account_governance_journal WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, f.account.TenantID, f.account.PrincipalID, f.account.Region).Scan(&commands, &journal); e != nil || commands != 4 || journal != 2 {
		t.Fatal("duplicate retirement or event", commands, journal, e)
	}
}

func TestAccountAddressPreferenceForgetRejectsWrongTargetScopeAndUnavailableGovernance(t *testing.T) {
	f, b := newAddressFixture(t), newAddressFixture(t)
	if _, e := f.forget(forgetCommand(prefID("fact"), 0, "dreamecho_forget_absent_01")); !errors.Is(e, facade.ErrPreferenceFactNotActive) {
		t.Fatal("absence fabricated withdrawal", e)
	}
	first := addressCommand("Private", 0, "dreamecho_forget_targets_first")
	if _, e := f.set(first); e != nil {
		t.Fatal(e)
	}
	if _, e := f.forget(forgetCommand(first.FactID, 0, "dreamecho_forget_stale_01")); !errors.Is(e, facade.ErrPreferenceRevisionConflict) {
		t.Fatal("wrong revision was not CAS refusal", e)
	}
	if _, e := f.forget(forgetCommand(prefID("fact"), 1, "dreamecho_forget_wrong_fact")); !errors.Is(e, facade.ErrPreferenceFactNotActive) {
		t.Fatal("wrong fact was not precise refusal", e)
	}
	if _, e := b.forget(forgetCommand(first.FactID, 0, "dreamecho_forget_foreign_01")); !errors.Is(e, facade.ErrPreferenceFactNotActive) {
		t.Fatal("foreign owner could withdraw source", e)
	}
	e := b.tx(func(ctx context.Context) error {
		_, err := b.service.ForgetAddressPreference(ctx, f.account, forgetCommand(first.FactID, 1, "dreamecho_forget_false_scope"))
		return err
	})
	if !errors.Is(e, facade.ErrBlocked) {
		t.Fatal("caller DTO overrode transaction scope", e)
	}
	if e = f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_memory.account_governance SET read_ready=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.account.TenantID, f.account.PrincipalID, f.account.Region)
		return e
	}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.forget(forgetCommand(first.FactID, 1, "dreamecho_forget_unavailable")); !errors.Is(e, facade.ErrPreferenceNotReady) {
		t.Fatal("withdrawal bypassed unavailable governance", e)
	}
	var body, fact *string
	if e = f.pool.QueryRow(context.Background(), `SELECT s.private_body,f.text_value FROM dreamecho_memory.account_sources s JOIN dreamecho_memory.account_preference_facts f USING(tenant_id,principal_id,region,source_id) WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.source_id=$4`, f.account.TenantID, f.account.PrincipalID, f.account.Region, first.SourceID).Scan(&body, &fact); e != nil || body == nil || fact == nil {
		t.Fatal("unavailable governance was silently bypassed", e)
	}
}

func TestAccountAddressPreferenceForgetOriginalKindFingerprintAndAlreadyClearedAreDistinct(t *testing.T) {
	f := newAddressFixture(t)
	first := addressCommand("Before", 0, "dreamecho_forget_distinct_initial")
	if _, e := f.set(first); e != nil {
		t.Fatal(e)
	}
	c := forgetCommand(first.FactID, 1, first.IdempotencyKey)
	out, e := f.forget(c)
	if e != nil {
		t.Fatal(e)
	}
	changed := c
	var req map[string]any
	if json.Unmarshal(c.RequestJSON, &req) != nil {
		t.Fatal("request")
	}
	req["expectedProfileRevision"] = 2
	changed.RequestJSON, _ = json.Marshal(req)
	if _, e = f.forget(changed); !errors.Is(e, facade.ErrConflict) {
		t.Fatal("original key borrowed changed request", e)
	}
	if _, e = f.forget(forgetCommand(first.FactID, 2, "dreamecho_forget_cleared_new")); !errors.Is(e, facade.ErrPreferenceFactNotActive) {
		t.Fatal("cleared head created a second empty event", e)
	}
	if _, e = f.correct(correctionCommand(first.FactID, 2, "After", "dreamecho_forget_correct_cleared")); !errors.Is(e, facade.ErrPreferenceFactNotActive) {
		t.Fatal("cleared target still correctable", e)
	}
	decoded, _ := f.service.DecodeForget(c.RequestJSON)
	if e = f.tx(func(ctx context.Context) error {
		_, err := f.service.InspectPreference(ctx, f.account, facade.PreferenceForgetOperation, c.IdempotencyKey, decoded.RequestFingerprint)
		return err
	}); !errors.Is(e, facade.ErrInvalid) {
		t.Fatal("withdrawal borrowed value receipt type", e)
	}
	if _, e = f.set(first); e != nil {
		t.Fatal("same literal key in separate set operation lost original", e)
	}
	replay, e := f.forget(c)
	if e != nil || !reflect.DeepEqual(out.Receipt, replay.Receipt) {
		t.Fatal("original forget metadata changed", e)
	}
}

func TestAccountAddressPreferenceForgetMissingClosureAndResurrectionRollback(t *testing.T) {
	f := newAddressFixture(t)
	first := addressCommand("Private", 0, "dreamecho_forget_sql_initial")
	if _, e := f.set(first); e != nil {
		t.Fatal(e)
	}
	e := f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `UPDATE dreamecho_memory.account_preference_facts SET text_value=NULL,body_state='ERASED' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND fact_id=$4`, f.account.TenantID, f.account.PrincipalID, f.account.Region, first.FactID); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `UPDATE dreamecho_memory.account_sources SET private_body=NULL,lifecycle='ERASED' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND source_id=$4`, f.account.TenantID, f.account.PrincipalID, f.account.Region, first.SourceID); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_suppressions(tenant_id,principal_id,region,suppression_id,facet,purpose,source_id) VALUES($1,$2,$3,$4,'__source_correction__','profile_personalization',$5)`, f.account.TenantID, f.account.PrincipalID, f.account.Region, prefID("operation"), first.SourceID)
		return e
	})
	if e == nil {
		t.Fatal("two redacted bodies and journal committed without original receipt/head")
	}
	current, e := f.current()
	if e != nil || current.Fact == nil || current.Fact.Text != "Private" {
		t.Fatal("orphan redaction partially committed", e)
	}
	c := forgetCommand(first.FactID, 1, "dreamecho_forget_sql_commit")
	out, e := f.forget(c)
	if e != nil {
		t.Fatal(e)
	}
	for name, sql := range map[string]string{
		"source_lifecycle": "UPDATE dreamecho_memory.account_sources SET lifecycle='ACTIVE' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3",
		"source_body":      "UPDATE dreamecho_memory.account_sources SET private_body='restored' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3",
		"receipt_rewrite":  "UPDATE dreamecho_memory.account_preference_commands SET request_fingerprint='sha256:'||repeat('0',64) WHERE tenant_id=$1 AND principal_id=$2 AND region=$3",
		"head_reset":       "UPDATE dreamecho_memory.account_preference_heads SET profile_revision=0 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3",
	} {
		t.Run(name, func(t *testing.T) {
			if e := f.tx(func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				_, e := tx.Exec(ctx, sql, f.account.TenantID, f.account.PrincipalID, f.account.Region)
				return e
			}); e == nil {
				t.Fatal("immutable withdrawal history was rewritten")
			}
		})
	}
	var body, fact *string
	if e = f.pool.QueryRow(context.Background(), `SELECT s.private_body,f.text_value FROM dreamecho_memory.account_sources s JOIN dreamecho_memory.account_preference_facts f USING(tenant_id,principal_id,region,source_id) WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.source_id=$4`, f.account.TenantID, f.account.PrincipalID, f.account.Region, first.SourceID).Scan(&body, &fact); e != nil || body != nil || fact != nil {
		t.Fatal("retired body was restored", e)
	}
	replayed, e := f.forget(c)
	if e != nil || !reflect.DeepEqual(replayed.Receipt, out.Receipt) {
		t.Fatal("negative SQL changed original receipt", e)
	}
}

func TestAccountAddressPreferenceForgetSQLCannotForgeClockReceiptOrRetirement(t *testing.T) {
	f := newAddressFixture(t)
	first := addressCommand("SQL evidence", 0, "dreamecho_forget_guard_first")
	if _, e := f.set(first); e != nil {
		t.Fatal(e)
	}
	c := forgetCommand(first.FactID, 1, "dreamecho_forget_guard_original")
	d, e := f.service.DecodeForget(c.RequestJSON)
	if e != nil {
		t.Fatal(e)
	}
	attempt := func(mode string) error {
		return f.tx(func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			args := []any{f.account.TenantID, f.account.PrincipalID, f.account.Region}
			if mode != "fact_body_not_redacted" {
				if _, e := tx.Exec(ctx, `UPDATE dreamecho_memory.account_preference_facts SET text_value=NULL,body_state='ERASED' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND fact_id=$4`, append(args, first.FactID)...); e != nil {
					return e
				}
			}
			if mode != "source_body_not_redacted" {
				if _, e := tx.Exec(ctx, `UPDATE dreamecho_memory.account_sources SET private_body=NULL,lifecycle='ERASED' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND source_id=$4`, append(args, first.SourceID)...); e != nil {
					return e
				}
			}
			if mode != "missing_journal" {
				if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_suppressions(tenant_id,principal_id,region,suppression_id,facet,purpose,source_id) VALUES($1,$2,$3,$4,'__source_correction__','profile_personalization',$5)`, append(args, c.OperationID, first.SourceID)...); e != nil {
					return e
				}
			}
			fp, target, sequence, revision := d.RequestFingerprint, first.FactID, uint64(1), uint64(2)
			if mode == "wrong_fingerprint" {
				fp = "sha256:" + strings.Repeat("0", 64)
			}
			if mode == "wrong_target" {
				target = prefID("fact")
			}
			if mode == "wrong_source_count" {
				sequence = 2
			}
			if mode == "counter_overflow" {
				revision = facade.PreferenceMaxCounter + 1
			}
			if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_preference_commands(tenant_id,principal_id,region,operation_id,operation_type,idempotency_key,request_fingerprint,profile_id,previous_profile_revision,profile_revision,previous_operation_id,fact_id,source_id,source_revision,content_hash,superseded_fact_id,suppressed_source_id,suppression_id,erased_source_revision,source_sequence,scope_revision,source_epoch,deletion_epoch,suppression_epoch,session_epoch,authorization_version,created_at) VALUES($1,$2,$3,$4,'profile.preference.forget',$5,$6,$7,1,$8,$9,NULL,NULL,NULL,NULL,$10,$11,$12,1,$13,2,2,1,1,1,1,clock_timestamp())`, append(args, c.OperationID, c.IdempotencyKey, fp, first.ProfileID, revision, first.OperationID, target, first.SourceID, c.SuppressionID, sequence)...); e != nil {
				return e
			}
			if mode == "orphan_receipt" {
				return nil
			}
			_, e := tx.Exec(ctx, `UPDATE dreamecho_memory.account_preference_heads SET profile_revision=2,current_operation_id=$4 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, append(args, c.OperationID)...)
			return e
		})
	}
	for _, mode := range []string{"fact_body_not_redacted", "source_body_not_redacted", "missing_journal", "wrong_fingerprint", "wrong_target", "wrong_source_count", "orphan_receipt", "counter_overflow"} {
		t.Run(mode, func(t *testing.T) {
			err := attempt(mode)
			var failure *pgconn.PgError
			if !errors.As(err, &failure) || failure.Code != "23514" {
				t.Fatal("forgery was accepted or failed before the actual constraint barrier", err)
			}
			current, e := f.current()
			if e != nil || current.ProfileRevision != 1 || current.Fact == nil || current.Fact.Source.SourceID != first.SourceID {
				t.Fatal("failed SQL proof left a partial withdrawal", e)
			}
		})
	}
	// Positive control: the same actual SQL shape commits with every proof present.
	if e = attempt("valid"); e != nil {
		t.Fatal("valid SQL original proof failed", e)
	}
	current, e := f.current()
	if e != nil || current.Availability != "cleared" || current.ProfileRevision != 2 {
		t.Fatal("valid proof did not produce a real cleared head", e)
	}
}

func TestAccountAddressPreferenceForgetPublicSuppressionIdentityCannotBeReused(t *testing.T) {
	f := newAddressFixture(t)
	first := addressCommand("Before", 0, "dreamecho_forget_suppression_first")
	if _, e := f.set(first); e != nil {
		t.Fatal(e)
	}
	correction := correctionCommand(first.FactID, 1, "Current", "dreamecho_forget_suppression_correct")
	prior, e := f.correct(correction)
	if e != nil {
		t.Fatal(e)
	}
	duplicate := forgetCommand(correction.FactID, 2, "dreamecho_forget_suppression_duplicate")
	duplicate.SuppressionID = correction.SuppressionID
	if _, e = f.forget(duplicate); !errors.Is(e, facade.ErrConflict) {
		t.Fatal("one public suppression identity described two different retirement operations", e)
	}
	current, e := f.current()
	if e != nil || current.ProfileRevision != 2 || current.Fact == nil || current.Fact.Source.SourceID != correction.SourceID {
		t.Fatal("public identity conflict partially erased the current source", e)
	}
	var commands, journal int
	if e = f.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_memory.account_preference_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_memory.account_governance_journal WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, f.account.TenantID, f.account.PrincipalID, f.account.Region).Scan(&commands, &journal); e != nil || commands != 2 || journal != 1 {
		t.Fatal("public identity conflict changed durable history", commands, journal, e)
	}
	fresh := forgetCommand(correction.FactID, 2, "dreamecho_forget_suppression_fresh")
	written, e := f.forget(fresh)
	if e != nil || written.Receipt.SuppressionID == prior.Receipt.SuppressionIDs[0] {
		t.Fatal("new unique public suppression proof failed", e)
	}
	var mappings int
	if e = f.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_memory.account_preference_commands c JOIN dreamecho_memory.account_governance_journal j USING(tenant_id,principal_id,region,operation_id) WHERE c.tenant_id=$1 AND c.principal_id=$2 AND c.region=$3 AND c.suppression_id IS NOT NULL`, f.account.TenantID, f.account.PrincipalID, f.account.Region).Scan(&mappings); e != nil || mappings != 2 {
		t.Fatal("public suppression IDs do not map to distinct original journals", mappings, e)
	}
}
