package facade_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/world/application/facade"
	"dreamecho.local/core/internal/world/ports"
)

type forkValidationRepository struct {
	*memoryRepository
	calls int
}

func (r *forkValidationRepository) StageBranchForkValidation(_ context.Context, _ ports.Scope, _ ports.BranchForkReceipt) error {
	r.calls++
	return nil
}

func TestBranchForkValidationRequiresExactNewReceipt(t *testing.T) {
	r := &forkValidationRepository{memoryRepository: &memoryRepository{}}
	s := facade.NewService(r)
	parent := testScope()
	valid := facade.BranchForkReceipt{InstanceID: parent.InstanceID, ParentBranchID: parent.BranchID, BranchID: "de_branch_" + strings.Repeat("1", 26), IdempotencyKey: "original_fork_key_01", RequestFingerprint: "sha256:" + strings.Repeat("a", 64), CreatedAt: time.Now().UTC()}
	if err := s.StageBranchForkValidation(context.Background(), parent, valid); err != nil || r.calls != 1 {
		t.Fatal("exact receipt validation", r.calls, err)
	}
	for _, mutate := range []func(*facade.BranchForkReceipt){
		func(v *facade.BranchForkReceipt) { v.Replayed = true },
		func(v *facade.BranchForkReceipt) { v.ParentBranchID = v.BranchID },
		func(v *facade.BranchForkReceipt) { v.InstanceID = "de_instance_" + strings.Repeat("1", 26) },
		func(v *facade.BranchForkReceipt) { v.BranchID = parent.BranchID },
		func(v *facade.BranchForkReceipt) { v.WorldRevision = 1 },
		func(v *facade.BranchForkReceipt) { v.CreatedAt = time.Time{} },
		func(v *facade.BranchForkReceipt) { v.IdempotencyKey = "bad" },
	} {
		v := valid
		mutate(&v)
		if err := s.StageBranchForkValidation(context.Background(), parent, v); err == nil || r.calls != 1 {
			t.Fatal("invalid/replayed receipt reached staging", r.calls, err)
		}
	}
}
