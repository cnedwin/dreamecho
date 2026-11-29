package postgres

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
)

var _ ports.ReviewRepository = (*Repository)(nil)

type recordCursor struct {
	Version                         string `json:"v"`
	ScopeHash                       string `json:"scope"`
	AfterID                         string `json:"after"`
	SourceSequence, ProfileRevision uint64
	Governance                      domain.GovernanceRevision
}

func recordCursorScope(s domain.Scope, observer string) string {
	raw, _ := json.Marshal(struct {
		Scope    domain.Scope
		Observer string
	}{s, observer})
	return learningBodyHash(string(raw))
}

func (r *Repository) ListRecords(ctx context.Context, s domain.Scope, c domain.RecordPageQuery) (result domain.RecordPage, err error) {
	err = withMemoryObserver(ctx, c.ObserverID, func(tx context.Context) error { var e error; result, e = r.listRecords(tx, s, c); return e })
	return
}

func (r *Repository) listRecords(ctx context.Context, s domain.Scope, c domain.RecordPageQuery) (domain.RecordPage, error) {
	g, err := r.governance(ctx, s, false)
	if err != nil {
		return domain.RecordPage{}, err
	}
	if r.validator == nil {
		return domain.RecordPage{}, domain.ErrInvalid
	}
	out := domain.RecordPage{Records: []json.RawMessage{}, GovernanceRevision: g.Revision}
	after := ""
	if c.Cursor != "" {
		raw, e := base64.RawURLEncoding.DecodeString(c.Cursor)
		if e != nil {
			return out, domain.ErrInvalid
		}
		var cursor recordCursor
		if json.Unmarshal(raw, &cursor) != nil || cursor.Version != "dreamecho.memory.page.v1" || cursor.ScopeHash != storyRecordCursorScope(s, c) || !domain.PreferenceID(cursor.AfterID, "memory") {
			return out, domain.ErrInvalid
		}
		if cursor.Governance != g.Revision || cursor.SourceSequence != g.SourceSequence || cursor.ProfileRevision != g.ProfileRevision {
			return out, domain.ErrConflict
		}
		after = cursor.AfterID
	}
	tx, _ := platform.Session(ctx)
	rows, err := tx.Query(ctx, "SELECT m.memory_id,m.projection->'body' FROM dreamecho_memory.records m LEFT JOIN dreamecho_memory.committed_memory_provenance p USING(tenant_id,principal_id,region,instance_id,branch_id,memory_id) WHERE m.tenant_id=$1 AND m.principal_id=$2 AND m.region=$3 AND m.instance_id=$4 AND m.branch_id=$5 AND m.observer_id=$6 AND m.memory_id>$7 AND m.lifecycle='ACTIVE' AND m.valid_from<=statement_timestamp() AND (m.valid_until IS NULL OR m.valid_until>statement_timestamp()) AND (m.layer='L1' OR p.memory_id IS NOT NULL OR dreamecho_memory.story_profile_command_record_admitted(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.memory_id,m.observer_id)) AND ($8='' OR m.layer=$8) ORDER BY m.memory_id LIMIT 129", args(s, c.ObserverID, after, c.Layer)...)
	if err != nil {
		return out, err
	}
	type candidate struct {
		id  string
		raw []byte
	}
	candidates := []candidate{}
	for rows.Next() {
		var x candidate
		if err = rows.Scan(&x.id, &x.raw); err != nil {
			rows.Close()
			return out, err
		}
		candidates = append(candidates, x)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	last := after
	used := 0
	more := false
	readRefs := map[string]domain.SourceRef{}
	displayRoots := map[string]bool{}
	var recordDeadline time.Time
	for index, x := range candidates {
		if index == 128 || len(out.Records) == c.Limit {
			more = true
			break
		}
		var body map[string]any
		if json.Unmarshal(x.raw, &body) != nil {
			return out, domain.ErrInvalid
		}
		raw, _ := json.Marshal(body["sourceManifest"])
		var manifest domain.SourceManifest
		if json.Unmarshal(raw, &manifest) != nil || len(manifest.Sources) < 1 || len(manifest.Sources) > 256 {
			return out, domain.ErrInvalid
		}
		readCount := len(readRefs) + len(manifest.Sources)
		if c.RequireComplete {
			readCount = len(readRefs)
			for _, ref := range manifest.Sources {
				if _, found := readRefs[ref.SourceID]; !found {
					readCount++
				}
			}
		}
		if readCount > 256 {
			more = true
			break
		}
		allowed := true
		refs := map[string]domain.SourceRef{}
		for _, ref := range manifest.Sources {
			actual, found := readRefs[ref.SourceID]
			if !found {
				actual, err = r.ReadSource(ctx, s, ref.SourceID)
				if err != nil {
					if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrBlocked) {
						allowed = false
						break
					}
					return out, err
				}
				readRefs[actual.SourceID] = actual
			}
			if actual.SourceRevision != ref.SourceRevision || actual.ContentHash != ref.ContentHash || actual.GovernanceRevision != ref.GovernanceRevision {
				allowed = false
				break
			}
			refs[actual.SourceID] = actual
		}
		if !allowed {
			last = x.id
			continue
		}
		if fact, ok := body["fact"].(map[string]any); ok {
			var suppressed bool
			err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM dreamecho_memory.profile_suppressions WHERE "+whereScope+" AND active AND (observer_id IS NULL OR observer_id=$6) AND purpose=$7 AND (facet IN('*','all',$8) OR source_id IN(SELECT source_id FROM dreamecho_memory.records WHERE "+whereScope+" AND memory_id=$9)))", args(s, c.ObserverID, fact["purpose"], fact["facet"], x.id)...).Scan(&suppressed)
			if err != nil {
				return out, err
			}
			if suppressed {
				last = x.id
				continue
			}
		}
		current := rewriteProjection(body, refs, g.Revision)
		encoded, e := json.Marshal(current)
		if e != nil || r.validator.Validate("#/$defs/MemoryRecord", encoded) != nil {
			return out, domain.ErrInvalid
		}
		if used+len(encoded) > 1048576 {
			more = true
			break
		}
		out.Records = append(out.Records, encoded)
		for _, ref := range manifest.Sources {
			displayRoots[ref.SourceID] = true
		}
		var validity struct {
			ValidPeriod struct {
				EndsAt *time.Time `json:"endsAt"`
			} `json:"validPeriod"`
			ExpiresAt *time.Time `json:"expiresAt"`
		}
		if json.Unmarshal(encoded, &validity) != nil {
			return out, domain.ErrInvalid
		}
		for _, until := range []*time.Time{validity.ValidPeriod.EndsAt, validity.ExpiresAt} {
			if until != nil && (recordDeadline.IsZero() || until.Before(recordDeadline)) {
				recordDeadline = *until
			}
		}
		used += len(encoded)
		last = x.id
	}
	if more && c.RequireComplete {
		return out, domain.ErrBudget
	}
	if more && last != after {
		cursor := recordCursor{"dreamecho.memory.page.v1", storyRecordCursorScope(s, c), last, g.SourceSequence, g.ProfileRevision, g.Revision}
		raw, _ := json.Marshal(cursor)
		out.NextCursor = base64.RawURLEncoding.EncodeToString(raw)
	}
	if len(displayRoots) > 0 {
		ids := make([]string, 0, len(displayRoots))
		for id := range displayRoots {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		err = tx.QueryRow(ctx, "SELECT issued_at,expires_at FROM dreamecho_memory.player_memory_sources_view_lease($1,$2,$3,$4,$5,$6::text[])", args(s, ids)...).Scan(&out.IssuedAt, &out.ExpiresAt)
		if err != nil {
			return out, storageError(err)
		}
	} else {
		out.IssuedAt = g.CutoffAt
		out.ExpiresAt = g.CutoffAt.Add(30 * time.Second)
	}
	if !recordDeadline.IsZero() && recordDeadline.Before(out.ExpiresAt) {
		out.ExpiresAt = recordDeadline
	}
	if !out.ExpiresAt.After(out.IssuedAt) {
		return out, domain.ErrBlocked
	}
	return out, nil
}
