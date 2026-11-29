package facade

import (
	"context"
	"errors"
	"testing"
	"time"

	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
)

type forkLegacyProbe struct {
	ports.Repository
	locks, exports, mounts int
	raw                    []byte
	denied                 error
}

func (p *forkLegacyProbe) LockGovernance(context.Context, domain.Scope) (domain.Governance, error) {
	p.locks++
	return domain.Governance{}, p.denied
}
func (p *forkLegacyProbe) ExportBranchFork(context.Context, domain.Scope, uint64, time.Time) ([]byte, error) {
	p.exports++
	return p.raw, nil
}
func (p *forkLegacyProbe) MountBranchFork(_ context.Context, _ domain.Scope, _ string, _ uint64, _ time.Time, raw []byte) error {
	p.mounts++
	if len(raw) > 0 {
		raw[0] = 'x'
	}
	return nil
}

type forkNativeProbe struct {
	*forkLegacyProbe
	native int
	parent string
	cutoff uint64
	at     time.Time
}

func (p *forkNativeProbe) MountBranchForkSnapshot(_ context.Context, _ domain.Scope, parent string, cutoff uint64, at time.Time) error {
	p.native++
	p.parent = parent
	p.cutoff = cutoff
	p.at = at
	return nil
}
func forkProbeScope() Scope {
	return Scope{TenantID: "de_tenant_00000000000000000000000000", PrincipalID: "de_principal_00000000000000000000000000", Region: "test", InstanceID: "de_instance_00000000000000000000000000", BranchID: "de_branch_00000000000000000000000000"}
}
func TestNativeForkPlanMountsWithoutExportAndChecksOwnership(t *testing.T) {
	p := &forkNativeProbe{forkLegacyProbe: &forkLegacyProbe{raw: []byte("raw")}}
	s := NewService(p)
	parent := forkProbeScope()
	child := parent
	child.BranchID = "de_branch_00000000000000000000000001"
	at := time.Date(2026, 11, 6, 1, 2, 3, 4, time.UTC)
	plan, e := s.PrepareBranchFork(context.Background(), parent, 7, at)
	if e != nil || p.locks != 1 || p.exports != 0 {
		t.Fatalf("native prepare %v locks=%d exports=%d", e, p.locks, p.exports)
	}
	foreign := child
	foreign.PrincipalID = "de_principal_00000000000000000000000001"
	for _, bad := range []struct {
		svc   *Service
		scope Scope
	}{{s, parent}, {s, foreign}, {NewService(p), child}} {
		if !errors.Is(bad.svc.MountBranchFork(context.Background(), bad.scope, plan), ErrInvalid) {
			t.Fatal("invalid plan accepted")
		}
	}
	if e = s.MountBranchFork(context.Background(), child, plan); e != nil || p.native != 1 || p.mounts != 0 || p.parent != parent.BranchID || p.cutoff != 7 || !p.at.Equal(at) {
		t.Fatalf("native mount %+v %v", p, e)
	}
	p.denied = ErrBlocked
	if _, e = s.PrepareBranchFork(context.Background(), parent, 7, at); !errors.Is(e, ErrBlocked) || p.exports != 0 || p.native != 1 {
		t.Fatal("native governance bypass", e)
	}
	if _, e = s.PrepareBranchFork(context.Background(), parent, 9007199254740992, at); !errors.Is(e, ErrInvalid) {
		t.Fatal("native cutoff accepted", e)
	}
	if _, e = s.PrepareBranchFork(context.Background(), parent, 7, time.Time{}); !errors.Is(e, ErrInvalid) {
		t.Fatal("native empty time accepted", e)
	}
}
func TestLegacyForkPlanKeepsGovernanceAndCopiedPayload(t *testing.T) {
	p := &forkLegacyProbe{raw: []byte("raw")}
	s := NewService(p)
	parent := forkProbeScope()
	child := parent
	child.BranchID = "de_branch_00000000000000000000000001"
	at := time.Now().UTC()
	plan, e := s.PrepareBranchFork(context.Background(), parent, 0, at)
	if e != nil || p.locks != 1 || p.exports != 1 {
		t.Fatal("legacy prepare", e)
	}
	if e = s.MountBranchFork(context.Background(), child, plan); e != nil || p.mounts != 1 || string(p.raw) != "raw" {
		t.Fatal("legacy mount", e)
	}
	p.denied = ErrBlocked
	if _, e = s.PrepareBranchFork(context.Background(), parent, 0, at); !errors.Is(e, ErrBlocked) || p.exports != 1 {
		t.Fatal("governance bypass", e)
	}
}
