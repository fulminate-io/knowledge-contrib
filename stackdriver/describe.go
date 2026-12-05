// SPDX-License-Identifier: Apache-2.0

package main

import "github.com/fulminate-io/knowledge-contrib/common/collectorclient"

// describe.go — WHAT THIS COLLECTOR DECLARES ABOUT ITSELF, sent as its graph's
// registration settings.

// Describe declares this collector: its suggested behavior, its vocabulary and
// the foreign-graph context it resolves its labels against.
func (c *Collector) Describe() collectorclient.Declaration {
	return collectorclient.Declaration{
		Behavior: collectorclient.BehaviorDeclaration{
			Embeddable: new(true),
			Syncable:   new(true),
		},
		NodeTypes: []string{
			nodeTypeLogTemplate, nodeTypeLogStream, nodeTypeLogChunk, nodeTypeLogLabel, nodeTypeProxy,
		},
		EdgeTypes: []string{
			edgeTypeHasLabel, edgeTypeBelongsTo, edgeTypeContains, edgeTypeEmittedBy, edgeTypeCorrelatesWith,
		},
		Context: DeclaredForeignContext(),
	}
}
