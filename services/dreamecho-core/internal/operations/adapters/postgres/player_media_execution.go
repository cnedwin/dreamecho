package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
)

type PlayerMediaExecutionStore struct{ workerID string }

var mediaExecutionKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
var mediaExecutionDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func NewPlayerMediaExecutionStore(workerID string) *PlayerMediaExecutionStore {
	return &PlayerMediaExecutionStore{workerID: workerID}
}

var _ ports.PlayerMediaExecutionStore = (*PlayerMediaExecutionStore)(nil)

func (*PlayerMediaExecutionStore) ListVoices(ctx context.Context, s domain.Scope, character string) ([]domain.PlayerMediaVoiceOption, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT voice_grant_id,character_id,provenance_hash,valid_until FROM dreamecho_operations.player_media_voice_grants WHERE `+mediaExecutionWhere+` AND character_id=$6 AND dreamecho_operations.player_media_voice_current(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id) ORDER BY voice_grant_id LIMIT 64`, mediaExecutionArgs(s, character)...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.PlayerMediaVoiceOption{}
	for rows.Next() {
		var v domain.PlayerMediaVoiceOption
		if e = rows.Scan(&v.VoiceGrantID, &v.CharacterID, &v.ProvenanceHash, &v.ValidUntil); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (*PlayerMediaExecutionStore) RegisterVoice(ctx context.Context, a domain.PlayerMediaVoiceReviewer, q domain.PlayerMediaVoiceReview) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var fields map[string]any
	if json.Unmarshal([]byte(mediaExecutionJSON(q)), &fields) != nil {
		return domain.ErrPlayerMediaInvalid
	}
	fields["tenantId"] = a.Scope.TenantID
	fields["reviewerPrincipalId"] = a.Scope.PrincipalID
	fields["region"] = a.Scope.Region
	fields["sessionEpoch"] = a.SessionEpoch
	fields["authorizationVersion"] = a.AuthorizationVersion
	fields["subjectExpiresAt"] = a.ExpiresAt.UTC().Format(time.RFC3339Nano)
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.register_player_media_voice($1::jsonb)`, mediaExecutionJSON(fields))
	return mediaExecutionError(e)
}
func (*PlayerMediaExecutionStore) ReadSidecarAsset(ctx context.Context, s domain.Scope, run, plan, asset string, version uint64) (domain.PlayerMediaSidecar, error) {
	var out domain.PlayerMediaSidecar
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT body_json FROM dreamecho_operations.player_media_sidecars WHERE `+mediaExecutionWhere+` AND body_json::jsonb->'source'->>'sourceRunId'=$6 AND body_json::jsonb->'source'->>'planId'=$7 AND body_json::jsonb->'asset'->>'assetId'=$8 AND(body_json::jsonb->'asset'->>'assetVersion')::bigint=$9 ORDER BY version DESC LIMIT 1`, mediaExecutionArgs(s, run, plan, asset, version)...).Scan(&raw)
	if e != nil {
		return out, mediaExecutionError(e)
	}
	if json.Unmarshal(raw, &out) != nil {
		return out, domain.ErrPlayerMediaConflict
	}
	return out, nil
}

func mediaExecutionArgs(s domain.Scope, x ...any) []any {
	return append([]any{s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID}, x...)
}

const mediaExecutionWhere = "tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5"

func mediaExecutionJSON(v any) string { b, _ := routingCanonical(v); return string(b) }
func mediaExecutionError(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.ErrPlayerMediaUnavailable
	}
	return routingDBError(e)
}
func (*PlayerMediaExecutionStore) ReadClock(ctx context.Context) (time.Time, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return time.Time{}, e
	}
	var now time.Time
	e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now)
	return now.UTC(), e
}
func (*PlayerMediaExecutionStore) ReadVoice(ctx context.Context, s domain.Scope, grant, character string) (domain.PlayerMediaVoice, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.PlayerMediaVoice{}, e
	}
	var out domain.PlayerMediaVoice
	e = tx.QueryRow(ctx, `SELECT voice_grant_id,licensor_principal_id,character_id,provider_voice_key,provider_profile_key,license_id,license_version,provenance_hash,valid_until FROM dreamecho_operations.player_media_voice_grants WHERE `+mediaExecutionWhere+` AND voice_grant_id=$6 AND character_id=$7 AND dreamecho_operations.player_media_voice_current(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id) FOR SHARE`, mediaExecutionArgs(s, grant, character)...).Scan(&out.GrantID, &out.OwnerPrincipalID, &out.CharacterID, &out.ProviderVoiceKey, &out.ProviderProfileKey, &out.LicenseID, &out.LicenseVersion, &out.ProvenanceHash, &out.ValidUntil)
	return out, mediaExecutionError(e)
}
func (s *PlayerMediaExecutionStore) ReadRegistry(ctx context.Context, scope domain.Scope, model string) (domain.PlayerMediaRegistry, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.PlayerMediaRegistry{}, e
	}
	var out domain.PlayerMediaRegistry
	e = tx.QueryRow(ctx, `SELECT a.authorization_id,a.revision,a.configuration_hash,a.physical_binding_hash,a.provider_identity,a.provider_profile_key,a.provider_model_key,a.logical_model_key,a.execution_login::text,a.worker_id,a.writer_id,a.authority_identity_hash,a.supplier_currency,a.supplier_upper_bound_minor,a.max_input_bytes,a.max_duration_ms,a.mime_type,a.valid_until,a.deployment_id,a.deployment_revision FROM dreamecho_operations.player_media_execution_authorizations a JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(a.tenant_id,a.region,a.deployment_id,a.deployment_revision) JOIN dreamecho_operations.performance_circuit_controls h ON(h.tenant_id,h.region,h.deployment_id)=(a.tenant_id,a.region,a.deployment_id) AND h.capability='chat_tts' WHERE a.tenant_id=$1 AND a.region=$2 AND a.logical_model_key=$3 AND a.worker_id=$4 AND a.execution_login::text=session_user::text AND a.is_current AND a.active AND a.valid_until>clock_timestamp() AND d.is_current AND d.active AND 'chat_tts'=ANY(d.capabilities) AND h.state='closed' FOR SHARE OF a,d,h`, scope.TenantID, scope.Region, model, s.workerID).Scan(&out.AuthorizationID, &out.Revision, &out.ConfigurationHash, &out.PhysicalBindingHash, &out.ProviderIdentity, &out.ProviderProfileKey, &out.ProviderModelKey, &out.LogicalModelKey, &out.ExecutionLogin, &out.WorkerID, &out.WriterID, &out.AuthorityIdentityHash, &out.SupplierCurrency, &out.SupplierUpperBoundMinor, &out.MaxInputBytes, &out.MaxDurationMs, &out.MIME, &out.ValidUntil, &out.DeploymentID, &out.DeploymentRevision)
	return out, mediaExecutionError(e)
}
func readPlayerMediaTask(ctx context.Context, scope domain.Scope, operation string, lock bool) (domain.PlayerMediaTask, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.PlayerMediaTask{}, e
	}
	var raw []byte
	var out domain.PlayerMediaTask
	var taskState string
	var version, lease uint64
	var claim string
	var until, clock time.Time
	var call, dispatch, request string
	var consumed, unknown bool
	q := `SELECT j.task_json,j.state,j.task_version,coalesce(j.claim_id,''),j.lease_epoch,coalesce(j.lease_until,'epoch'::timestamptz),clock_timestamp(),d.operation_id IS NOT NULL,j.recovery_only OR coalesce(o.state='unknown',false),coalesce(d.provider_call_id,''),coalesce(d.dispatch_id,''),coalesce(d.request_hash,'') FROM dreamecho_operations.player_media_execution_jobs j LEFT JOIN dreamecho_operations.player_media_dispatches d USING(tenant_id,principal_id,region,operation_id) LEFT JOIN dreamecho_operations.player_media_observations o USING(tenant_id,principal_id,region,operation_id) WHERE j.tenant_id=$1 AND j.principal_id=$2 AND j.region=$3 AND j.instance_id=$4 AND j.branch_id=$5 AND j.operation_id=$6`
	if lock {
		q += " FOR UPDATE OF j"
	}
	e = tx.QueryRow(ctx, q, mediaExecutionArgs(scope, operation)...).Scan(&raw, &taskState, &version, &claim, &lease, &until, &clock, &consumed, &unknown, &call, &dispatch, &request)
	if e != nil {
		return out, mediaExecutionError(e)
	}
	if json.Unmarshal(raw, &out) != nil || out.Scope != scope || out.Receipt.OperationID != operation {
		return out, domain.ErrPlayerMediaConflict
	}
	out.State, out.TaskVersion, out.ClaimID, out.LeaseEpoch, out.LeaseUntil, out.ClockAt, out.HasConsumed, out.HasUnknown, out.ProviderCallID, out.DispatchID, out.RequestHash = taskState, version, claim, lease, until.UTC(), clock.UTC(), consumed, unknown, call, dispatch, request
	switch taskState {
	case "PENDING":
		out.Receipt.State = "accepted"
	case "LEASED":
		out.Receipt.State = "running"
	case "COMMITTED":
		out.Receipt.State = "committed"
	case "ABORTED":
		out.Receipt.State = "aborted"
	default:
		out.Receipt.State = "reconciling"
	}
	if unknown && taskState != "COMMITTED" && taskState != "ABORTED" {
		out.Receipt.State = "reconciling"
	}
	if taskState == "COMMITTED" || taskState == "ABORTED" {
		var body []byte
		if e = tx.QueryRow(ctx, `SELECT terminal_json FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4`, scope.TenantID, scope.PrincipalID, scope.Region, operation).Scan(&body); e != nil {
			return out, e
		}
		var terminal struct {
			Funding json.RawMessage `json:"funding"`
		}
		if json.Unmarshal(body, &terminal) != nil || len(terminal.Funding) == 0 {
			return out, domain.ErrPlayerMediaConflict
		}
		out.Receipt.Funding = terminal.Funding
	}
	return out, nil
}
func (*PlayerMediaExecutionStore) InspectOriginal(ctx context.Context, s domain.Scope, q domain.PlayerMediaOriginalQuery) (domain.PlayerMediaOriginal, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.PlayerMediaOriginal{}, e
	}
	if !mediaExecutionKey.MatchString(q.IdempotencyKey) || !mediaExecutionDigest.MatchString(q.RequestFingerprint) {
		return domain.PlayerMediaOriginal{}, domain.ErrPlayerMediaInvalid
	}
	_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.player_media.original.v1',$1::text,$2::text,$3::text,$4::text)::text,0))`, s.TenantID, s.PrincipalID, s.Region, q.IdempotencyKey)
	if e != nil {
		return domain.PlayerMediaOriginal{}, e
	}
	var op, fp string
	e = tx.QueryRow(ctx, `SELECT operation_id,request_fingerprint FROM dreamecho_operations.player_media_execution_jobs WHERE `+mediaExecutionWhere+` AND idempotency_key=$6`, mediaExecutionArgs(s, q.IdempotencyKey)...).Scan(&op, &fp)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.PlayerMediaOriginal{Kind: "not_located"}, nil
	}
	if e != nil {
		return domain.PlayerMediaOriginal{}, e
	}
	if fp != q.RequestFingerprint {
		return domain.PlayerMediaOriginal{}, domain.ErrPlayerMediaConflict
	}
	task, e := readPlayerMediaTask(ctx, s, op, false)
	if e != nil {
		return domain.PlayerMediaOriginal{}, e
	}
	out := domain.PlayerMediaOriginal{Kind: "located", Receipt: &task.Receipt}
	var body []byte
	e = tx.QueryRow(ctx, `SELECT body_json FROM dreamecho_operations.player_media_sidecars WHERE `+mediaExecutionWhere+` AND operation_id=$6 ORDER BY version DESC LIMIT 1`, mediaExecutionArgs(s, op)...).Scan(&body)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	var sidecar domain.PlayerMediaSidecar
	if json.Unmarshal(body, &sidecar) != nil {
		return out, domain.ErrPlayerMediaConflict
	}
	out.Sidecar = &sidecar
	return out, nil
}

