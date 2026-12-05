// SPDX-License-Identifier: Apache-2.0

package awswalk

import "github.com/fulminate-io/knowledge-contrib/common/collectorclient"

// describe.go — WHAT THIS COLLECTOR DECLARES ABOUT ITSELF, sent as its graph's
// registration settings.
//
// EVERY VALUE IS READ FROM THIS MODULE'S OWN SYMBOLS rather than retyped. The
// node type is the one constant this collector emits and the edge types are the
// parity floor the coverage suite already asserts against. A declaration typed
// out beside those values would be a second copy that drifts.

// Describe declares this collector: its suggested behavior and its vocabulary.
//
// THE EMBED AXIS IS A SUGGESTION. A cloud-resource graph is worth embedding — a
// resource's own configuration is what an operator searches for — but what is
// paid for is the operator's decision: the program's --help prints the
// suggestion, and the graph is registered embeddable only with --embeddable.
//
// NO FIELD LISTS ARE DECLARED, and that is this collector's own position rather
// than an omission: its nodes carry the resource's configuration in content and
// its name in symbol_name, and the client's default composition already reads
// both. A list here would narrow that for every operator who runs it.
func (c *Collector) Describe() collectorclient.Declaration {
	return collectorclient.Declaration{
		Behavior: collectorclient.BehaviorDeclaration{
			Embeddable: new(true),
			Syncable:   new(true),
		},
		NodeTypes: []string{NodeTypeCloudResource},
		EdgeTypes: append([]string(nil), AllEdgeTypes...),
	}
}
