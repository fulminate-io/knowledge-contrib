// SPDX-License-Identifier: Apache-2.0

package walk

import (
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/ghgraph"
)

// describe.go — WHAT THIS COLLECTOR DECLARES ABOUT ITSELF, sent as its graph's
// registration settings. The vocabulary is read from ghgraph's declared node and
// edge types.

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
		// THE ONE CONTRACT NODE TYPE THIS WALK STAMPS ON EVERY NODE, which is
		// what `node_types` means: the set the server checks an INGESTED node's
		// type field against, not the set of things this collector knows about.
		//
		// IT IS NOT ghgraph.ResourceTypes(). That is the resource-KIND floor —
		// the value of the `resource_type` METADATA key — and declaring it here
		// published a vocabulary no node ever carries, so the server's
		// undeclared-type gate refused the first chunk of every collect by name
		// and this collector produced no graph at all. The kinds have no field
		// in this declaration and are not lost by their absence from it: they
		// are on every node, in metadata, where a consumer already queries them.
		NodeTypes: []string{ghgraph.NodeType},
		EdgeTypes: ghgraph.EdgeTypes(),
	}
}