func (s *PlayerMediaExecutionStore) InspectSourceOriginal(ctx context.Context, scope domain.Scope, q domain.PlayerMediaSelector) (domain.PlayerMediaOriginal, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.PlayerMediaOriginal{}, e
	}
	var original domain.PlayerMediaOriginalQuery
	e = tx.QueryRow(ctx, `SELECT idempotency_key,request_fingerprint FROM dreamecho_operations.player_media_execution_jobs WHERE `+mediaExecutionWhere+` AND source_run_id=$6 AND source_plan_id=$7 AND dialogue_cue_id=$8 AND delivery_hash=$9 AND speaker_character_id=$10 ORDER BY deadline_at DESC,operation_id DESC LIMIT 1`, mediaExecutionArgs(scope, q.SourceRunID, q.PlanID, q.DialogueCueID, q.DeliveryHash, q.SpeakerCharacterID)...).Scan(&original.IdempotencyKey, &original.RequestFingerprint)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.PlayerMediaOriginal{Kind: "not_located"}, nil
	}
	if e != nil {
		return domain.PlayerMediaOriginal{}, e
	}
	return s.InspectOriginal(ctx, scope, original)
}
func (*PlayerMediaExecutionStore) AppendTask(ctx context.Context, t domain.PlayerMediaTask) (domain.PlayerMediaTask, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return t, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.player_media_execution_jobs(tenant_id,principal_id,region,instance_id,branch_id,operation_id,task_id,idempotency_key,request_fingerprint,admission_hash,source_run_id,source_plan_id,dialogue_cue_id,delivery_hash,speaker_character_id,text_hash,voice_grant_id,voice_provenance_hash,authorization_id,authorization_revision,worker_id,assigned_service_login,task_json,task_hash,state,task_version,lease_epoch,deadline_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,'PENDING',1,0,$25)`, mediaExecutionArgs(t.Scope, t.Receipt.OperationID, t.Receipt.TaskID, t.Receipt.IdempotencyKey, t.Receipt.RequestFingerprint, t.Receipt.AdmissionHash, t.Source.Selector.SourceRunID, t.Source.Selector.PlanID, t.Source.Selector.DialogueCueID, t.Source.Selector.DeliveryHash, t.Source.Selector.SpeakerCharacterID, t.Source.TextHash, t.Voice.GrantID, t.Voice.ProvenanceHash, t.Registry.AuthorizationID, t.Registry.Revision, t.Registry.WorkerID, t.Registry.ExecutionLogin, mediaExecutionJSON(t), routingRawHash(t.CanonicalTaskJSON), t.DeadlineAt)...)
	if e != nil {
		return t, mediaExecutionError(e)
	}
	return readPlayerMediaTask(ctx, t.Scope, t.Receipt.OperationID, false)
}
func (*PlayerMediaExecutionStore) ReadTask(ctx context.Context, s domain.Scope, op string) (domain.PlayerMediaTask, error) {
	return readPlayerMediaTask(ctx, s, op, false)
}
func (*PlayerMediaExecutionStore) Claim(ctx context.Context, c domain.PlayerMediaClaim) (domain.PlayerMediaTask, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.PlayerMediaTask{}, e
	}
	var claimed bool
	e = tx.QueryRow(ctx, `SELECT dreamecho_operations.claim_player_media($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, mediaExecutionArgs(c.Scope, c.OperationID, c.TaskID, c.ClaimID, c.WorkerID, c.ExpectedTaskVersion, c.LeaseDuration.Milliseconds())...).Scan(&claimed)
	if e != nil {
		return domain.PlayerMediaTask{}, mediaExecutionError(e)
	}
	if !claimed {
		return domain.PlayerMediaTask{}, domain.ErrPlayerMediaUnavailable
	}
	return readPlayerMediaTask(ctx, c.Scope, c.OperationID, false)
}
func (*PlayerMediaExecutionStore) Consume(ctx context.Context, c domain.PlayerMediaConsumption) (bool, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return false, e
	}
	var inserted bool
	e = tx.QueryRow(ctx, `SELECT dreamecho_operations.consume_player_media($1)`, string(c.CanonicalRequestJSON)).Scan(&inserted)
	return inserted, mediaExecutionError(e)
}
func (*PlayerMediaExecutionStore) Observe(ctx context.Context, t domain.PlayerMediaTask, o domain.PlayerMediaObservation) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	raw := mediaExecutionJSON(o)
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.player_media_observations(tenant_id,principal_id,region,operation_id,provider_call_id,request_hash,state,observation_json,observation_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)ON CONFLICT(tenant_id,principal_id,region,operation_id)DO NOTHING`, t.Scope.TenantID, t.Scope.PrincipalID, t.Scope.Region, t.Receipt.OperationID, o.ProviderCallID, o.RequestHash, o.State, raw, routingRawHash([]byte(raw)))
	return mediaExecutionError(e)
}
func (*PlayerMediaExecutionStore) MarkReconciling(ctx context.Context, t domain.PlayerMediaTask) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.reconcile_player_media($1,$2,$3,$4,$5,$6,$7,$8)`, mediaExecutionArgs(t.Scope, t.Receipt.OperationID, t.ClaimID, t.LeaseEpoch)...)
	return mediaExecutionError(e)
}
func (*PlayerMediaExecutionStore) Publish(ctx context.Context, t domain.PlayerMediaTask, s domain.PlayerMediaSidecar) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	body := mediaExecutionJSON(s)
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.player_media_sidecars(tenant_id,principal_id,region,instance_id,branch_id,operation_id,version,body_json,body_hash,terminal_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, mediaExecutionArgs(t.Scope, t.Receipt.OperationID, s.Version, body, routingRawHash([]byte(body)), s.TerminalHash)...)
	return mediaExecutionError(e)
}
func (*PlayerMediaExecutionStore) FinishAborted(ctx context.Context, t domain.PlayerMediaTask, hash string) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.abort_player_media_job($1,$2,$3,$4,$5,$6,$7)`, mediaExecutionArgs(t.Scope, t.Receipt.OperationID, hash)...)
	return mediaExecutionError(e)
}
func (s *PlayerMediaExecutionStore) Discover(ctx context.Context, limit uint32) ([]domain.PlayerMediaClaim, error) {
	if limit < 1 || limit > 32 || !domain.ValidPerformancePolicyID(s.workerID, "worker") {
		return nil, domain.ErrPlayerMediaInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT tenant_id,principal_id,region,instance_id,branch_id,operation_id,task_id,task_version FROM dreamecho_operations.discover_player_media($1,$2)`, s.workerID, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.PlayerMediaClaim{}
	for rows.Next() {
		c := domain.PlayerMediaClaim{WorkerID: s.workerID}
		if e = rows.Scan(&c.Scope.TenantID, &c.Scope.PrincipalID, &c.Scope.Region, &c.Scope.InstanceID, &c.Scope.BranchID, &c.OperationID, &c.TaskID, &c.ExpectedTaskVersion); e != nil {
			return nil, e
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (*PlayerMediaExecutionStore) ExcludeUnconsumed(ctx context.Context, t domain.PlayerMediaTask, reason string) (domain.PlayerMediaExclusion, error) {
	var out domain.PlayerMediaExclusion
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT evidence_hash,control_version,fence,authority_generation,reason FROM dreamecho_operations.exclude_player_media_unconsumed($1,$2,$3,$4,$5,$6,$7,$8,$9)`, mediaExecutionArgs(t.Scope, t.Receipt.OperationID, t.ClaimID, t.LeaseEpoch, reason)...).Scan(&out.Hash, &out.ControlVersion, &out.Fence, &out.AuthorityGeneration, &out.Reason)
	return out, mediaExecutionError(e)
}
func (*PlayerMediaExecutionStore) RecordStage(ctx context.Context, t domain.PlayerMediaTask, r domain.PlayerMediaStageRecord) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.record_player_media_stage($1,$2,$3,$4,$5,$6,$7::jsonb)`, t.Scope.TenantID, t.Scope.PrincipalID, t.Scope.Region, t.Receipt.OperationID, t.ClaimID, t.LeaseEpoch, mediaExecutionJSON(r))
	return mediaExecutionError(e)
}
func (s *PlayerMediaExecutionStore) PendingStageErasures(ctx context.Context, limit uint32) ([]domain.PlayerMediaStageErasure, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT tenant_id,principal_id,region,instance_id,branch_id,operation_id,record_json FROM dreamecho_operations.pending_player_media_erasure($1,$2)`, s.workerID, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.PlayerMediaStageErasure{}
	for rows.Next() {
		var item domain.PlayerMediaStageErasure
		var raw []byte
		if e = rows.Scan(&item.Scope.TenantID, &item.Scope.PrincipalID, &item.Scope.Region, &item.Scope.InstanceID, &item.Scope.BranchID, &item.OperationID, &raw); e != nil {
			return nil, e
		}
		if json.Unmarshal(raw, &item.Record) != nil {
			return nil, domain.ErrPlayerMediaConflict
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
func (*PlayerMediaExecutionStore) AcknowledgeStageErasure(ctx context.Context, t domain.PlayerMediaTask, r domain.PlayerMediaStageRecord) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.ack_player_media_erasure($1,$2,$3,$4,$5)`, t.Scope.TenantID, t.Scope.PrincipalID, t.Scope.Region, t.Receipt.OperationID, r.ObjectVersionID)
	return mediaExecutionError(e)
}
