// SPDX-License-Identifier: Apache-2.0

package main

import "github.com/fulminate-io/knowledge-contrib/common/collectorclient"

// describe.go — WHAT THIS COLLECTOR DECLARES ABOUT ITSELF, sent as its graph's
// registration settings.
//
// THE BEHAVIOR IS THE ONE THE WORKED ENTRY ALREADY CARRIED, read from the same
// place: a log graph registered with embedding off has no vectors, so this
// collector suggests it on and names the field whose text is worth indexing.

// Describe declares this collector: its suggested behavior, its vocabulary and
// the foreign-graph context it resolves its labels against.
func (c *Collector) Describe() collectorclient.Declaration {
	return collectorclient.Declaration{
		Behavior: collectorclient.BehaviorDeclaration{
			Embeddable: new(true),
			Syncable:   new(true),
			// A chunk's content is its entry block.
			Bm25Fields: []string{"content"},
		},
		NodeTypes: []string{nodeLogTemplate, nodeLogStream, nodeLogChunk, nodeLogLabel, nodeProxy},
		EdgeTypes: []string{edgeHasLabel, edgeBelongsTo, edgeContains, edgeEmittedBy, edgeCorrelatesWith},
		Context:   declaredForeignContext(),
	}
}
