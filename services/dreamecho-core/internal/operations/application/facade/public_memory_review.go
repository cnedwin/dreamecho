package facade

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	memory "dreamecho.local/core/internal/memory/application/facade"
)

func memoryPublicError(err error) error {
	switch {
	case errors.Is(err, memory.ErrInvalid):
		return PublicFailure{400, "DREAMECHO_REQUEST_INVALID", false}
	case errors.Is(err, memory.ErrNotFound):
		return PublicFailure{404, "DREAMECHO_RESOURCE_NOT_FOUND", false}
	case errors.Is(err, memory.ErrConflict):
		return PublicFailure{409, "DREAMECHO_WORLD_REVISION_CONFLICT", false}
	case errors.Is(err, memory.ErrBlocked):
		return PublicFailure{403, "DREAMECHO_IDENTITY_FORBIDDEN", false}
	default:
		return publicError(err)
	}
}

func (p *PublicCore) listMemoryRecords(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if p == nil || p.config.Memory == nil || p.config.World == nil || p.config.Identity == nil || p.config.UnitOfWork == nil || p.config.Validator == nil || p.config.Coordinator == nil || !p.config.Coordinator.ready() {
		return PublicResponse{}, unavailable()
	}
	v := ownerScope(r.Subject)
	v.InstanceID = r.Parameters["instanceId"]
	v.BranchID = r.Parameters["branchId"]
	limit := 20
	if r.Parameters["limit"] != "" {
		value, err := strconv.Atoi(r.Parameters["limit"])
		if err != nil {
			return PublicResponse{}, publicError(ErrInvalid)
		}
		limit = value
	}
	query := memory.RecordPageQuery{ObserverID: r.Parameters["observerCharacterId"], Limit: limit, Cursor: r.Parameters["cursor"]}
	var response PublicResponse
	knowledge, err := p.config.UnitOfWork.Within(ctx, v, func(tx context.Context) error {
		if err := p.config.Identity.AuthorizeInTransaction(tx, r.Subject, "PLAYER", time.Now()); err != nil {
			return err
		}
		if err := p.contentAuthority(tx, r, false); err != nil {
			return err
		}
		// The current authenticated owner must actually own this exact branch;
		// an actor id in a query is never a cross-account permission assertion.
		if _, err := p.config.World.Read(tx, worldScope(v)); err != nil {
			return err
		}
		page, err := p.config.Memory.ListRecords(tx, memoryScope(v), query)
		if err != nil {
			return err
		}
		authorityUntil, err := p.config.Identity.AuthorizedUntilInTransaction(tx, r.Subject, "PLAYER", time.Now())
		if err != nil {
			return err
		}
		if authorityUntil.Before(page.ExpiresAt) {
			page.ExpiresAt = authorityUntil
		}
		if !time.Now().Before(page.ExpiresAt) || !page.IssuedAt.Before(page.ExpiresAt) {
			return memory.ErrBlocked
		}
		value := map[string]any{"schemaVersion": "2", "records": page.Records, "governanceRevision": page.GovernanceRevision, "issuedAt": page.IssuedAt.UTC().Format(time.RFC3339Nano), "expiresAt": page.ExpiresAt.UTC().Format(time.RFC3339Nano)}
		if page.NextCursor != "" {
			value["nextCursor"] = page.NextCursor
		}
		raw, err := json.Marshal(value)
		if err != nil || p.config.Validator.Validate("#/$defs/MemoryRecordPageV2", raw) != nil {
			return memory.ErrInvalid
		}
		response = PublicResponse{Status: 200, Body: raw, Headers: map[string]string{"Cache-Control": "no-store"}}
		if err := p.contentAuthority(tx, r, false); err != nil {
			return err
		}
		return p.config.Identity.AuthorizeInTransaction(tx, r.Subject, "PLAYER", time.Now())
	})
	if err != nil {
		return PublicResponse{}, memoryPublicError(err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
