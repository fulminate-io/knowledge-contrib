// SPDX-License-Identifier: Apache-2.0

package azure

import "github.com/fulminate-io/knowledge-contrib/common/collectorclient"

// describe.go — WHAT THIS COLLECTOR DECLARES ABOUT ITSELF, sent as its graph's
// registration settings.

// Describe declares this collector: its suggested behavior and its vocabulary.
func (c *Collector) Describe() collectorclient.Declaration {
	return collectorclient.Declaration{
		Behavior: collectorclient.BehaviorDeclaration{
			Embeddable: new(true),
			Syncable:   new(true),
			// THE KEYWORD DOCUMENT IS THE THREE FIELDS THIS COLLECTOR FILLS. An
			// Azure resource's searchable text is its name, its one-line summary
			// and its ARM configuration body, and nothing else on the node is
			// worth matching a query against.
			Bm25Fields: []string{"summary", "symbol_name", "content"},
		},
		NodeTypes: []string{nodeTypeCloudResource},
		EdgeTypes: append([]string(nil), edgeTypes...),
	}
}
