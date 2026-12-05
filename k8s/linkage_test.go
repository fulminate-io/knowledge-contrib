// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
)

// linkage_test.go — LNK-b through LNK-f: the two cross-graph edge types, on
// the PREDICATE side. What leaves the walk is linkage_emission_test.go's
// subject; what this collector decides from its own nodes and the declared
// context is this file's.
//
// THE ROWS HERE WERE ONCE HALF-PENDING and are not any more, which is worth
// saying because the shape of the file still shows it. Two capabilities the
// contract lacked kept the emission half red-pending: a field on a contract edge
// that could name another graph family, and a declared foreign-graph context on
// the collect input. Both landed, in that order — the target-graph field first,
// which unblocked the shapes whose foreign endpoint is the TO, and then the
// source-graph field, which unblocked the Helm shape whose foreign endpoint is
// the FROM. Every row is a live assertion now; none is a placeholder.

// fullLinkageFixture builds nodes exercising all four shapes, and the declared
// foreign context they are matched against.
//
// THE CONTEXT IS BUILT IN THE CONTRACT'S OWN SHAPE, which is what the client
// fills and the walk receives. The code slice carries the Chart.yaml file nodes
// with their bodies; the azure slice carries an identity keyed by its client id.
func fullLinkageFixture() ([]collectorclient.Node, collectorclient.ForeignContext) {
	nodes := []collectorclient.Node{
		// THE WORKLOAD'S NAME DIFFERS FROM THE CHART IT IS LABELED FOR ON
		// PURPOSE. With both spelled "api" a predicate reading the node's own
		// name instead of the label gives the same answer, and the DEPLOYS row
		// cannot tell the two apart.
		workloadNode("prod/Deployment/api-server", map[string]string{
			"label/app.kubernetes.io/name": "api",
		}),
		namespacedNode("prod", "ServiceAccount", "irsa-sa", map[string]string{
			metaKeyIRSARoleARN: "arn:aws:iam::123456789012:role/api-role",
		}),
		namespacedNode("prod", "ServiceAccount", "gcp-sa", map[string]string{
			metaKeyGCPServiceAccount: "api@fulminate-services.iam.gserviceaccount.com",
		}),
		namespacedNode("prod", "ServiceAccount", "azure-sa", map[string]string{
			metaKeyAzureClientID: "11111111-2222-3333-4444-555555555555",
		}),
	}
	fc := collectorclient.ForeignContext{
		collectorclient.FamilyCode: []collectorclient.ForeignGraph{
			{
				GraphName: "infra",
				Nodes: []collectorclient.ForeignNode{{
					ID:       "charts/api/Chart.yaml",
					Type:     "file",
					FilePath: "charts/api/Chart.yaml",
					Content:  "apiVersion: v2\nname: api\nversion: 1.2.3\n",
				}},
			},
		},
		familyAzure: []collectorclient.ForeignGraph{{
			GraphName: "sub-abc",
			Nodes: []collectorclient.ForeignNode{{
				ID:       "/subscriptions/sub-abc/resourceGroups/rg/providers/identity/api-identity",
				Type:     "cloud-resource",
				Metadata: map[string]string{"client_id": "11111111-2222-3333-4444-555555555555"},
			}},
		}},
	}
	return nodes, fc
}

// foreignFamilyOf reports the family a computed edge's FOREIGN endpoint lives
// in, whichever of the two fields carries it. Three shapes put the k8s node on
// the near side and name the family in TargetGraph; DEPLOYS runs from the chart
// file node and names it in SourceGraph.
//
// IT DELIBERATELY CANNOT TELL THE TWO FIELDS APART: a row reading only this
// helper passes on an edge whose fields are swapped.
// TestLinkage_FourShapesReachTheResultThroughTheGraphFamilyFields compares
// SourceGraph and TargetGraph separately for every shape.
func foreignFamilyOf(e linkageEdge) string {
	if e.SourceGraph != "" {
		return e.SourceGraph
	}
	return e.TargetGraph
}

func hasLinkage(edges []linkageEdge, from, to, typ, family string) bool {
	for _, e := range edges {
		if e.FromID == from && e.ToID == to && e.Type == typ && foreignFamilyOf(e) == family {
			return true
		}
	}
	return false
}

func countLinkage(edges []linkageEdge, typ string) int {
	n := 0
	for _, e := range edges {
		if e.Type == typ {
			n++
		}
	}
	return n
}

// The second Helm label needs its version suffix stripped before it matches. A
// fixture using only the unversioned label never exercises the stripping.
func TestLinkage_Deploys_VersionedChartLabelIsStripped(t *testing.T) {
	_, fc := fullLinkageFixture()
	versioned := []collectorclient.Node{workloadNode("prod/Deployment/api-server", map[string]string{
		"label/helm.sh/chart": "api-1.2.3",
	})}
	edges := computeLinkageEdges(versioned, fc)
	assert.True(t, hasLinkage(edges, "charts/api/Chart.yaml", "prod/Deployment/api-server",
		edgeDeploys, graphFamilyCode),
		"helm.sh/chart carries <name>-<version> and matches only after the version is stripped")

	// CONTROL: a node carrying neither label matches nothing.
	assert.Zero(t, countLinkage(computeLinkageEdges(
		[]collectorclient.Node{workloadNode("prod/Deployment/plain", nil)}, fc), edgeDeploys))
}

