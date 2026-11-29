// Package facade coordinates Core phases through the owning module facades.
package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	world "dreamecho.local/core/internal/world/application/facade"
	"errors"
	"sync/atomic"
	"time"
)

type Scope = domain.Scope
type Knowledge = domain.Knowledge
type Identity = interaction.Identity
type Location = domain.Location
type Event = domain.Event
type PendingWork = domain.PendingWork

const (
	Committed         = domain.Committed
	KnownNotCommitted = domain.KnownNotCommitted
	Reconciling       = domain.Reconciling
)

var (
	ErrInvalid      = domain.ErrInvalid
	ErrAuthority    = domain.ErrAuthority
	ErrConflict     = domain.ErrConflict
	ErrNotFound     = domain.ErrNotFound
	ErrInconsistent = domain.ErrInconsistent
	ErrPricePolicy  = domain.ErrPricePolicy
)
var ErrReconciliationRequired = errors.New("original commit requires read-only reconciliation")

// ServerPrice is the trusted frozen policy's decision, never client pricing.
type ServerPrice struct {
	Binding           commerce.ActionBinding
	Currency, Version string
	Units             commerce.CreditUnits
	Free              bool
}

// The final bytes are the canonical wire QuoteAction, including branch/revision.
type PricePolicy interface {
	Price(context.Context, Scope, world.Intent, []byte) (ServerPrice, error)
}

// CandidateDecoder maps already governed candidate bytes to a world proposal.
// Runtime transport validates its contract; world alone validates game rules.
type CandidateDecoder interface {
	DecodeCandidate([]byte, CandidateBinding) (world.Proposal, error)
}

// PresentationCompiler is deterministic and performs no external calls. Its
// output contains only approved display material, never raw internal candidates.
type PresentationCompiler interface {
	CompilePresentation(PresentationCommand) (PresentationArtifact, error)
	ValidatePresentation([]byte) error
}
type PresentationCommand struct {
	Scope Scope
	// ContentVersion comes from the World's immutable entry binding.
	ContentVersion             string
	EntryKind                  string
	Identity                   Identity
	ReceiptID, EventID, Locale string
	CandidateJSON              []byte
	ApprovedWorld              world.WorldState
	Manifest                   memory.SourceManifest
	PublicChoices              []ApprovedPublicChoice
}
type PresentationArtifact struct {
	SourceID, BodyHash string
	JSON               []byte
}

// CandidateBinding is assembled from current Core controls and the Memory
// manifest, independently of any identity claimed by generated candidate bytes.
type CandidateBinding struct {
	Identity                                                                        Identity
	CandidateID, CommitAttemptID, ContextReceiptID, ContextHash, SourceManifestHash string
	ExpectedRevision, Fence, AuthorityGeneration, PlanRevision                      uint64
}
type Config struct {
	UnitOfWork           ports.UnitOfWork
	Store                ports.Store
	Authority            ports.AuthorityVerifier
	PricePolicy          PricePolicy
	CandidateDecoder     CandidateDecoder
	PresentationCompiler PresentationCompiler
	// Required only by the actor-private lane; adapter preserves the established
	// canonical hash bytes without coupling application code to platform/wire.
	ActorPrivateHasher ports.ActorPrivateHasher
	// Optional same-TxB governed media attachment; no provider or storage I/O.
	PresentationMediaBinder func(context.Context, Scope, []byte) ([]byte, error)
	World                   *world.Service
	Commerce                *commerce.Service
	Interaction             *interaction.Service
	Memory                  *memory.Service
	// Current installations may capture actual public observations in TxB.
	// Historical schema fixtures keep their original lane with the default false.
	CommittedExperienceCaptureEnabled bool
	EntryGate                         *PrivatePlaytestGate
	WorkerServiceLogin                string
	Now                               func() time.Time
}
type Service struct {
	config Config
	worker *WorkerService
}

func New(c Config) *Service {
	if c.Now == nil {
		c.Now = time.Now
	}
	return &Service{config: c}
}

type AcceptCommand struct {
	Identity                                                            Identity
	OperationID, ClientMessageID, IdempotencyKey, InputSourceID, Locale string
	JobID, AcceptedEventID                                              string
	ExpectedRevision, Fence                                             uint64
	SessionEpoch                                                        uint64
	AuthorizationVersion                                                uint64
	QuoteID                                                             string
	// Subject expiry is captured from the verified session, never public body.
	SubjectExpiresAt string
	playerRetail     *PlayerRetailTurnService
	// IntentJSON is canonicalized and retained only in the governed input source.
	IntentJSON []byte
	// RequestJSON is the exact validated CreateTurnRequest, kept transiently.
	RequestJSON []byte
}
type AcceptResult struct {
	Knowledge Knowledge
	Accepted  interaction.Accepted
}
type PrepareCommand struct {
	Identity                                                                              Identity
	CommitAttemptID, CandidateID, CandidateSourceID, CandidateContentHash, ProposalDigest string
	ManifestID, ContextReceiptID, ContextHash                                             string
	Sources                                                                               []memory.SourceRef
	ManifestGovernanceRevision                                                            *memory.GovernanceRevision
	ExpectedRevision, Fence, AuthorityGeneration                                          uint64
}
type PhaseResult struct {
	Knowledge Knowledge
	Snapshot  interaction.ControlSnapshot
	Permit    *CommitPermit
}

// CommitPermit cannot be reconstructed from a durable PREPARED record. Copies
// share one private token; a restart or an unknown phase never grants another TxB.
type CommitPermit struct{ token *commitToken }
type commitToken struct {
	owner    *Service
	identity Identity
	attempt  string
	consumed atomic.Bool
}
type CommitCommand struct {
	Identity                                                Identity
	CommitAttemptID, ReceiptID, WorldEventID, OutboxEventID string
	Permit                                                  *CommitPermit
}
type AbortCommand struct {
	Identity                                           Identity
	DecisionID, AbortDecisionID, OutboxEventID, Reason string
	// AutomaticFailure is an Engine-owned proof. User cancellation/reconciliation
	// has separate explicit semantics and does not use this private token.
	AutomaticFailure *AutomaticFailureGuard
	workerClose      *workerDeadLetter
}
type AutomaticFailureGuard struct {
	owner             *Service
	scope             Scope
	identity          Identity
	fence, generation uint64
	beforeDispatch    bool
}
type InspectResult struct {
	Knowledge Knowledge
	Snapshot  interaction.ControlSnapshot
}
