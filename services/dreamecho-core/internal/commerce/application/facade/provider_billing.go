package facade

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"time"

	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
)

type ProviderBillingScope = domain.ProviderBillingScope
type ProviderBillingCall = domain.ProviderBillingCall
type ProviderBillingAuthority = domain.ProviderBillingAuthority
type ProviderBillingWork = domain.ProviderBillingWork
type ProviderBillingWriteResult = domain.ProviderBillingWriteResult
type ProviderBillingCommand = ports.ProviderBillingCommand
type ProviderBillingKnowledge = ports.ProviderBillingKnowledge

// The independent supplier receipt adapter is never a Runtime execution client.
// Fetch is a read-only lookup of an existing call; it may not generate content,
// reserve funds, retry dispatch, or invoke a replacement provider.
type ProviderBillingEvidenceSource interface {
	Fetch(context.Context, ProviderBillingAuthority, ProviderBillingCall) (domain.VerifiedProviderBillingEvidence, error)
	VerifyStored(ProviderBillingAuthority, ProviderBillingCall, []byte) (domain.VerifiedProviderBillingEvidence, error)
}
type ProviderBillingConfig struct {
	Enabled    bool
	UnitOfWork ports.ProviderBillingUnitOfWork
	Store      ports.ProviderBillingStore
	Source     ProviderBillingEvidenceSource
	// Required independent writer/history proof, checked before and after every
	// metadata transaction, including originals. Database self-assertion is insufficient.
	Authority   func(context.Context, ProviderBillingScope) error
	AuthorityID string
	Now         func() time.Time
}
type ProviderBillingService struct{ config ProviderBillingConfig }

func NewProviderBillingService(c ProviderBillingConfig) (*ProviderBillingService, error) {
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Enabled && (c.UnitOfWork == nil || c.Store == nil || c.Source == nil || c.Authority == nil || !billingAuthorityID(c.AuthorityID)) {
		return nil, domain.ErrProviderBillingUnavailable
	}
	return &ProviderBillingService{c}, nil
}
func billingAuthorityID(s string) bool {
	return len(s) == len("de_billingauth_")+26 && typedID.MatchString(s) && s[:len("de_billingauth_")] == "de_billingauth_"
}
func billingCommandID() (string, error) {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", e
	}
	return "de_billingcommand_" + base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(b[:]), nil
}
func (s *ProviderBillingService) transaction(ctx context.Context, v ProviderBillingScope, fn func(context.Context) error) (ProviderBillingKnowledge, error) {
	if s == nil || !s.config.Enabled || !domain.ValidProviderBillingScope(v) {
		return ports.ProviderBillingNotCommitted, domain.ErrProviderBillingUnavailable
	}
	k, e := s.config.UnitOfWork.WithinBilling(ctx, v, func(tx context.Context) error {
		if e := s.config.Authority(tx, v); e != nil {
			return e
		}
		if e := fn(tx); e != nil {
			return e
		}
		return s.config.Authority(tx, v)
	})
	if k == ports.ProviderBillingReconciling {
		return k, errors.Join(domain.ErrProviderBillingUnknownCommit, e)
	}
	if e != nil {
		return k, e
	}
	if k != ports.ProviderBillingCommitted {
		return k, domain.ErrProviderBillingUnavailable
	}
	return k, nil
}

// Reconcile starts a new durable metadata command only after the prior original
// permits it. A known committed APPLYING transition alone creates this process's
// one-use apply permission. A crash/unknown COMMIT never reconstructs it.
func (s *ProviderBillingService) Reconcile(ctx context.Context, v ProviderBillingScope, callID string) (ProviderBillingCommand, error) {
	var command ProviderBillingCommand
	if s == nil || !s.config.Enabled {
		return command, domain.ErrProviderBillingUnavailable
	}
	id, e := billingCommandID()
	if e != nil {
		return command, e
	}
	command.CommandID = id
	_, e = s.transaction(ctx, v, func(tx context.Context) error {
		original, e := s.config.Store.BeginBillingCommand(tx, v, s.config.AuthorityID, callID, id)
		if e == nil {
			command = original
		}
		return e
	})
	if e != nil {
		return command, e
	}
	// Already armed, complete, or in a previous process's fetch: original only.
	if command.Phase != "FETCHING" && command.Phase != "STAGED" {
		return command, nil
	}
	if command.Phase == "FETCHING" && command.CommandID != id {
		return command, nil
	}
	var verified domain.VerifiedProviderBillingEvidence
	if command.Phase == "STAGED" {
		verified, e = s.config.Source.VerifyStored(command.Authority, command.Call, command.Envelope)
	} else {
		verified, e = s.config.Source.Fetch(ctx, command.Authority, command.Call)
	}
	if e != nil {
		// Only before APPLYING. This does not claim zero cost or release liability.
		_, finish := s.transaction(ctx, v, func(tx context.Context) error { return s.config.Store.FailBillingFetch(tx, v, command.CommandID) })
		return command, errors.Join(e, finish)
	}
	if command.Phase == "FETCHING" {
		command.EvidenceHash = verified.Hash()
		_, e = s.transaction(ctx, v, func(tx context.Context) error {
			return s.config.Store.StageBillingEvidence(tx, v, command.CommandID, verified)
		})
		if e != nil {
			return command, e
		}
	}
	_, e = s.transaction(ctx, v, func(tx context.Context) error { return s.config.Store.ArmBillingApply(tx, v, command.CommandID) })
	if e != nil {
		return command, e
	}
	command.Phase = "APPLYING"
	command.EvidenceHash = verified.Hash()
	var result ProviderBillingWriteResult
	_, e = s.transaction(ctx, v, func(tx context.Context) error {
		var e error
		result, e = s.config.Store.AppendBillingEvidence(tx, v, command.CommandID, verified)
		return e
	})
	if e != nil {
		return command, e
	}
	command.Phase = "APPLIED"
	command.Result = &result
	command.Envelope = nil
	return command, nil
}

// Inspect is the sole recovery entry for an unknown APPLYING/append COMMIT.
// Absence, expired evidence and an empty original are never free-cost proof.
func (s *ProviderBillingService) Inspect(ctx context.Context, v ProviderBillingScope, id string) (ProviderBillingCommand, error) {
	var out ProviderBillingCommand
	_, e := s.transaction(ctx, v, func(tx context.Context) error {
		var e error
		out, e = s.config.Store.ReadBillingCommand(tx, v, s.config.AuthorityID, id)
		return e
	})
	return out, e
}
func (s *ProviderBillingService) RunPending(ctx context.Context, namespace ProviderBillingScope, limit int) error {
	if limit < 1 || limit > 16 {
		return domain.ErrProviderBillingInvalid
	}
	var work []ProviderBillingWork
	_, e := s.transaction(ctx, namespace, func(tx context.Context) error {
		var e error
		work, e = s.config.Store.ListBillingWork(tx, namespace, s.config.AuthorityID, limit)
		return e
	})
	if e != nil {
		return e
	}
	for _, w := range work {
		if _, e = s.Reconcile(ctx, w.Scope, w.ProviderCallID); e != nil {
			return e
		}
	}
	return nil
}
