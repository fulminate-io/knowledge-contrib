// SPDX-License-Identifier: Apache-2.0

package walk

import (
	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/bbgraph"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
)

// describe.go — WHAT THIS COLLECTOR DECLARES ABOUT ITSELF, sent as its graph's
// registration settings.
//
// THE VOCABULARY IS READ FROM THE SYMBOLS THAT ALREADY HOLD IT: bbgraph's
// declared node type and edge types.

// Describe declares this collector: its suggested behavior and its vocabulary.
//
// The content is a JSON document or a workflow definition, so the embed text is
// the summary and the name, and the keyword document is all three. Each node's
// summary is this collector's own, written by the walk.
func (c Collector) Describe() collectorclient.Declaration {
	return collectorclient.Declaration{
		Behavior: collectorclient.BehaviorDeclaration{
			Embeddable:  new(true),
			Syncable:    new(true),
			EmbedFields: []string{"summary", "symbol_name"},
			Bm25Fields:  []string{"symbol_name", "summary", "content"},
		},
		// THE ONE NODE TYPE THIS WALK STAMPS ON EVERY NODE, which is what
		// `node_types` means: the set the client checks an INGESTED node's type
		// field against, not the set of things this collector knows about.
		//
		// IT IS NOT bbgraph.ResourceTypes(). That is the resource-KIND floor —
		// the value of the `resource_type` METADATA key — and declaring it here
		// publishes a vocabulary no node carries, so the client's undeclared-type
		// gate refuses every collection by name. The kinds are on every node, in
		// metadata, where a consumer queries them.
		NodeTypes: []string{bbgraph.NodeType},
		EdgeTypes: bbgraph.EdgeTypes(),
	}
}
