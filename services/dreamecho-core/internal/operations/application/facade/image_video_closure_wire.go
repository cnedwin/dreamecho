package facade

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

type visualClosureNode struct {
	Depth   *uint64  `json:"depth"`
	Erased  *bool    `json:"erased"`
	Parents []string `json:"parents"`
}
type visualClosureEntry struct {
	SourceKey string   `json:"sourceKey"`
	Depth     uint64   `json:"depth"`
	Erased    bool     `json:"erased"`
	Parents   []string `json:"parents"`
}
type visualClosureEnvelope struct {
	Entries []visualClosureEntry `json:"entries"`
}

func visualClosureKey(kind, id, draft string, revision uint64, hash string) string {
	return fmt.Sprintf("%s|%s|%s|%d|%s", kind, id, draft, revision, strings.TrimPrefix(hash, "sha256:"))
}
func visualClosureKeyKind(key string) (string, bool) {
	f := strings.Split(key, "|")
	if len(f) != 5 || !authorContextHash.MatchString("sha256:"+f[4]) {
		return "", false
	}
	n, e := strconv.ParseUint(f[3], 10, 64)
	if e != nil || n < 1 || n > 9007199254740991 || strconv.FormatUint(n, 10) != f[3] {
		return "", false
	}
	switch f[0] {
	case "generation_source":
		return f[0], domain.ValidPerformancePolicyID(f[1], "gensource") && f[2] == ""
	case "character_revision":
		return f[0], domain.ValidPerformancePolicyID(f[1], "characterasset") && f[2] == ""
	case "world_draft_revision":
		return f[0], domain.ValidPerformancePolicyID(f[1], "package") && domain.ValidPerformancePolicyID(f[2], "draft")
	case "world_delivery":
		return f[0], domain.ValidPerformancePolicyID(f[1], "source") && domain.ValidPerformancePolicyID(f[2], "branch")
	}
	return "", false
}

// Content's canonical map remains the DAG-hash preimage. Only the wire shape
// changes; sorted entries carry every original node and ordered parent edge.
func visualClosureEntries(raw []byte, root string) (visualClosureEnvelope, error) {
	var out visualClosureEnvelope
	bad := domain.ErrImageVideoInvalid
	if len(raw) < 2 || len(raw) > 262144 {
		return out, bad
	}
	c, e := canonical(raw)
	if e != nil || !bytes.Equal(c, raw) {
		return out, bad
	}
	var nodes map[string]visualClosureNode
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&nodes) != nil || len(nodes) < 1 || len(nodes) > 1024 {
		return out, bad
	}
	keys := make([]string, 0, len(nodes))
	edges := 0
	for key, node := range nodes {
		kind, valid := visualClosureKeyKind(key)
		if !valid || node.Depth == nil || *node.Depth > 64 || node.Erased == nil || node.Parents == nil {
			return out, bad
		}
		limit := 17
		switch kind {
		case "character_revision":
			limit = 64
		case "world_draft_revision":
			limit = 128
		case "world_delivery":
			limit = 0
		}
		if len(node.Parents) > limit {
			return out, bad
		}
		edges += len(node.Parents)
		if edges > 65536 {
			return out, bad
		}
		seen := map[string]bool{}
		for _, p := range node.Parents {
			pk, valid := visualClosureKeyKind(p)
			if !valid || seen[p] || kind == "character_revision" && pk != "generation_source" || kind == "world_draft_revision" && pk != "generation_source" && pk != "character_revision" {
				return out, bad
			}
			if _, ok := nodes[p]; !ok {
				return out, bad
			}
			seen[p] = true
		}
		keys = append(keys, key)
	}
	colors := map[string]uint8{}
	heights := map[string]uint64{}
	var visit func(string, uint64) (uint64, error)
	visit = func(key string, path uint64) (uint64, error) {
		if path > 64 || colors[key] == 1 {
			return 0, bad
		}
		if colors[key] == 2 {
			return heights[key], nil
		}
		n, ok := nodes[key]
		if !ok {
			return 0, bad
		}
		colors[key] = 1
		var height uint64
		for _, p := range n.Parents {
			h, e := visit(p, path+1)
			if e != nil {
				return 0, e
			}
			if h+1 > height {
				height = h + 1
			}
			if *nodes[p].Erased && !*n.Erased {
				return 0, bad
			}
		}
		if height != *n.Depth || height > 64 {
			return 0, bad
		}
		colors[key] = 2
		heights[key] = height
		return height, nil
	}
	if _, e = visit(root, 0); e != nil || len(colors) != len(nodes) {
		return out, bad
	}
	sort.Strings(keys)
	out.Entries = make([]visualClosureEntry, 0, len(keys))
	for _, key := range keys {
		n := nodes[key]
		out.Entries = append(out.Entries, visualClosureEntry{key, *n.Depth, *n.Erased, append([]string{}, n.Parents...)})
	}
	return out, nil
}

func visualClosureWire(record content.GenerationSourceRecord) (json.RawMessage, error) {
	ref := record.Metadata.Reference
	root := visualClosureKey("generation_source", ref.SourceID, "", ref.SourceRevision, ref.ContentHash)
	out, e := visualClosureEntries(record.CanonicalClosureJSON, root)
	if e != nil {
		return nil, domain.ErrImageVideoInvalid
	}
	dagHash, e := imageVideoJSONHash(record.CanonicalClosureJSON)
	if e != nil {
		return nil, e
	}
	if dagHash != record.DAGHash {
		return nil, domain.ErrImageVideoInvalid
	}
	var rootNode visualClosureEntry
	for _, n := range out.Entries {
		if n.SourceKey == root {
			rootNode = n
			break
		}
	}
	if rootNode.Erased != (record.ResolvedState == content.GenerationErased) || record.ResolvedState != content.GenerationAvailable && record.ResolvedState != content.GenerationErased || record.Metadata.BodyState == content.GenerationErased && !rootNode.Erased {
		return nil, domain.ErrImageVideoInvalid
	}
	if record.Dependencies != nil {
		if len(rootNode.Parents) != len(record.Dependencies) {
			return nil, domain.ErrImageVideoInvalid
		}
		for i, p := range record.Dependencies {
			var key string
			switch p.Kind {
			case "generation_source":
				if p.Source == nil {
					return nil, domain.ErrImageVideoInvalid
				}
				key = visualClosureKey(p.Kind, p.Source.SourceID, "", p.Source.SourceRevision, p.Source.ContentHash)
			case "character_revision":
				key = visualClosureKey(p.Kind, p.CharacterAssetID, "", p.Revision, p.ContentHash)
			case "world_draft_revision":
				key = visualClosureKey(p.Kind, p.PackageID, p.DraftID, p.Revision, p.ContentHash)
			case "world_delivery":
				var v struct {
					BranchID string `json:"branchId"`
					Source   struct {
						SourceID       string `json:"sourceId"`
						SourceRevision uint64 `json:"sourceRevision"`
						ContentHash    string `json:"contentHash"`
					} `json:"source"`
				}
				if json.Unmarshal(p.WorldSource, &v) != nil {
					return nil, domain.ErrImageVideoInvalid
				}
				key = visualClosureKey(p.Kind, v.Source.SourceID, v.BranchID, v.Source.SourceRevision, v.Source.ContentHash)
			default:
				return nil, domain.ErrImageVideoInvalid
			}
			if key != rootNode.Parents[i] {
				return nil, domain.ErrImageVideoInvalid
			}
		}
	}
	return canonical(mustPolicyJSON(out))
}
