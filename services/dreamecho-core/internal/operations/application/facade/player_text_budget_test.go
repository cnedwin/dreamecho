package facade

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/platform/wire"
)

func playerTextBudgetValidator(t *testing.T) *wire.Validator {
	t.Helper()
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func playerTextBudgetID(kind, part string) string {
	return "de_" + kind + "_" + strings.Repeat(part, 26)
}
func playerTextBudgetInput() PlayerTextBudgetInput {
	return PlayerTextBudgetInput{
		Scope:    Scope{TenantID: playerTextBudgetID("tenant", "0"), PrincipalID: playerTextBudgetID("principal", "0"), Region: "local", InstanceID: playerTextBudgetID("instance", "0"), BranchID: playerTextBudgetID("branch", "0")},
		Identity: Identity{TurnID: playerTextBudgetID("turn", "0"), RunID: playerTextBudgetID("run", "0"), CommitKey: playerTextBudgetID("commit", "0"), InputFingerprint: "sha256:" + strings.Repeat("a", 64)},
		QuoteID:  playerTextBudgetID("perfquote", "0"), TaskHash: "sha256:" + strings.Repeat("a", 64), AcceptedRouteHash: "sha256:" + strings.Repeat("a", 64), InputSourceID: playerTextBudgetID("source", "0"), InputHash: "sha256:" + strings.Repeat("a", 64),
		ExecutionFence: 1, AuthorityGeneration: 1, AcceptedAt: "2026-11-02T00:00:00.123456789Z", DeadlineAt: "2026-11-02T00:00:30.123456789Z", ActorCharacterIDs: []string{playerTextBudgetID("character", "2"), playerTextBudgetID("character", "1")},
		PerCallMaxOutputTokens: 128, PerCallSupplierUpperBoundMinor: 7, SupplierCurrency: "USD",
	}
}

func TestPlayerTextBudgetFreezesActorPlanAndCheckedParentTotals(t *testing.T) {
	v := playerTextBudgetValidator(t)
	for _, count := range []int{1, 2, 3} {
		t.Run(string(rune('0'+count))+"-actors", func(t *testing.T) {
			in := playerTextBudgetInput()
			if count == 1 {
				in.ActorCharacterIDs = in.ActorCharacterIDs[:1]
			}
			if count == 3 {
				in.ActorCharacterIDs = append(in.ActorCharacterIDs, playerTextBudgetID("character", "3"))
			}
			original := append([]string(nil), in.ActorCharacterIDs...)
			prepared, e := CompilePlayerTextBudget(v, in)
			if e != nil {
				t.Fatal(e)
			}
			value := prepared.Value()
			b := value.Body
			if b.NormalCallLimit != uint64(count) || b.TotalMaxOutputTokens != uint64(count)*128 || b.TotalSupplierUpperBoundMinor != uint64(count)*7 || len(b.Actors) != count {
				t.Fatalf("not parent aggregate: %+v", b)
			}
			for i, a := range b.Actors {
				if a.CallAttempt != 1 || a.MaxOutputTokens != 128 || a.SupplierUpperBoundMinor != 7 || a.DispatchID != engineID("dispatch", in.Identity.TurnID, a.ActorCharacterID) || a.ProviderCallID != engineID("providercall", in.Identity.TurnID, a.ActorCharacterID) || a.StepID != engineID("step", in.Identity.TurnID, a.ActorCharacterID) || a.ConsumptionOperationID != engineID("operation", in.Identity.TurnID, a.ActorCharacterID) {
					t.Fatal("actor plan identity changed")
				}
				if i > 0 && b.Actors[i-1].ActorCharacterID >= a.ActorCharacterID {
					t.Fatal("actor order not strict")
				}
			}
			if strings.Join(in.ActorCharacterIDs, ",") != strings.Join(original, ",") {
				t.Fatal("input ordering mutated")
			}
			raw := prepared.CanonicalJSON()
			in.ActorCharacterIDs[0] = "changed"
			value.Body.Actors[0].MaxOutputTokens = 1
			raw[0] = '!'
			if prepared.Value().Body.Actors[0].MaxOutputTokens != 128 || prepared.CanonicalJSON()[0] != '{' {
				t.Fatal("caller aliases frozen plan")
			}
			decoded, e := DecodePlayerTextBudget(v, prepared.CanonicalJSON())
			if e != nil || !bytes.Equal(decoded.CanonicalJSON(), prepared.CanonicalJSON()) {
				t.Fatal("validated roundtrip", e)
			}
		})
	}
}

func TestPlayerTextBudgetRejectsActorExpansionAndUnsafeSupplierSum(t *testing.T) {
	v := playerTextBudgetValidator(t)
	cases := map[string]func(*PlayerTextBudgetInput){
		"no actors": func(i *PlayerTextBudgetInput) { i.ActorCharacterIDs = nil }, "four actors": func(i *PlayerTextBudgetInput) {
			i.ActorCharacterIDs = append(i.ActorCharacterIDs, playerTextBudgetID("character", "3"), playerTextBudgetID("character", "4"))
		}, "duplicate actor": func(i *PlayerTextBudgetInput) { i.ActorCharacterIDs[1] = i.ActorCharacterIDs[0] }, "wrong actor kind": func(i *PlayerTextBudgetInput) { i.ActorCharacterIDs[0] = playerTextBudgetID("writer", "1") },
		"zero tokens": func(i *PlayerTextBudgetInput) { i.PerCallMaxOutputTokens = 0 }, "over cap": func(i *PlayerTextBudgetInput) { i.PerCallMaxOutputTokens = 32769 }, "zero supplier upper": func(i *PlayerTextBudgetInput) { i.PerCallSupplierUpperBoundMinor = 0 }, "safe integer overflow": func(i *PlayerTextBudgetInput) { i.PerCallSupplierUpperBoundMinor = 4503599627370496 }, "uint overflow": func(i *PlayerTextBudgetInput) { i.PerCallSupplierUpperBoundMinor = ^uint64(0) },
		"currency": func(i *PlayerTextBudgetInput) { i.SupplierCurrency = "USD\n" }, "no fence": func(i *PlayerTextBudgetInput) { i.ExecutionFence = 0 }, "deadline moved before accepted": func(i *PlayerTextBudgetInput) { i.DeadlineAt = i.AcceptedAt }, "different scope kind": func(i *PlayerTextBudgetInput) { i.Scope.BranchID = playerTextBudgetID("instance", "0") },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			i := playerTextBudgetInput()
			change(&i)
			if _, e := CompilePlayerTextBudget(v, i); !errors.Is(e, ErrInvalid) {
				t.Fatalf("expected finite invalid, got %v", e)
			}
		})
	}
	var absent *wire.Validator
	for _, validator := range []CanonicalValidator{nil, absent} {
		if _, e := CompilePlayerTextBudget(validator, playerTextBudgetInput()); !errors.Is(e, ErrPlayerTextBudgetUnavailable) {
			t.Fatal("typed nil validator", e)
		}
	}
}

