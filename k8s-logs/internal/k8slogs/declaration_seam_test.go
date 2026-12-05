// SPDX-License-Identifier: Apache-2.0

package k8slogs

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/k8s-logs/internal/logpipe"
)

// declaration_seam_test.go — THE DECLARE SIDE AND THE READ SIDE, DRIVEN AS ONE.
//
// WHY A SEAM TEST AND NOT TWO UNIT TESTS. The declaration names families and
// fields; CloudContextFrom reads a block back out. Either can be right while the
// pair is broken, and that is exactly what happened: a correct read side sat
// next to a declaration nothing carried, and every read-side test passed against
// a block that in production never arrived. What has to hold is that the block
// the REGISTRATION causes to be filled is a block THIS collector can consume.
//
// BOTH SIDES ARE REAL. The declaration is the context the shipped Describe
// sends as the registration's settings; the consumer is the shipped
// CloudContextFrom over the shipped collectorclient.ForeignContext type.
// Nothing is stubbed but the graph payload, which is the client's to supply and
// is not part of this seam.
//
// WHAT IT DELIBERATELY DOES NOT CLAIM. It does not prove the client fills the
// block correctly — that is the client's own contract, tested there. It proves
// the two ENDS agree: every family this collector declares is a family its read
// side takes, and the `code` family it does not declare is one the read side
// drops.

// filledFromDeclaration builds the block a client WOULD fill for this
// registration: one ForeignGraph per declared family, carrying one node shaped
// by that family's declared fields. It is derived from the declaration rather
// than hand-written, so a family added to the declaration is automatically
// driven here too.
func filledFromDeclaration(t *testing.T) collectorclient.ForeignContext {
	t.Helper()

	decls := (&Collector{}).Describe().Context
	require.NotEmpty(t, decls, "the registration must carry the declaration for this seam to have a left side")

	out := collectorclient.ForeignContext{}
	for family, d := range decls {
		graph := collectorclient.ForeignGraph{GraphName: family + "-prod"}
		// THE FIXTURE NODE CARRIES A DECLARED TYPE, not a type this test made up
		// from the family name: a fixture that answers with whatever was asked
		// for cannot tell a right declaration from a wrong one. A family selecting
		// every node type takes the type the aws, azure and k8s collectors emit; a
		// family declaring neither arrives with NO nodes.
		nodeTypes := d.NodeTypes
		if d.AllNodeTypes {
			nodeTypes = []string{"cloud-resource"}
		}
		for _, nodeType := range nodeTypes {
			node := collectorclient.ForeignNode{ID: family + ":resource/1", Type: nodeType, Metadata: map[string]string{}}
			// ONLY THE DECLARED METADATA KEYS ARRIVE, as the client's projection
			// leaves them.
			for key, value := range map[string]string{
				cloudMetaNamespace:    "dev",
				cloudMetaCluster:      "my-cluster",
				cloudMetaResourceType: family + ":compute",
				cloudMetaRegion:       "us-east-1",
				cloudMetaProvider:     family,
			} {
				if slices.Contains(d.MetadataKeys, key) {
					node.Metadata[key] = value
				}
			}
			graph.Nodes = append(graph.Nodes, node)
		}
		if len(d.EdgeFields) > 0 && len(graph.Nodes) > 0 {
			graph.Edges = []collectorclient.ForeignEdge{{FromID: family + ":resource/1", ToID: family + ":resource/2"}}
		}
		out[family] = []collectorclient.ForeignGraph{graph}
	}
	// AND THE ONE FAMILY THE DECLARATION DOES NOT NAME, supplied anyway. The
	// client fills `code` for every collector, so the read side meets it whether
	// this collector asked or not, and dropping it is a behavior worth pinning
	// rather than an accident.
	out[collectorclient.FamilyCode] = []collectorclient.ForeignGraph{{GraphName: "some-repo"}}
	return out
}

func TestSeam_TheDeclaredFamiliesAreExactlyWhatTheReadSideConsumes(t *testing.T) {
	block := filledFromDeclaration(t)
	got := CloudContextFrom(block)

	require.False(t, got.IsEmpty(),
		"the read side found nothing in a block filled from this collector's OWN declaration — the "+
			"two ends disagree, which is the whole failure this seam exists to catch")

	// THE READ SIDE FLATTENS the families into one slice deliberately (see
	// CloudContextFrom: this module matches on resource metadata and never on a
	// provider name), so the seam is checked by GRAPH NAME rather than by family
	// key — the flattening is the behavior, not an obstacle to it.
	byName := map[string]collectorclient.ForeignGraph{}
	for _, g := range got.Cloud {
		byName[g.GraphName] = g
	}

	for _, family := range cloudProviderFamilies() {
		g, ok := byName[family+"-prod"]
		require.Truef(t, ok, "the read side dropped the declared family %q", family)
		require.NotEmptyf(t, g.Nodes, "the %q graph arrived with no nodes", family)

		// THE FIELDS THE DECLARATION ASKED FOR ARE THE FIELDS THE READ USES. A
		// declaration that named different metadata keys than the matcher reads
		// would yield a block full of nodes that match nothing.
		n := g.Nodes[0]
		assert.NotEmptyf(t, n.ID, "the %q node carries the declared id", family)
		assert.NotEmptyf(t, n.Metadata[cloudMetaNamespace],
			"the %q node carries the declared namespace the resolver matches on", family)

		// AND THE EDGES, which are what CONFIRM a correlation.
		assert.NotEmptyf(t, g.Edges, "the %q graph carries the declared edges", family)
	}

	// THE NEGATIVE HALF, in the same run: `code` is supplied and deliberately not
	// consumed. Without it, a read side that returned the whole block unfiltered
	// would satisfy every row above.
	_, hasCode := byName["some-repo"]
	assert.False(t, hasCode,
		"the read side must drop the code family: it is supplied to every collector and this one "+
			"correlates against provider resources, not source")
}

