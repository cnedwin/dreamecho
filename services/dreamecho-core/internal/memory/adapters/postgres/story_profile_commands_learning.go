package postgres

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
)

// Reconstruct this proof from the committed command's existing TOLD relation.
// No candidate/request field is trusted as CommandOperationID authority.
func (r *Repository) loadStoryStatementEvidence(ctx context.Context, s domain.Scope, ref domain.SourceRef, observer, purpose string, basis *domain.LearningEvidence) (bool, error) {
	if basis == nil || (purpose != "story_generation" && purpose != "character_response") {
		return false, domain.ErrInvalid
	}
	actual, e := r.ReadSource(ctx, s, ref.SourceID)
	if e != nil {
		return false, e
	}
	if actual != ref {
		return false, domain.ErrConflict
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return false, e
	}
	e = tx.QueryRow(ctx, `SELECT c.operation_id,a.record_id,a.observation_id,a.acquired_at FROM dreamecho_memory.story_profile_command_records cr JOIN dreamecho_memory.player_memory_commands c USING(tenant_id,principal_id,region,instance_id,branch_id,operation_id)JOIN dreamecho_memory.player_memory_command_observations ob USING(tenant_id,principal_id,region,instance_id,branch_id,operation_id)JOIN dreamecho_memory.acquisitions a ON(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.observation_id,a.observer_id,a.source_id,a.source_revision,a.purpose)=(ob.tenant_id,ob.principal_id,ob.region,ob.instance_id,ob.branch_id,ob.observation_id,ob.observer_id,ob.source_id,ob.source_revision,c.purpose)WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.observer_id,c.purpose,c.correction_source_id,c.correction_hash) =($1,$2,$3,$4,$5,$6,$7,$8,$9)AND a.acquisition_kind='TOLD'AND a.acquired_at=c.created_at AND a.acquired_at<=clock_timestamp()AND dreamecho_memory.story_profile_command_record_admitted($1,$2,$3,$4,$5,cr.memory_id,$6)AND(SELECT count(DISTINCT sg.permission)FROM dreamecho_memory.source_grants sg WHERE(sg.tenant_id,sg.principal_id,sg.region,sg.instance_id,sg.branch_id,sg.source_id,sg.source_revision,sg.observer_id,sg.purpose) =($1,$2,$3,$4,$5,$8,$10,$6,$7)AND sg.permission IN('metadata.read','generation.use','private_body.read')AND sg.valid_until>clock_timestamp())=3`, args(s, observer, purpose, ref.SourceID, ref.ContentHash, ref.SourceRevision)...).Scan(&basis.CommandOperationID, &basis.AcquisitionID, &basis.ObservationID, &basis.ObservedAt)
	if errors.Is(storageError(e), domain.ErrNotFound) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	basis.Source = ref
	basis.Kind = "memory"
	basis.OriginTurnID = ""
	basis.OriginRunID = ""
	basis.EventSequence = 0
	basis.Acquired = true
	basis.Complete = true
	basis.GenerationAllowed = true
	return true, nil
}

func (r *Repository) storyStatementSourceCurrent(ctx context.Context, s domain.Scope, ref domain.SourceRef, observer, purpose string) (bool, error) {
	basis := domain.LearningEvidence{}
	return r.loadStoryStatementEvidence(ctx, s, ref, observer, purpose, &basis)
}
