package facade

import (
	"context"
	"encoding/json"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
)

type performanceQuotePurpose struct {
	Kind                  string `json:"kind"`
	BranchID              string `json:"branchId"`
	ExpectedWorldRevision uint64 `json:"expectedWorldRevision"`
	Locale                string `json:"locale"`
	Editor                *struct {
		Kind             string `json:"kind"`
		CharacterAssetID string `json:"characterAssetId"`
		PackageID        string `json:"packageId"`
		Revision         uint64 `json:"revision"`
		ContentHash      string `json:"contentHash"`
	} `json:"editor"`
}

// The closed wire shape and capability matrix are checked by Commerce first.
// This step verifies actual current purpose/source rights in the same UOW.
func (p *PublicCore) admitPerformanceQuotePurpose(ctx context.Context, r PublicRequest, scope Scope, purpose performanceQuotePurpose, command commerce.PerformanceQuoteCommand) (func(context.Context) error, *time.Time, error) {
	noop := func(context.Context) error { return nil }
	switch purpose.Kind {
	case "world_turn":
		if p.config.World == nil || p.config.Memory == nil || command.Request.Task.Selection.Capability != "chat_text" {
			return nil, nil, commerce.ErrPerformanceQuoteUnavailable
		}
		entry, err := p.config.Coordinator.admitEntry(ctx, scope)
		if err != nil {
			return nil, nil, err
		}
		if _, err = p.config.Memory.LockGovernanceMetadata(ctx, memoryScope(scope)); err != nil {
			return nil, nil, err
		}
		branch, err := p.config.World.LockBranch(ctx, worldScope(scope))
		if err != nil {
			return nil, nil, err
		}
		if branch.Revision != purpose.ExpectedWorldRevision || branch.ActiveTurnID != "" {
			return nil, nil, ErrConflict
		}
		if err = p.config.Coordinator.checkEntryTurnBudget(ctx, scope, entry); err != nil {
			return nil, nil, err
		}
		var cutoff *time.Time
		if entry.proof != nil && entry.proof.binding.Kind == "private_playtest" {
			if purpose.Locale != entry.proof.grant.Metadata.Version.ContentRevision.Locale {
				return nil, nil, playtestUnsupported("locale")
			}
			deadline := entry.proof.grant.Metadata.ExpiresAt
			if !entry.proof.authorizationExpiresAt.IsZero() && entry.proof.authorizationExpiresAt.Before(deadline) {
				deadline = entry.proof.authorizationExpiresAt
			}
			cutoff = &deadline
		}
		return func(tail context.Context) error { return p.config.Coordinator.tailEntry(tail, scope, entry) }, cutoff, nil
	case "account_generation":
		if purpose.Editor == nil || command.Request.Task.Selection.Capability == "voice_clone" {
			return nil, nil, commerce.ErrPerformanceQuoteUnavailable
		}
		editor := purpose.Editor
		var check func(context.Context) error
		switch editor.Kind {
		case "scratch":
			return noop, nil, nil
		case "character_asset":
			if p.config.Characters == nil {
				return nil, nil, commerce.ErrPerformanceQuoteUnavailable
			}
			if err := p.config.Characters.LockOwner(ctx, contentOwner(r)); err != nil {
				return nil, nil, err
			}
			check = func(tx context.Context) error {
				head, err := p.config.Characters.GetHead(tx, contentOwner(r), editor.CharacterAssetID)
				if err != nil {
					return err
				}
				if head.Metadata.Status != "active" || head.Snapshot.Availability != "available" || head.Metadata.Revision != editor.Revision || head.Metadata.ContentHash != editor.ContentHash {
					return commerce.ErrPerformanceQuoteReviewRequired
				}
				return nil
			}
		case "world_draft":
			if p.config.Content == nil {
				return nil, nil, commerce.ErrPerformanceQuoteUnavailable
			}
			if err := p.config.Content.LockUpdateKey(ctx, contentOwner(r), r.IdempotencyKey); err != nil {
				return nil, nil, err
			}
			check = func(tx context.Context) error {
				head, err := p.config.Content.GetHead(tx, contentOwner(r), editor.PackageID)
				if err != nil {
					return err
				}
				if head.Snapshot.Availability != "available" || head.Metadata.Revision != editor.Revision || head.Metadata.ContentHash != editor.ContentHash {
					return commerce.ErrPerformanceQuoteReviewRequired
				}
				return nil
			}
		default:
			return nil, nil, commerce.ErrPerformanceQuoteInvalid
		}
		if err := check(ctx); err != nil {
			return nil, nil, err
		}
		return check, nil, nil
	default:
		// Existing governed media/cue/voice grants are a separate dependency.
		// Accepting a syntactically valid source reference cannot create rights.
		return nil, nil, commerce.ErrPerformanceQuoteUnavailable
	}
}

func decodePerformanceQuotePurpose(command commerce.PerformanceQuoteCommand) (performanceQuotePurpose, error) {
	var value performanceQuotePurpose
	if json.Unmarshal(command.Request.Task.Purpose, &value) != nil {
		return value, commerce.ErrPerformanceQuoteInvalid
	}
	return value, nil
}
