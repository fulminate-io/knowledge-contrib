// SPDX-License-Identifier: Apache-2.0

package k8slogs

import (
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/k8s-logs/internal/logpipe"
)

// describe.go — WHAT THIS COLLECTOR DECLARES ABOUT ITSELF, sent as its graph's
// registration settings.
//
// IT IS THE ONE MODULE WITH A PER-NODE-TYPE OVERRIDE, and the override is the
// reason the cascade has that level at all: a log chunk carries encoded
// compressed bytes rather than text, so embedding it produces a vector of
// compression noise while the rest of the graph is worth embedding.

// The graph-wide indexed field lists this collector declares.
//
// `content` IS ABSENT FROM BOTH. A chunk node's Content is the base64 of its
// zstd frame, so naming content graph-wide would embed and index encoded
// compressed bytes for every chunk in the graph — the largest node type by far,
// and the one whose text is not text.
var (
	graphBM25Fields  = []string{"symbol_name", "description"}
	graphEmbedFields = []string{"symbol_name", "description"}
)

// Describe declares this collector: its suggested behavior, its per-node-type
// override, its vocabulary and the foreign-graph context it correlates against.
func (c *Collector) Describe() collectorclient.Declaration {
	return collectorclient.Declaration{
		Behavior: collectorclient.BehaviorDeclaration{
			Embeddable:  new(true),
			Syncable:    new(true),
			Bm25Fields:  graphBM25Fields,
			EmbedFields: graphEmbedFields,
		},
		NodeTypeOverrides: map[string]collectorclient.NodeTypeOverrideDeclaration{
			logpipe.NodeLogChunk: {
				Embeddable: new(false),
				Bm25Fields: []string{"symbol_name"},
			},
		},
		NodeTypes: []string{
			logpipe.NodeLogTemplate, logpipe.NodeLogStream, logpipe.NodeLogChunk,
			logpipe.NodeLogLabel, logpipe.NodeProxy,
		},
		EdgeTypes: []string{
			logpipe.EdgeContains, logpipe.EdgeBelongsTo, logpipe.EdgeHasLabel,
			logpipe.EdgeEmittedBy, logpipe.EdgeCorrelatesWith,
		},
		Context: describedForeignContext(),
	}
}

// describedForeignContext is the context Describe sends as the registration's:
// for each cloud-provider family, every node of any type with its id, its type
// and the five metadata keys a log stream's labels are matched on, and the
// from_id and to_id of the edges between those nodes.
func describedForeignContext() collectorclient.ForeignContextDeclaration {
	out := collectorclient.ForeignContextDeclaration{}
	for _, family := range cloudProviderFamilies() {
		out[family] = collectorclient.ForeignFamilyDeclaration{
			// EVERY NODE OF THE FAMILY, whatever its type.
			AllNodeTypes: true,
			// `id` is what the edge read is pivoted on; `type` is the fallback the
			// correlation reads when a resource carries no resource_type key.
			NodeFields: []string{"id", "type"},
			MetadataKeys: []string{
				cloudMetaNamespace, cloudMetaCluster, cloudMetaResourceType,
				cloudMetaRegion, cloudMetaProvider,
			},
			// THE EDGES ARE WHAT CONFIRM A CORRELATION: a temporal co-occurrence
			// between two templates becomes an edge only when the resources behind
			// them have a declared dependency.
			EdgeFields: []string{"from_id", "to_id"},
		}
	}
	return out
}