func TestPlayerTextBudgetCodecRejectsRawAndCrossFieldMutants(t *testing.T) {
	v := playerTextBudgetValidator(t)
	prepared, e := CompilePlayerTextBudget(v, playerTextBudgetInput())
	if e != nil {
		t.Fatal(e)
	}
	raw := prepared.CanonicalJSON()
	cases := map[string]func([]byte) []byte{
		"duplicate schema": func(b []byte) []byte {
			return bytes.Replace(b, []byte(`"schemaVersion":"1"`), []byte(`"schemaVersion":"1","schemaVersion":"1"`), 1)
		},
		"fraction rounded to one": func(b []byte) []byte {
			return bytes.Replace(b, []byte(`"executionFence":1`), []byte(`"executionFence":1.00000000000000001`), 1)
		},
		"unsafe fence": func(b []byte) []byte {
			return bytes.Replace(b, []byte(`"executionFence":1`), []byte(`"executionFence":9007199254740992`), 1)
		},
		"unknown branch": func(b []byte) []byte { return append([]byte(`{"unused":true,`), b[1:]...) },
		"invalid utf8":   func(b []byte) []byte { return append(b, 0xff) },
		"too many bytes": func(b []byte) []byte { return append(b, bytes.Repeat([]byte(" "), 65537)...) },
		"deep":           func(b []byte) []byte { return []byte(strings.Repeat("[", 65) + "0" + strings.Repeat("]", 65)) },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			if _, e := DecodePlayerTextBudget(v, change(bytes.Clone(raw))); e == nil {
				t.Fatal("raw mutant accepted")
			}
		})
	}
	for _, name := range []string{"sum", "order", "actor duplicate", "planned id", "parent fence"} {
		t.Run(name, func(t *testing.T) {
			value := prepared.Value()
			switch name {
			case "sum":
				value.Body.TotalMaxOutputTokens--
			case "order":
				value.Body.Actors[0], value.Body.Actors[1] = value.Body.Actors[1], value.Body.Actors[0]
			case "actor duplicate":
				value.Body.Actors[1] = value.Body.Actors[0]
			case "planned id":
				value.Body.Actors[0].DispatchID = playerTextBudgetID("dispatch", "9")
			case "parent fence":
				value.Body.ExecutionFence++
			}
			if name != "parent fence" {
				b, _ := json.Marshal(value.Body)
				value.ContentHash, _ = canonicalHash(b)
			}
			b, _ := json.Marshal(value)
			if _, e := DecodePlayerTextBudget(v, b); e == nil {
				t.Fatal("self-hashed inconsistent plan accepted")
			}
		})
	}
}

