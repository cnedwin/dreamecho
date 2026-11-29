//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"testing"

	content "dreamecho.local/core/internal/content/application/facade"
)

func TestCharacterKnowledgeV5DatabaseHistoryAndReopen(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	var card map[string]any
	if err := json.Unmarshal([]byte(jtgoZeroDurationStudioCandidate), &card); err != nil {
		t.Fatal(err)
	}
	makeEntries := func(count int) []any {
		result := make([]any, count)
		for i := range result {
			result[i] = map[string]any{"key": fmt.Sprintf("key_%d", i), "keyword": fmt.Sprintf("keyword %d", i), "content": fmt.Sprintf("knowledge %d", i)}
		}
		return result
	}
	card["schemaVersion"] = "4"
	card["knowledge"].(map[string]any)["entries"] = makeEntries(64)
	request, err := json.Marshal(map[string]any{"definition": card})
	if err != nil {
		t.Fatal(err)
	}
	command := characterCommand(f, "v5_knowledge_history")
	command.RequestJSON = request
	var first content.CharacterWrite
	f.tx(func(ctx context.Context) error {
		var err error
		first, err = svc.Create(ctx, f.scope, command)
		return err
	})
	card["schemaVersion"] = "5"
	card["knowledge"].(map[string]any)["entries"] = makeEntries(200)
	next, err := json.Marshal(map[string]any{"definition": card})
	if err != nil {
		t.Fatal(err)
	}
	edit := characterEdit(f, command, "v5_knowledge_history", first.Receipt.Metadata.ETag, "Mira")
	edit.RequestJSON = next
	var second content.CharacterWrite
	f.tx(func(ctx context.Context) error {
		var err error
		second, err = svc.Update(ctx, f.scope, edit)
		return err
	})
	f.tx(func(ctx context.Context) error {
		head, err := svc.GetHead(ctx, f.scope, command.CharacterAssetID)
		if err != nil {
			return err
		}
		prior, err := svc.GetVersion(ctx, f.scope, command.CharacterAssetID, 1)
		if err != nil {
			return err
		}
		if !bytes.Equal(prior.DefinitionJSON, first.Snapshot.DefinitionJSON) || !bytes.Equal(head.Snapshot.DefinitionJSON, second.Snapshot.DefinitionJSON) {
			t.Fatal("database reopen changed revision contents")
		}
		for _, check := range []struct {
			raw     []byte
			version string
			count   int
		}{{prior.DefinitionJSON, "4", 64}, {head.Snapshot.DefinitionJSON, "5", 200}} {
			var decoded map[string]any
			if err := json.Unmarshal(check.raw, &decoded); err != nil {
				return err
			}
			if decoded["schemaVersion"] != check.version || len(decoded["knowledge"].(map[string]any)["entries"].([]any)) != check.count {
				t.Fatalf("incorrect version or knowledge count for %s", check.version)
			}
		}
		return nil
	})
}
