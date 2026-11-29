//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"dreamecho.local/core/internal/memory/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
)

func TestStoryProfilesFilterL4BeforeLimitAndDoNotCreateKnowledge(t *testing.T) {
	options := platform.DefaultOptions()
	options.TransactionTimeout = 30 * time.Second
	manager, service, scope, s := memoryFixture(t, "story-profile-before-limit", options)
	turn, run := "de_turn_8bca780b4f839012cfe01b3380", "de_run_8bca780b4f839012cfe01b3380"
	_, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if e := seedRun(ctx, s, turn, run); e != nil {
			return e
		}
		ref, e := service.CreateInputSource(ctx, s, facade.InputSource{SourceID: id("source"), Kind: "memory", ObserverID: scope.ObserverID, Text: "fixture working state", BodyHash: hash("fixture working state")})
		if e != nil {
			return e
		}
		g, e := service.LockGovernance(ctx, s)
		if e != nil {
			return e
		}
		manifest := facade.SourceManifest{Sources: []facade.SourceRef{ref}, GovernanceRevision: g.Revision}
		raw, _ := json.Marshal(map[string]any{"sources": manifest.Sources, "governanceRevision": manifest.GovernanceRevision})
		manifest.ManifestHash, _ = wire.CanonicalHash(raw)
		for n := 1; n <= 129; n++ {
			memoryID := fmt.Sprintf("de_memory_%026d", n)
			body := map[string]any{"memoryId": memoryID, "ownerPrincipalId": s.PrincipalID, "scope": map[string]any{"tenantId": s.TenantID, "instanceId": s.InstanceID, "branchId": s.BranchID}, "observerCharacterId": scope.ObserverID, "sourceManifest": manifest, "governanceRevision": g.Revision, "recordedAt": g.CutoffAt, "validPeriod": map[string]any{"startsAt": g.CutoffAt.Add(-time.Minute)}, "lifecycle": "active", "revision": 1, "layer": "l1_working", "runId": run, "currentIntent": "fixture working state", "expiresAt": g.CutoffAt.Add(time.Hour)}
			raw, _ = json.Marshal(body)
			if e = service.PutMemoryRecord(ctx, s, facade.MemoryRecord{MemoryID: memoryID, Layer: "L1", SubjectKind: "CHARACTER", SubjectID: s.PrincipalID, ObserverID: scope.ObserverID, SourceID: ref.SourceID, SourceRevision: ref.SourceRevision, EvidenceStatus: "claimed", Projection: raw, EventTime: g.CutoffAt, ValidFrom: g.CutoffAt.Add(-time.Minute)}); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		before, e := service.LockGovernanceMetadata(ctx, s)
		if e != nil {
			return e
		}
		snapshot, e := service.ReadStoryProfiles(ctx, s, facade.StoryProfilesQuery{ObserverID: scope.ObserverID, SceneID: id("scene"), WorldRevision: 0})
		if e != nil {
			return e
		}
		var value struct {
			Evidence                            []json.RawMessage
			PlayerPersona, CharacterPerspective struct{ Facts []json.RawMessage }
		}
		if json.Unmarshal(snapshot.JSON, &value) != nil || len(value.Evidence) != 0 || len(value.PlayerPersona.Facts) != 0 || len(value.CharacterPerspective.Facts) != 0 {
			t.Fatal("mixed layer records leaked or truncated story profiles")
		}
		after, e := service.LockGovernanceMetadata(ctx, s)
		if e != nil {
			return e
		}
		if before.SourceSequence != after.SourceSequence || before.ProfileRevision != after.ProfileRevision || before.Revision != after.Revision {
			t.Fatal("read created source/profile changes")
		}
		if snapshot.Watermark.SourceSequence != before.SourceSequence || !snapshot.ExpiresAt.After(snapshot.IssuedAt) || snapshot.ExpiresAt.Sub(snapshot.IssuedAt) > 30*time.Second {
			t.Fatal("false watermark or lease")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestStoryProfilesReadWorksWhenFutureLearningPausedButCannotSwitchObserver(t *testing.T) {
	manager, service, scope, s := memoryFixture(t, "story-profile-read-paused")
	_, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		current, e := service.ReadLearningSettings(ctx, s)
		if e != nil {
			return e
		}
		_, e = service.SetLearningSettings(ctx, s, facade.LearningSettingsCommand{OperationID: id("operation"), IdempotencyKey: "story-profile-read-paused", RequestFingerprint: hash("pause future learning"), LearningEnabled: false, ExpectedGovernanceRevision: current.GovernanceRevision})
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		_, e := service.ReadStoryProfiles(ctx, s, facade.StoryProfilesQuery{ObserverID: scope.ObserverID, SceneID: id("scene")})
		return e
	})
	if err != nil {
		t.Fatalf("learning pause incorrectly blocked saved-view read: %v", err)
	}
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		_, e := service.ReadStoryProfiles(ctx, s, facade.StoryProfilesQuery{ObserverID: alternate("character"), SceneID: id("scene")})
		return e
	})
	if !errors.Is(err, facade.ErrBlocked) {
		t.Fatalf("transaction observer widened: %v", err)
	}
}

