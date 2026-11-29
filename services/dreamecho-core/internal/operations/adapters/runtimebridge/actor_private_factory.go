package runtimebridge

import (
	"bytes"
	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
	"time"
)

// The key is service-owned configuration, never a client/model-supplied proof.
// Route data below comes from the actual current SQL route registration read by
// Core, and is rechecked under admission before any permit can be returned.
type ActorRuntimeStepFactory struct {
	validator *wire.Validator
	key       []byte
}

func NewActorRuntimeStepFactory(v *wire.Validator, key []byte) (*ActorRuntimeStepFactory, error) {
	if v == nil || len(key) < 32 {
		return nil, ErrBoundary
	}
	return &ActorRuntimeStepFactory{v, bytes.Clone(key)}, nil
}
func (f *ActorRuntimeStepFactory) Prepare(s core.ActorPrivateStepSnapshot, c core.DispatchCommand) (core.DispatchCommand, core.DispatchAssembler, memory.SourceManifest, error) {
	bad := func() (core.DispatchCommand, core.DispatchAssembler, memory.SourceManifest, error) {
		return c, nil, memory.SourceManifest{}, ErrBoundary
	}
	if f == nil || s.Stage.Stage != s.Route.Stage || s.Stage.RouteHash != s.Route.RouteHash || s.Stage.ModelKey != s.Route.ModelKey || s.Stage.OutputRightsHash != s.Route.OutputRightsHash || s.DeadlineAt.IsZero() || s.DeadlineAt.After(s.Route.ValidUntil) {
		return bad()
	}
	pack, e := rawObject(s.Context.JSON)
	if e != nil {
		return bad()
	}
	read, ok := pack["readScope"].(map[string]any)
	if !ok {
		return bad()
	}
	world, ok := pack["worldPerception"].(map[string]any)
	if !ok {
		return bad()
	}
	actor, ok := read["observerCharacterId"].(string)
	if !ok {
		return bad()
	}
	scene, ok := world["sceneId"].(string)
	if !ok {
		return bad()
	}
	route := s.Route.RuntimeAuthorization
	input := ActorRuntimeInput{StagePlan: s.Stage, ActorCharacterID: actor, SceneID: scene, WorldRevision: c.ExpectedRevision, ProviderIdentity: route.ProviderIdentity, ProviderIdempotencyKey: s.Stage.ProviderCallID, ConfigurationHash: route.Reference.ConfigurationHash, ContextPack: s.Context.JSON, DeadlineAt: s.DeadlineAt}
	manifest := s.Context.SourceManifest
	c.ContextHash = s.Context.ContextHash
	c.GovernanceRevision = s.Context.Governance.Revision
	if s.Stage.Stage == "private_planner" {
		if s.Certificate != nil || s.Approval.ActorCharacterID != actor || s.Approval.DispatchID != s.Stage.DispatchID || s.PlanHash == "" || s.Approval.SceneID != scene || s.Approval.WorldRevision != c.ExpectedRevision {
			return bad()
		}
		input.PlanHash = s.PlanHash
		input.ReleaseHash = s.Plan.ReleaseHash
		input.RoleConsentHash = s.Approval.RoleConsentHash
		input.Options = append([]core.ActorPrivateOption(nil), s.Approval.Options...)
		private, e := NewAssembler(f.validator, f.key, StepInput{Context: s.Context, Input: s.Input, IntentJSON: []byte(s.Input.Text), Lifetime: time.Minute})
		if e != nil || !equal(private.Manifest(), manifest) {
			return bad()
		}
		input.WorkingIntent = marshal(private.working)
		c.WorkingInputSourceID = s.Input.Ref.SourceID
	} else if s.Stage.Stage == "public_realizer" {
		if s.Certificate == nil || s.Certificate.ActorCharacterID != actor || s.Certificate.SceneID != scene || s.Certificate.WorldRevision != c.ExpectedRevision || s.PlanHash != "" || s.Plan.QuoteID != "" || s.Approval.DispatchID != "" {
			return bad()
		}
		// Reuse only the existing pure source/working-intent compiler. Its legacy
		// dispatch Build/Seal and counters are never invoked for these paid stages.
		public, e := NewAssembler(f.validator, f.key, StepInput{Context: s.Context, Input: s.Input, IntentJSON: []byte(s.Input.Text), Lifetime: time.Minute})
		if e != nil {
			return bad()
		}
		manifest = public.Manifest()
		input.ExecutionManifest = marshal(manifest)
		input.WorkingIntent = marshal(public.working)
		input.PublicCertificate = marshal(s.Certificate)
		c.WorkingInputSourceID = s.Input.Ref.SourceID
	} else {
		return bad()
	}
	c.ManifestHash = manifest.ManifestHash
	c.Sources = append([]memory.SourceRef(nil), manifest.Sources...)
	builder, e := NewActorRuntimeAssembler(f.validator, f.key, input)
	if e != nil {
		return bad()
	}
	return c, builder, manifest, nil
}

// Route selection stays outside the Runtime payload and is fixed before the
// one-use permit. Different actors can use different independently approved
// private/public provider configurations without a silent global default.
type ActorRuntimeRouteClient struct {
	Stage, RouteHash, ConfigurationHash string
	Client                              *ActorRuntimeClient
}

func ActorRuntimeRouteResolver(routes []ActorRuntimeRouteClient) func(core.ActorPrivateRuntimeRoute) (core.ActorPrivateRuntimeInvoker, error) {
	copied := append([]ActorRuntimeRouteClient(nil), routes...)
	return func(route core.ActorPrivateRuntimeRoute) (core.ActorPrivateRuntimeInvoker, error) {
		var selected *ActorRuntimeClient
		for _, r := range copied {
			if r.Stage == route.Stage && r.RouteHash == route.RouteHash && r.ConfigurationHash == route.RuntimeAuthorization.Reference.ConfigurationHash {
				if selected != nil || r.Client == nil || r.Client.stage != route.Stage {
					return nil, ErrBoundary
				}
				selected = r.Client
			}
		}
		if selected == nil {
			return nil, ErrBoundary
		}
		return selected, nil
	}
}