// TestSeam_TheDeclarationDecidesWhetherTheCorrelationArmRunsAtAll is the arm
// collector.go gates on, and it is the one the shipped declaration silenced.
//
// build() takes the resolution arm only `if !cloud.IsEmpty()`, and assigns the
// correlation resolver only when Correlation returns non-nil. Each row is a block
// the client can send, every declared family present on the wire type:
//
//   - filled: the block a correct declaration produces carries nodes, so the arm
//     runs and the correlation resolver is live; without it the detector leaves
//     every candidate unconfirmed.
//   - empty-slices: the arm an operator meets first, with no provider collector
//     registered yet, so the client answers each declared family with an empty
//     slice. The observable is that NO CORRELATION IS CLAIMED: an empty block is
//     a legitimate answer, and the flattened view is empty rather than carrying
//     empty graphs.
//   - empty-graphs: what the shipped declaration's exact-string filter produced,
//     every family present with a named graph and no nodes, so IsEmpty is true
//     and the collect emits no proxies and no confirmed correlations.
//
// The wire type keeps every declared family present in every row, so "asked and
// got nothing" stays distinguishable from "never asked"; the collector's own view
// flattens that away, which is correct for a module that never reads a provider
// name.
func TestSeam_TheDeclarationDecidesWhetherTheCorrelationArmRunsAtAll(t *testing.T) {
	entries := []logpipe.Entry{{
		Timestamp: time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC),
		Message:   "request completed",
		Labels: map[string]string{
			cloudMetaNamespace: "dev", cloudMetaCluster: "my-cluster", "pod": "api-0",
		},
	}}
	streams, _ := logpipe.BuildStreams(entries, 0)

	emptySlices := collectorclient.ForeignContext{}
	emptyGraphs := collectorclient.ForeignContext{}
	for _, family := range cloudProviderFamilies() {
		emptySlices[family] = []collectorclient.ForeignGraph{}
		emptyGraphs[family] = []collectorclient.ForeignGraph{{GraphName: family + "-prod"}}
	}

	for _, tc := range []struct {
		name         string
		block        collectorclient.ForeignContext
		wantEmpty    bool
		wantNoGraphs bool
		wantResolver bool
	}{
		{name: "filled", block: filledFromDeclaration(t), wantEmpty: false, wantResolver: true},
		{name: "empty-slices", block: emptySlices, wantEmpty: true, wantNoGraphs: true, wantResolver: false},
		{name: "empty-graphs", block: emptyGraphs, wantEmpty: true, wantResolver: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.block.IsEmpty() {
				t.Error("the context block reads empty; it carries the declared families as present")
			}
			for _, family := range cloudProviderFamilies() {
				if !slices.Contains(tc.block.Families(), family) {
					t.Errorf("the declared family %q is absent from the wire type, so asked-and-got-nothing is no "+
						"longer distinguishable from never-asked", family)
				}
			}

			got := CloudContextFrom(tc.block)
			if got.IsEmpty() != tc.wantEmpty {
				t.Errorf("CloudContextFrom(%s).IsEmpty() = %v, want %v; a block filled from this collector's own "+
					"declaration that reads empty makes collector.go skip the resolution arm and lose every "+
					"correlation silently", tc.name, got.IsEmpty(), tc.wantEmpty)
			}
			if tc.wantNoGraphs && len(got.Cloud) != 0 {
				t.Errorf("the flattened view carries %d graphs; it is empty rather than carrying empty graphs", len(got.Cloud))
			}
			resolver := got.Correlation(streams)
			if tc.wantResolver && resolver == nil {
				t.Error("the correlation resolver is nil, so the detector leaves every candidate unconfirmed")
			}
			if !tc.wantResolver && resolver != nil {
				t.Errorf("a resolver %v exists, so collector.go's `if !cloud.IsEmpty()` gate is not what skips the arm", resolver)
			}
		})
	}
}