// This is a real source-certificate test, not a synthetic counter comparison.
// Complete L4 reads keep the ordinary exact Ref rule, so an old fact cannot be
// revived by making three current grants appear again after a negative change.
func TestStoryProfilesStrictOriginalSourceCertificateSurvivesUnrelatedChangesButNotRegrant(t *testing.T) {
	manager, service, scope, s := memoryFixture(t, "story-profile-original-permissions")
	var original facade.SourceRef
	grant := func(ctx context.Context, source, record string) error {
		g, e := service.LockGovernance(ctx, s)
		if e != nil {
			return e
		}
		return service.GrantSource(ctx, s, facade.SourceGrant{GrantID: record, SourceID: source, SourceRevision: 1, ObserverID: scope.ObserverID, Purpose: "story_generation", Permission: "metadata.read", PermissionRevision: g.Revision.PermissionRevision, ValidUntil: time.Now().UTC().Add(time.Hour)})
	}
	_, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		for _, source := range []string{id("source"), alternate("source")} {
			if _, e := service.CreateInputSource(ctx, s, facade.InputSource{SourceID: source, Kind: "memory", ObserverID: scope.ObserverID, Text: "certificate fixture", BodyHash: hash("certificate fixture")}); e != nil {
				return e
			}
		}
		if e := grant(ctx, id("source"), id("record")); e != nil {
			return e
		}
		var e error
		original, e = service.ReadSource(ctx, s, id("source"))
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if e := grant(ctx, alternate("source"), alternate("record")); e != nil {
			return e
		}
		setting, e := service.ReadLearningSettings(ctx, s)
		if e != nil {
			return e
		}
		if _, e = service.SetLearningSettings(ctx, s, facade.LearningSettingsCommand{OperationID: id("operation"), IdempotencyKey: "story_profile_preserve_strict_01", RequestFingerprint: hash("pause unrelated future learning"), LearningEnabled: false, ExpectedGovernanceRevision: setting.GovernanceRevision}); e != nil {
			return e
		}
		current, e := service.ReadSource(ctx, s, id("source"))
		if e != nil {
			return e
		}
		if current != original {
			t.Fatal("unrelated source grant or learning toggle changed an original source certificate", original, current)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, "UPDATE dreamecho_memory.source_grants SET valid_until=clock_timestamp()-interval '1 second' WHERE record_id=$1", id("record")); e != nil {
			return e
		}
		current, e := service.ReadSource(ctx, s, id("source"))
		if e != nil {
			return e
		}
		if current == original {
			t.Fatal("passive expiry/negative update kept old certificate")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, "DELETE FROM dreamecho_memory.source_grants WHERE record_id=$1", id("record")); e != nil {
			return e
		}
		if e := grant(ctx, id("source"), "de_record_00000000000000000000000003"); e != nil {
			return e
		}
		current, e := service.ReadSource(ctx, s, id("source"))
		if e != nil {
			return e
		}
		if current == original || current.GovernanceRevision.PermissionRevision <= original.GovernanceRevision.PermissionRevision {
			t.Fatal("delete/reinsert regrant resurrected original fact certificate", original, current)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