func TestPlayerTextDispatchBindingRequiresBudgetActorAndOriginalDeadline(t *testing.T) {
	v := playerTextBudgetValidator(t)
	prepared, e := CompilePlayerTextBudget(v, playerTextBudgetInput())
	if e != nil {
		t.Fatal(e)
	}
	binding := domain.PlayerTextDispatchBinding{SchemaVersion: "1", Budget: prepared.Value(), ActorCharacterID: prepared.Value().Body.Actors[0].ActorCharacterID, RuntimeRequestHash: "sha256:" + strings.Repeat("a", 64), FactoryRouteHash: "sha256:" + strings.Repeat("b", 64), PhysicalBindingHash: "sha256:" + strings.Repeat("c", 64), ProviderIdentity: "http-text:" + strings.Repeat("d", 64), WorldAuthorization: domain.PlayerTextWorldAuthorization{AuthorizationID: playerTextBudgetID("worldtextauth", "0"), Revision: 1, ConfigurationHash: "sha256:" + strings.Repeat("a", 64)}, Job: domain.PlayerTextJobBinding{JobID: playerTextBudgetID("job", "0"), ClaimID: playerTextBudgetID("claim", "0"), WorkerID: playerTextBudgetID("worker", "0"), LeaseGeneration: 1, LeaseServiceVersion: 1}, AuthorizedAt: "2026-11-02T00:00:01Z", ExpiresAt: "2026-11-02T00:00:02Z"}
	raw, _ := json.Marshal(binding)
	got, e := DecodePlayerTextDispatchBinding(v, raw)
	if e != nil {
		t.Fatal(e)
	}
	detached := got.Value()
	detached.Budget.Body.Actors[0].MaxOutputTokens = 1
	if got.Value().Budget.Body.Actors[0].MaxOutputTokens != 128 {
		t.Fatal("binding alias")
	}
	for _, name := range []string{"other actor", "late expiry", "equal expiry", "early auth", "stale budget hash", "nil claim", "extra key"} {
		t.Run(name, func(t *testing.T) {
			b := got.Value()
			switch name {
			case "other actor":
				b.ActorCharacterID = playerTextBudgetID("character", "9")
			case "late expiry":
				b.ExpiresAt = "2026-11-02T00:00:31Z"
			case "equal expiry":
				b.ExpiresAt = b.AuthorizedAt
			case "early auth":
				b.AuthorizedAt = "2026-11-01T23:59:59Z"
			case "stale budget hash":
				b.Budget.Body.ExecutionFence++
			case "nil claim":
				b.Job.ClaimID = ""
			}
			raw, _ := json.Marshal(b)
			if name == "extra key" {
				raw = append([]byte(`{"claimAuthorized":true,`), raw[1:]...)
			}
			if _, e := DecodePlayerTextDispatchBinding(v, raw); e == nil {
				t.Fatal("invalid binding accepted")
			}
		})
	}
}

