package definition_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/content/adapters/definition"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	"dreamecho.local/core/platform/wire"
)

func playtestProtocolGolden(t *testing.T, name string) json.RawMessage {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "contracts/examples/accepted", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestPlaytestProtocolGoldenRevisionMetadataUsesRealETag(t *testing.T) {
	var input struct{ ContentRevision domain.RevisionMetadata }
	if err := json.Unmarshal(playtestProtocolGolden(t, "PrivatePlaytestContentVersionInput"), &input); err != nil {
		t.Fatal(err)
	}
	if input.ContentRevision.Validate() != nil {
		t.Fatal("canonical playtest golden has a pattern-valid but mathematically false source revision ETag")
	}
}

func playtestCodec(t *testing.T) ports.PlaytestGrantCodec {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	v, err := wire.NewValidator(raw)
	if err != nil {
		t.Fatal(err)
	}
	codec, ok := any(definition.NewDecoder(v)).(ports.PlaytestGrantCodec)
	if !ok {
		t.Fatal("Content decoder does not implement the pure playtest grant protocol")
	}
	return codec
}

func playtestValueFixture(t *testing.T) (domain.PlaytestContentOwner, domain.PlaytestViewerBinding, domain.PlaytestGrantMetadata, domain.PlaytestProjection, map[string]string) {
	t.Helper()
	var owner domain.PlaytestContentOwner
	var metadata domain.PlaytestGrantMetadata
	if err := json.Unmarshal(playtestProtocolGolden(t, "PrivatePlaytestContentOwner"), &owner); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(playtestProtocolGolden(t, "PrivatePlaytestGrantMetadata"), &metadata); err != nil {
		t.Fatal(err)
	}
	var binding struct {
		Pairing                                                                                                      domain.PlaytestPairingBinding
		IssuerControlRevision, ViewerControlRevision, IssuerSessionEpoch, ViewerSessionEpoch                         uint64
		IssuerAuthorizationVersion, ViewerAuthorizationVersion, IssuerAuthorityGeneration, ViewerAuthorityGeneration uint64
	}
	if err := json.Unmarshal(playtestProtocolGolden(t, "PrivatePlaytestViewerBindingHashInput"), &binding); err != nil {
		t.Fatal(err)
	}
	viewer := domain.PlaytestViewerBinding{Pairing: binding.Pairing,
		Issuer: domain.PlaytestParticipantWitness{ControlRevision: binding.IssuerControlRevision, SessionEpoch: binding.IssuerSessionEpoch, AuthorizationVersion: binding.IssuerAuthorizationVersion, AuthorityGeneration: binding.IssuerAuthorityGeneration},
		Viewer: domain.PlaytestParticipantWitness{ControlRevision: binding.ViewerControlRevision, SessionEpoch: binding.ViewerSessionEpoch, AuthorizationVersion: binding.ViewerAuthorizationVersion, AuthorityGeneration: binding.ViewerAuthorityGeneration}}
	raw := playtestProtocolGolden(t, "PublicPlaytestProjection")
	var projection struct {
		Scene                     struct{ SceneID string }
		Characters                []struct{ CharacterID string }
		CompatibilityRequirements json.RawMessage
	}
	if err := json.Unmarshal(raw, &projection); err != nil {
		t.Fatal(err)
	}
	projectionHash, err := wire.CanonicalHash(raw)
	if err != nil {
		t.Fatal(err)
	}
	compiled := domain.PlaytestProjection{JSON: raw, ProjectionHash: projectionHash, SceneID: projection.Scene.SceneID, CompatibilityJSON: projection.CompatibilityRequirements}
	for _, actor := range projection.Characters {
		compiled.CharacterIDs = append(compiled.CharacterIDs, actor.CharacterID)
	}
	var corpus struct {
		Digests    map[string]string
		HashInputs map[string]struct{ ExpectedDigest string }
	}
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	corpusRaw, err := os.ReadFile(filepath.Join(root, "contracts/examples/policies/PrivatePlaytestContractGoldenCorpus.json"))
	if err != nil {
		t.Fatal(err)
	}
	if json.Unmarshal(corpusRaw, &corpus) != nil {
		t.Fatal("invalid golden corpus")
	}
	for name, row := range corpus.HashInputs {
		corpus.Digests[name] = row.ExpectedDigest
	}
	return owner, viewer, metadata, compiled, corpus.Digests
}

func TestPlaytestProtocolCreateAndRevokeMatchIndependentFingerprints(t *testing.T) {
	d := playtestCodec(t)
	_, _, m, _, gold := playtestValueFixture(t)
	raw := playtestProtocolGolden(t, "CreatePrivatePlaytestGrantRequest")
	create, err := d.DecodePlaytestGrantCreate(m.Version.ContentRevision.PackageID, raw)
	if err != nil || create.RequestFingerprint != gold["grantCreateFingerprint"] || create.OperationType != domain.PlaytestGrantCreate || create.RequestedRevision != m.Version.ContentRevision.Revision || create.ContentHash != m.Version.ContentRevision.ContentHash {
		t.Fatal("create did not preserve exact canonical identity", err)
	}
	revoke, err := d.DecodePlaytestGrantRevoke(m.GrantID, gold["grantEntityTag1"], playtestProtocolGolden(t, "RevokePrivatePlaytestGrantRequest"))
	if err != nil || revoke.RequestFingerprint != gold["grantRevokeFingerprint"] || revoke.OperationType != domain.PlaytestGrantRevoke || revoke.IfMatch != gold["grantEntityTag1"] {
		t.Fatal("revoke fingerprint omitted exact target/tag/body", err)
	}
	changed := strings.Replace(m.GrantID, "00000000000000000000000012", "00000000000000000000000013", 1)
	other, err := d.DecodePlaytestGrantRevoke(changed, gold["grantEntityTag1"], revoke.RequestJSON())
	if err != nil || other.RequestFingerprint == revoke.RequestFingerprint {
		t.Fatal("target not bound", err)
	}
	other, err = d.DecodePlaytestGrantRevoke(m.GrantID, gold["grantEntityTag2"], revoke.RequestJSON())
	if err != nil || other.RequestFingerprint == revoke.RequestFingerprint {
		t.Fatal("original If-Match not bound", err)
	}
	for i := range raw {
		raw[i] = 'x'
	}
	copyBytes := create.RequestJSON()
	copyBytes[0] = 'x'
	if create.RequestJSON()[0] != '{' || create.RequestFingerprint != gold["grantCreateFingerprint"] {
		t.Fatal("decoded original retained caller byte aliases")
	}
}

func TestPlaytestProtocolRejectsMalformedBodiesAndMissingStrongTag(t *testing.T) {
	d := playtestCodec(t)
	_, _, m, _, gold := playtestValueFixture(t)
	valid := playtestProtocolGolden(t, "CreatePrivatePlaytestGrantRequest")
	bad := [][]byte{nil, []byte(`{"revision":2,"revision":2,"contentHash":"` + m.Version.ContentRevision.ContentHash + `","viewer":"paired_development_player","validForSeconds":600}`),
		[]byte(`{"revision":2,"contentHash":"` + m.Version.ContentRevision.ContentHash + `","viewer":"paired_development_player","validForSeconds":600,"prompt":"\ud800"}`),
		bytes.Replace(valid, []byte(`600`), []byte(`601`), 1),
		bytes.Replace(valid, []byte(`"revision": 2`), []byte(`"revision": 9007199254740992`), 1),
		bytes.Repeat([]byte(" "), 16385), append([]byte{0xff}, valid...),
		[]byte(`{"revision":9007199254740991.1,"contentHash":"` + m.Version.ContentRevision.ContentHash + `","viewer":"paired_development_player","validForSeconds":600}`),
		[]byte(`{"revision":2,"contentHash":"` + m.Version.ContentRevision.ContentHash + `","viewer":"paired_development_player","validForSeconds":600.00000000000001}`),
		[]byte(`{"kind":"dreamecho.private_playtest.grant.create.v1","revision":2,"contentHash":"` + m.Version.ContentRevision.ContentHash + `","viewer":"paired_development_player","validForSeconds":600}`)}
	for i, raw := range bad {
		got, err := d.DecodePlaytestGrantCreate(m.Version.ContentRevision.PackageID, raw)
		if err == nil || got != (domain.DecodedPlaytestGrant{}) {
			t.Fatalf("invalid create %d leaked partial output or was accepted", i)
		}
	}
	if _, err := d.DecodePlaytestGrantCreate(m.GrantID, valid); err == nil {
		t.Fatal("grant ID borrowed as package target")
	}
	revoke := playtestProtocolGolden(t, "RevokePrivatePlaytestGrantRequest")
	if _, err := d.DecodePlaytestGrantRevoke(m.GrantID, "", revoke); !errors.Is(err, domain.ErrPreconditionRequired) {
		t.Fatal("missing tag lost 428 classification", err)
	}
	for _, tag := range []string{"*", "W/" + gold["grantEntityTag1"], gold["grantEntityTag1"] + "," + gold["grantEntityTag1"], " " + gold["grantEntityTag1"], `"de-playtest-` + strings.Repeat("x", 43) + `"`} {
		if _, err := d.DecodePlaytestGrantRevoke(m.GrantID, tag, revoke); !errors.Is(err, domain.ErrInvalid) {
			t.Fatal("malformed or noncanonical tag accepted", err)
		}
	}
	for _, raw := range [][]byte{[]byte(`{"reason":"owner_requested","reason":"owner_requested"}`), []byte(`{"reason":"\ud800"}`), []byte(`{"reason":"owner_requested","authorized":true}`)} {
		if got, err := d.DecodePlaytestGrantRevoke(m.GrantID, gold["grantEntityTag1"], raw); err == nil || got != (domain.DecodedPlaytestGrant{}) {
			t.Fatal("ambiguous revoke admitted")
		}
	}
}

func TestPlaytestProtocolSealsVersionViewerAndGrantFromRealInputMath(t *testing.T) {
	d := playtestCodec(t)
	owner, viewer, m, p, gold := playtestValueFixture(t)
	v, err := d.SealPlaytestVersion(owner, m.Version.WorldVersionID, m.Version.ContentRevision, p)
	if err != nil || v != m.Version {
		t.Fatal("version/cast/capability mathematics drifted from independent corpus", err)
	}
	h, err := d.HashPlaytestViewerBinding(viewer)
	if err != nil || h != m.ViewerBindingHash || h != gold["PrivatePlaytestViewerBindingHashInput"] {
		t.Fatal("pair/witness identity hash drift", err)
	}
	for rev, want := range map[uint64]string{1: gold["grantEntityTag1"], 2: gold["grantEntityTag2"]} {
		tag, err := d.PlaytestGrantETag(owner, viewer, m, rev)
		if err != nil || tag != want {
			t.Fatal("grant tag did not seal the exact immutable metadata", err)
		}
	}
}

func TestPlaytestProtocolRejectsFalseCandidateVersionOrWitnessMath(t *testing.T) {
	d := playtestCodec(t)
	owner, viewer, m, p, _ := playtestValueFixture(t)
	for _, mutate := range []func(*domain.PlaytestProjection){
		func(x *domain.PlaytestProjection) { x.ProjectionHash = "sha256:" + strings.Repeat("0", 64) },
		func(x *domain.PlaytestProjection) { x.SceneID = "de_scene_" + strings.Repeat("0", 26) },
		func(x *domain.PlaytestProjection) { x.CharacterIDs = []string{x.CharacterIDs[1], x.CharacterIDs[0]} },
		func(x *domain.PlaytestProjection) { x.CompatibilityJSON = []byte(`{}`) },
		func(x *domain.PlaytestProjection) {
			x.JSON = bytes.Replace(x.JSON, []byte(`"schemaVersion"`), []byte(`"schemaVersion":"1","schemaVersion"`), 1)
		},
	} {
		changed := p
		mutate(&changed)
		if got, err := d.SealPlaytestVersion(owner, m.Version.WorldVersionID, m.Version.ContentRevision, changed); err == nil || got != (domain.PlaytestVersionMetadata{}) {
			t.Fatal("forged projection descriptor admitted or partial output escaped")
		}
	}
	for _, mutate := range []func(*domain.PlaytestViewerBinding){
		func(x *domain.PlaytestViewerBinding) { x.Issuer.ControlRevision = 0 },
		func(x *domain.PlaytestViewerBinding) { x.Viewer.SessionEpoch = 9007199254740992 },
		func(x *domain.PlaytestViewerBinding) { x.Viewer.AuthorizationVersion = 0 },
		func(x *domain.PlaytestViewerBinding) { x.Pairing.ViewerPrincipalID = x.Pairing.IssuerPrincipalID },
		func(x *domain.PlaytestViewerBinding) { x.Pairing.CoreLogin = "dreamecho_core;set role owner" },
		func(x *domain.PlaytestViewerBinding) { x.Pairing.IssuerMembershipID = x.Pairing.ViewerPrincipalID },
	} {
		changed := viewer
		mutate(&changed)
		if hash, err := d.HashPlaytestViewerBinding(changed); err == nil || hash != "" {
			t.Fatal("invalid witness admitted")
		}
	}
	for _, mutate := range []func(*domain.PlaytestGrantMetadata){
		func(x *domain.PlaytestGrantMetadata) { x.Version.ContentVersion = "sha256:" + strings.Repeat("0", 64) },
		func(x *domain.PlaytestGrantMetadata) { x.ViewerBindingHash = "sha256:" + strings.Repeat("0", 64) },
		func(x *domain.PlaytestGrantMetadata) { x.ExpiresAt = x.ExpiresAt.Add(1) },
		func(x *domain.PlaytestGrantMetadata) { x.Limits.MaxActors = 3 },
	} {
		changed := m
		mutate(&changed)
		if tag, err := d.PlaytestGrantETag(owner, viewer, changed, 1); err == nil || tag != "" {
			t.Fatal("false metadata sealed")
		}
	}
	foreign := owner
	foreign.PrincipalID = viewer.Pairing.ViewerPrincipalID
	if tag, err := d.PlaytestGrantETag(foreign, viewer, m, 1); err == nil || tag != "" {
		t.Fatal("foreign owner sealed metadata")
	}
}

func TestPlaytestProtocolCanonicalizationControlChangesAndPastMetadata(t *testing.T) {
	d := playtestCodec(t)
	owner, viewer, m, _, _ := playtestValueFixture(t)
	raw := playtestProtocolGolden(t, "CreatePrivatePlaytestGrantRequest")
	var request map[string]any
	if json.Unmarshal(raw, &request) != nil {
		t.Fatal("invalid fixture")
	}
	first, err := d.DecodePlaytestGrantCreate(m.Version.ContentRevision.PackageID, raw)
	if err != nil {
		t.Fatal(err)
	}
	compact, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	second, err := d.DecodePlaytestGrantCreate(first.TargetID, compact)
	if err != nil || second.CanonicalRequest != first.CanonicalRequest || second.RequestFingerprint != first.RequestFingerprint {
		t.Fatal("equivalent whitespace/order changed canonical identity", err)
	}
	request["revision"] = 3
	changedRaw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := d.DecodePlaytestGrantCreate(first.TargetID, changedRaw)
	if err != nil || changed.RequestFingerprint == first.RequestFingerprint || changed.RequestedRevision != 3 {
		t.Fatal("complete original body not bound", err)
	}
	maximum := map[string]any{"revision": domain.MaxRevision, "contentHash": m.Version.ContentRevision.ContentHash, "viewer": "paired_development_player", "validForSeconds": 600}
	maximumRaw, err := json.Marshal(maximum)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.DecodePlaytestGrantCreate(first.TargetID, maximumRaw); err != nil {
		t.Fatal("safe counter maximum rejected", err)
	}
	before, err := d.HashPlaytestViewerBinding(viewer)
	if err != nil {
		t.Fatal(err)
	}
	viewer.Viewer.ControlRevision++
	after, err := d.HashPlaytestViewerBinding(viewer)
	if err != nil || after == before {
		t.Fatal("membership regrant witness change was omitted", err)
	}
	if tag, err := d.PlaytestGrantETag(owner, viewer, m, 1); err == nil || tag != "" {
		t.Fatal("new witness could seal old frozen grant")
	}
	m.ViewerBindingHash = after
	m.CreatedAt = time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	m.ExpiresAt = m.CreatedAt.Add(600 * time.Second)
	if _, err := d.PlaytestGrantETag(owner, viewer, m, 2); err != nil {
		t.Fatal("mathematical original receipt seal must not require a live grant", err)
	}
	var absent *definition.Decoder
	if got, err := absent.DecodePlaytestGrantCreate(first.TargetID, compact); err == nil || got != (domain.DecodedPlaytestGrant{}) {
		t.Fatal("nil decoder should fail closed")
	}
	if hash, err := absent.HashPlaytestViewerBinding(viewer); err == nil || hash != "" {
		t.Fatal("nil hash validator should fail closed")
	}
}
