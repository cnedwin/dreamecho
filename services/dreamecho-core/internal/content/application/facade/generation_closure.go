package facade

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"dreamecho.local/core/internal/content/domain"
)

type generationClosureNode struct {
	Depth   *uint64  `json:"depth"`
	Erased  *bool    `json:"erased"`
	Parents []string `json:"parents"`
}

func generationClosureKey(kind, id, draft string, revision uint64, hash string) string {
	return fmt.Sprintf("%s|%s|%s|%d|%s", kind, id, draft, revision, strings.TrimPrefix(hash, "sha256:"))
}
func generationClosureKind(key string) (string, bool) {
	fields := strings.Split(key, "|")
	if len(fields) != 5 || !domain.ValidHash("sha256:"+fields[4]) {
		return "", false
	}
	revision, e := strconv.ParseUint(fields[3], 10, 64)
	if e != nil || revision < 1 || revision > domain.MaxRevision || strconv.FormatUint(revision, 10) != fields[3] {
		return "", false
	}
	switch fields[0] {
	case "world_delivery":
		return fields[0],domain.TypedID(fields[1],"source")&&domain.TypedID(fields[2],"branch")
	case "generation_source":
		return fields[0], domain.TypedID(fields[1], "gensource") && fields[2] == ""
	case "character_revision":
		return fields[0], domain.TypedID(fields[1], "characterasset") && fields[2] == ""
	case "world_draft_revision":
		return fields[0], domain.TypedID(fields[1], "package") && domain.TypedID(fields[2], "draft")
	}
	return "", false
}
func generationCertificateHash(record GenerationSourceRecord) (string, error) {
	raw, e := generationCanonicalValue(map[string]any{"ownerScopeHash": record.Metadata.Reference.OwnerScopeHash, "reference": record.Metadata.Reference, "sourceEpoch": record.Metadata.SourceEpoch, "currentGovernanceEpoch": record.CurrentGovernanceEpoch, "dagHash": record.DAGHash, "resolvedState": record.ResolvedState})
	if e != nil {
		return "", e
	}
	return generationHash(raw), nil
}

// Validate the entire observed closure. Hashing a direct-parent list cannot
// substitute for the complete graph, including saved-world character parents.
func validateGenerationClosure(record GenerationSourceRecord) error {
	raw := record.CanonicalClosureJSON
	if len(raw) == 0 || len(raw) > domain.MaxGenerationClosureBytes || record.Metadata.Reference.Validate() != nil || record.CurrentGovernanceEpoch < record.Metadata.OwnerGovernanceEpoch || record.CurrentGovernanceEpoch < 1 || record.CurrentGovernanceEpoch > domain.MaxRevision || !domain.ValidHash(record.DAGHash) || !domain.ValidHash(record.CertificateHash) {
		return ErrGenerationSourceUnavailable
	}
	canonical, e := generationCanonical(raw)
	if e != nil || !bytes.Equal(canonical, raw) || generationHash(raw) != record.DAGHash {
		return ErrGenerationSourceUnavailable
	}
	var memo map[string]generationClosureNode
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&memo) != nil || len(memo) < 1 || len(memo) > domain.MaxGenerationNodes {
		return ErrGenerationSourceUnavailable
	}
	edges := 0
	for key, node := range memo {
		kind, valid := generationClosureKind(key)
		if !valid || node.Depth == nil || *node.Depth > domain.MaxGenerationDepth || node.Erased == nil || node.Parents == nil {
			return ErrGenerationSourceUnavailable
		}
		if kind == "generation_source" && len(node.Parents) > domain.MaxGenerationParents || kind == "character_revision" && len(node.Parents) > 64 || kind == "world_draft_revision" && len(node.Parents) > 128 || kind=="world_delivery" && len(node.Parents)!=0 {
			return ErrGenerationSourceUnavailable
		}
		edges += len(node.Parents)
		if edges > domain.MaxGenerationEdges {
			return ErrGenerationSourceUnavailable
		}
		seen := map[string]bool{}
		for _, parent := range node.Parents {
			parentKind, valid := generationClosureKind(parent)
			if !valid || seen[parent] || kind == "world_draft_revision" && parentKind != "character_revision" && parentKind != "generation_source" || kind == "character_revision" && parentKind != "generation_source" {
				return ErrGenerationSourceUnavailable
			}
			seen[parent] = true
		}
	}
	root := generationClosureKey("generation_source", record.Metadata.Reference.SourceID, "", record.Metadata.Reference.SourceRevision, record.Metadata.Reference.ContentHash)
	if record.Dependencies != nil {
		node, ok := memo[root]
		if !ok || len(node.Parents) != len(record.Dependencies) {
			return ErrGenerationSourceUnavailable
		}
		for index, dependency := range record.Dependencies {
			var key string
			switch dependency.Kind {
			case "world_delivery":
				var ok bool;key,ok=playerMediaDependencyKey(dependency.WorldSource);if !ok{return ErrGenerationSourceUnavailable}
			case "generation_source":
				if dependency.Source == nil {
					return ErrGenerationSourceUnavailable
				}
				key = generationClosureKey(dependency.Kind, dependency.Source.SourceID, "", dependency.Source.SourceRevision, dependency.Source.ContentHash)
			case "character_revision":
				key = generationClosureKey(dependency.Kind, dependency.CharacterAssetID, "", dependency.Revision, dependency.ContentHash)
			case "world_draft_revision":
				key = generationClosureKey(dependency.Kind, dependency.PackageID, dependency.DraftID, dependency.Revision, dependency.ContentHash)
			default:
				return ErrGenerationSourceUnavailable
			}
			if node.Parents[index] != key {
				return ErrGenerationSourceUnavailable
			}
		}
	}
	colors := map[string]uint8{}
	heights := map[string]uint64{}
	var visit func(string, uint64) (uint64, error)
	visit = func(key string, path uint64) (uint64, error) {
		if path > domain.MaxGenerationDepth || colors[key] == 1 {
			return 0, ErrGenerationSourceUnavailable
		}
		if colors[key] == 2 {
			return heights[key], nil
		}
		node, ok := memo[key]
		if !ok {
			return 0, ErrGenerationSourceUnavailable
		}
		colors[key] = 1
		var depth uint64
		for _, parent := range node.Parents {
			height, e := visit(parent, path+1)
			if e != nil {
				return 0, e
			}
			if height+1 > depth {
				depth = height + 1
			}
			if *memo[parent].Erased && !*node.Erased {
				return 0, ErrGenerationSourceUnavailable
			}
		}
		if depth > domain.MaxGenerationDepth || depth != *node.Depth {
			return 0, ErrGenerationSourceUnavailable
		}
		colors[key] = 2
		heights[key] = depth
		return depth, nil
	}
	if _, e = visit(root, 0); e != nil || len(colors) != len(memo) {
		return ErrGenerationSourceUnavailable
	}
	rootErased := *memo[root].Erased
	if record.ResolvedState != GenerationAvailable && record.ResolvedState != GenerationErased || rootErased != (record.ResolvedState == GenerationErased) || record.Metadata.BodyState == GenerationErased && !rootErased {
		return ErrGenerationSourceUnavailable
	}
	certificate, e := generationCertificateHash(record)
	if e != nil || certificate != record.CertificateHash {
		return ErrGenerationSourceUnavailable
	}
	return nil
}