func TestPlayerTextBudgetMatchesIndependentPythonGolden(t *testing.T) {
	v := playerTextBudgetValidator(t)
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "policies", "PlayerTextBudgetGoldenCorpus.json"))
	if e != nil {
		t.Fatal(e)
	}
	var corpus struct {
		Budget               domain.PlayerTextTurnBudget
		CanonicalBudgetUTF8  string
		BudgetCanonicalBytes int
	}
	if e = json.Unmarshal(raw, &corpus); e != nil {
		t.Fatal(e)
	}
	prepared, e := CompilePlayerTextBudget(v, playerTextBudgetInput())
	if e != nil {
		t.Fatal(e)
	}
	if prepared.Value().ContentHash != corpus.Budget.ContentHash || string(prepared.CanonicalJSON()) != corpus.CanonicalBudgetUTF8 || len(prepared.CanonicalJSON()) != corpus.BudgetCanonicalBytes {
		t.Fatal("Go actor IDs/JCS/parent totals do not match independent Python vector")
	}
}

func TestPlayerTextBudgetDomainDecodeRejectsCanonicalScalarMutants(t *testing.T) {
	v := playerTextBudgetValidator(t)
	prepared, e := CompilePlayerTextBudget(v, playerTextBudgetInput())
	if e != nil {
		t.Fatal(e)
	}
	t.Run("currency", func(t *testing.T) {
		raw := bytes.Replace(prepared.CanonicalJSON(), []byte(`"supplierCurrency":"USD"`), []byte(`"supplierCurrency":"usd"`), 1)
		var value domain.PlayerTextTurnBudget
		if e := json.Unmarshal(raw, &value); e == nil {
			t.Fatal("direct domain decoder accepted noncanonical supplier currency")
		}
	})
	t.Run("provider identity", func(t *testing.T) {
		value := map[string]any{"schemaVersion": "1", "budget": prepared.Value(), "actorCharacterId": prepared.Value().Body.Actors[0].ActorCharacterID, "runtimeRequestHash": "sha256:" + strings.Repeat("a", 64), "factoryRouteHash": "sha256:" + strings.Repeat("b", 64), "physicalBindingHash": "sha256:" + strings.Repeat("c", 64), "providerIdentity": "evil-text:" + strings.Repeat("d", 64), "worldAuthorization": map[string]any{"authorizationId": playerTextBudgetID("worldtextauth", "0"), "revision": 1, "configurationHash": "sha256:" + strings.Repeat("a", 64)}, "job": map[string]any{"jobId": playerTextBudgetID("job", "0"), "claimId": playerTextBudgetID("claim", "0"), "workerId": playerTextBudgetID("worker", "0"), "leaseGeneration": 1, "leaseServiceVersion": 1}, "authorizedAt": "2026-11-02T00:00:01Z", "expiresAt": "2026-11-02T00:00:02Z"}
		raw, _ := json.Marshal(value)
		var binding domain.PlayerTextDispatchBinding
		if e := json.Unmarshal(raw, &binding); e == nil {
			t.Fatal("direct domain decoder accepted unrecognized provider identity")
		}
	})
}
