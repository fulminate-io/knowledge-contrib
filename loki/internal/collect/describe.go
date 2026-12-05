// SPDX-License-Identifier: Apache-2.0

package collect

import (
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/loki/internal/logpipe"
)

// describe.go — WHAT THIS COLLECTOR DECLARES ABOUT ITSELF, sent as its graph's
// registration settings.
//
// THE VOCABULARY IS THE PIPELINE'S OWN, imported rather than restated: the
// module that emits a node type is the one that names it, and a second copy here
// would be a name that drifts the first time the pipeline gains a type.

// Describe declares this collector: its suggested behavior, its vocabulary and
// the foreign-graph context it resolves its labels against.
func (c *Collector) Describe() collectorclient.Declaration {
	return collectorclient.Declaration{
		Behavior: collectorclient.BehaviorDeclaration{
			Embeddable: new(true),
			Syncable:   new(true),
		},
		NodeTypes: []string{
			logpipe.NodeLogTemplate, logpipe.NodeLogStream, logpipe.NodeLogChunk,
			logpipe.NodeLogLabel, logpipe.NodeProxy,
		},
		EdgeTypes: []string{
			logpipe.EdgeHasLabel, logpipe.EdgeBelongsTo, logpipe.EdgeContains,
			logpipe.EdgeEmittedBy, logpipe.EdgeCorrelatesWith,
		},
		Context: DeclaredForeignContext(),
	}
}