func TestLinkage_StripChartVersion(t *testing.T) {
	cases := map[string]string{
		"api-1.2.3":            "api",
		"my-app-0.1.0":         "my-app",
		"api":                  "api",
		"cert-manager-v1.13.0": "cert-manager-v1.13.0", // a "v" prefix is not a digit
	}
	for in, want := range cases {
		assert.Equal(t, want, stripChartVersion(in), "input %q", in)
	}
}

// TestLinkage_WorkloadIdentityShapesUnderAFullAndAnEmptyBlock emits each
// ServiceAccount of the linkage fixture under three foreign-context blocks: the
// contract-shaped block the fixture builds, the block built from this
// collector's own declaration, and no block at all. IRSA and GCP compose their
// targets from the ServiceAccount's own metadata and emit the same edge under
// every block; Azure resolves a bare client id against the identities in the
// block, so it emits under both full blocks and nothing under the empty one. A
// ServiceAccount carrying no identity key emits nothing under any block.
func TestLinkage_WorkloadIdentityShapesUnderAFullAndAnEmptyBlock(t *testing.T) {
	nodes, fixtureBlock := fullLinkageFixture()
	nodes = append(nodes, namespacedNode("prod", "ServiceAccount", "plain", nil))
	blocks := []struct {
		name  string
		block collectorclient.ForeignContext
		full  bool
	}{
		{name: "fixture block", block: fixtureBlock, full: true},
		{name: "declared block", block: blockFromDeclaration(declaredForeignContext(), azureNodeTypeCloudResource,
			"11111111-2222-3333-4444-555555555555"), full: true},
		{name: "empty block", block: collectorclient.ForeignContext{}},
	}
	shapes := []struct {
		name, from, to, family string
		needsBlock             bool
	}{
		{name: "IRSA", from: "prod/ServiceAccount/irsa-sa", to: "arn:aws:iam::123456789012:role/api-role",
			family: familyAWS},
		{name: "GCP", from: "prod/ServiceAccount/gcp-sa",
			to:     "projects/fulminate-services/serviceAccounts/api@fulminate-services.iam.gserviceaccount.com",
			family: familyGCP},
		{name: "Azure", from: "prod/ServiceAccount/azure-sa",
			to:     "/subscriptions/sub-abc/resourceGroups/rg/providers/identity/api-identity",
			family: familyAzure, needsBlock: true},
		{name: "no identity key", from: "prod/ServiceAccount/plain"},
	}
	for _, b := range blocks {
		edges := buildLinkageEdges(nodes, b.block)
		for _, sh := range shapes {
			t.Run(b.name+"/"+sh.name, func(t *testing.T) {
				var got []collectorclient.Edge
				for _, e := range edges {
					if e.Type == edgeWorkloadIdentity && e.FromID == sh.from {
						got = append(got, e)
					}
				}
				if sh.family == "" || (sh.needsBlock && !b.full) {
					assert.Empty(t, got, "%s emits no WORKLOAD_IDENTITY edge under the %s", sh.name, b.name)
					return
				}
				require.Len(t, got, 1, "%s emits one WORKLOAD_IDENTITY edge under the %s", sh.name, b.name)
				assert.Equal(t, sh.to, got[0].ToID)
				assert.Equal(t, sh.family, got[0].TargetGraph, "the edge points at the %s family", sh.family)
				assert.Empty(t, got[0].SourceGraph)
			})
		}
	}
}

// LNK-f — THE NEGATIVE THAT KEEPS THE SET HONEST. It removes the PREDICATE
// rather than the block, so it works for all four shapes at once. Without it, a
// collector emitting WORKLOAD_IDENTITY unconditionally passes LNK-c, LNK-d and
// LNK-e together.
func TestLinkage_NoPredicateMeansNoEdges(t *testing.T) {
	nodes := []collectorclient.Node{
		// A ServiceAccount carrying NONE of the three identity keys.
		namespacedNode("prod", "ServiceAccount", "plain", nil),
		// A workload carrying neither Helm label.
		workloadNode("prod/Deployment/other", nil),
		// A node of ANOTHER KIND carrying an identity key. Nothing in this
		// collector writes these keys onto a non-ServiceAccount — the three
		// writes are in walkServiceAccounts and nowhere else, and every other
		// walker leaves them alone — so this is a shape only a future change
		// could produce, which is exactly why the kind gate is ASSERTED rather
		// than trusted. Without it the identity shapes would read an arbitrary
		// node's metadata and mint an edge from an object that assumes no
		// identity at all.
		namespacedNode("prod", "ConfigMap", "not-a-serviceaccount", map[string]string{
			metaKeyIRSARoleARN: "arn:aws:iam::123456789012:role/api-role"}),
	}
	_, fc := fullLinkageFixture()
	assert.Empty(t, computeLinkageEdges(nodes, fc),
		"no predicate fires, so no linkage edge of any type is produced")
}
