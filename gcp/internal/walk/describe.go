// SPDX-License-Identifier: Apache-2.0

package walk

import (
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpgraph"
)

// describe.go — WHAT THIS COLLECTOR DECLARES ABOUT ITSELF, sent as its graph's
// registration settings.
//
// THIS COLLECTOR'S NODE TYPE IS THE RESOURCE TYPE ITSELF, which makes its
// vocabulary the largest in the tree: one entry per resource kind rather than
// one constant. It is read from gcpgraph's checked-in floor, the same value the
// build path enforces against, so a resource kind this collector starts emitting
// is declared by the change that adds it rather than by a second edit here.

// Describe declares this collector: its suggested behavior and its vocabulary.
//
// The embed text is the summary and the name, because the content is a JSON
// document and embedding one spends the vector on its punctuation; the keyword
// document is all three, because a search for an address or a machine type
// finds it in the content and nowhere else. Each node's summary is this
// collector's own, written by the walk.
func (c Collector) Describe() collectorclient.Declaration {
	return collectorclient.Declaration{
		Behavior: collectorclient.BehaviorDeclaration{
			Embeddable:  new(true),
			Syncable:    new(true),
			EmbedFields: []string{"summary", "symbol_name"},
			Bm25Fields:  []string{"symbol_name", "summary", "content"},
		},
		NodeTypes: gcpgraph.ResourceTypes(),
		EdgeTypes: gcpgraph.EdgeTypes(),
	}
}
