// SPDX-License-Identifier: Apache-2.0

package main

import "github.com/fulminate-io/knowledge-contrib/common/collectorclient"

// describe.go — WHAT THIS COLLECTOR DECLARES ABOUT ITSELF, sent as its graph's
// registration settings.
//
// EVERY HALF IS READ FROM THE SYMBOL THAT ALREADY HELD IT: the behavior from
// declaredBehavior, the edge vocabulary from EmittedEdgeTypes plus the two
// linkage types, and the foreign context from declaredForeignContext.
//
// THE LINKAGE EDGE TYPES ARE IN THE VOCABULARY EVEN THOUGH THEY ARE COUNTED
// SEPARATELY ELSEWHERE. EmittedEdgeTypes excludes them because they travel to
// another graph through the target-graph and source-graph fields; but the
// service's refusal reads every edge a collection carries, and a cross-graph
// edge is carried like any other. A vocabulary without them would refuse this
// collector's own output.

// Describe declares this collector: its suggested behavior, its vocabulary and
// the foreign-graph context it needs.
func (c *k8sCollector) Describe() collectorclient.Declaration {
	declared := declaredBehavior()
	return collectorclient.Declaration{
		Behavior: collectorclient.BehaviorDeclaration{
			Embeddable:  &declared.Embeddable,
			Syncable:    &declared.Syncable,
			Bm25Fields:  declared.BM25Fields,
			EmbedFields: declared.EmbedFields,
		},
		NodeTypes: []string{nodeTypeCloudResource, nodeTypeProxy},
		EdgeTypes: append(EmittedEdgeTypes(), linkageEdgeTypes()...),
		Context:   declaredForeignContext(),
	}
}
