// SPDX-License-Identifier: Apache-2.0

package gcpgraph_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpgraph"
)

// build_test.go — THE ONE PLACE a walk's intermediate resources become contract
// nodes, and the ORDERING that makes a re-collect comparable.

func TestBuildMapsAResourceOntoTheContractNode(t *testing.T) {
	nodes, edges, err := gcpgraph.Build(gcpgraph.Result{
		Resources: []gcpgraph.Resource{{
			ID:           "https://www.googleapis.com/compute/v1/projects/p/zones/z/instances/vm",
			Name:         "vm",
			ResourceType: gcpgraph.ResourceTypeInstance,
			Region:       "us-central1-a",
			Content:      []byte(`{"name":"vm"}`),
			Metadata:     map[string]string{"status": "RUNNING"},
		}},
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(nodes) != 1 || len(edges) != 0 {
		t.Fatalf("Build: got %d nodes and %d edges, want 1 and 0", len(nodes), len(edges))
	}
	n := nodes[0]
	if n.ID != "https://www.googleapis.com/compute/v1/projects/p/zones/z/instances/vm" {
		t.Errorf("node id: got %q", n.ID)
	}
	if n.Type != gcpgraph.ResourceTypeInstance {
		t.Errorf("node type: got %q, want the resource type %q", n.Type, gcpgraph.ResourceTypeInstance)
	}
	if n.SymbolName != "vm" {
		t.Errorf("node symbol_name: got %q, want vm", n.SymbolName)
	}
	if n.Content != `{"name":"vm"}` {
		t.Errorf("node content: got %q", n.Content)
	}
	if n.Source != "gcp" {
		t.Errorf("node source: got %q, want gcp", n.Source)
	}
	if n.Metadata["resource_type"] != gcpgraph.ResourceTypeInstance {
		t.Errorf("metadata resource_type: got %q", n.Metadata["resource_type"])
	}
	if n.Metadata["region"] != "us-central1-a" {
		t.Errorf("metadata region: got %q", n.Metadata["region"])
	}
	if n.Metadata["status"] != "RUNNING" {
		t.Errorf("converter metadata was dropped: %v", n.Metadata)
	}
	if !strings.Contains(n.Summary, "vm") || !strings.Contains(n.Summary, gcpgraph.ResourceTypeInstance) {
		t.Errorf("default summary should name the type and the resource: got %q", n.Summary)
	}
}

func TestBuildKeepsAnExplicitSummary(t *testing.T) {
	nodes, _, err := gcpgraph.Build(gcpgraph.Result{
		Resources: []gcpgraph.Resource{{
			ID: "projects/p/topics/t", ResourceType: gcpgraph.ResourceTypePubSubTopic,
			Name: "t", Summary: "a hand-written summary",
		}},
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if nodes[0].Summary != "a hand-written summary" {
		t.Errorf("explicit summary was overwritten: got %q", nodes[0].Summary)
	}
}

// TestBuildCarriesRelationEvidenceAndMethod holds one row per arm of the
// edge's evidence and method block: metadata serializes as the evidence and an
// unset method takes the default, a relation with no metadata gets neither, and
// an explicit method is kept, with metadata (where the default could replace
// it) and without.
func TestBuildCarriesRelationEvidenceAndMethod(t *testing.T) {
	for _, row := range []struct {
		name         string
		relation     gcpgraph.Relation
		wantEvidence string
		wantMethod   string
	}{{
		name: "metadata_takes_the_default_method",
		relation: gcpgraph.Relation{From: "a", To: "b", Type: gcpgraph.EdgeGrants,
			Metadata: map[string]string{"role_name": "roles/viewer"}},
		wantEvidence: `{"role_name":"roles/viewer"}`,
		wantMethod:   "gcp-collect",
	}, {
		name:     "no_metadata_leaves_both_empty",
		relation: gcpgraph.Relation{From: "a", To: "b", Type: gcpgraph.EdgeBoundTo},
	}, {
		name: "explicit_method_with_metadata_is_kept",
		relation: gcpgraph.Relation{From: "a", To: "b", Type: gcpgraph.EdgeTrusts,
			Method: "gcp-cross-project-trust", Metadata: map[string]string{"role_name": "roles/owner"}},
		wantEvidence: `{"role_name":"roles/owner"}`,
		wantMethod:   "gcp-cross-project-trust",
	}, {
		name: "explicit_method_without_metadata_is_kept",
		relation: gcpgraph.Relation{From: "a", To: "b", Type: gcpgraph.EdgeTrusts,
			Method: "gcp-cross-project-trust"},
		wantMethod: "gcp-cross-project-trust",
	}} {
		t.Run(row.name, func(t *testing.T) {
			_, edges, err := gcpgraph.Build(gcpgraph.Result{Relations: []gcpgraph.Relation{row.relation}})
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			if len(edges) != 1 {
				t.Fatalf("Build(one relation) = %d edges, want 1", len(edges))
			}
			if edges[0].Evidence != row.wantEvidence {
				t.Errorf("edge evidence: got %q, want %q", edges[0].Evidence, row.wantEvidence)
			}
			if edges[0].Method != row.wantMethod {
				t.Errorf("edge method: got %q, want %q", edges[0].Method, row.wantMethod)
			}
		})
	}
}

// TestBuildIsByteStableAcrossInputOrder is the CARRY-FORWARD SEAM's own row.
//
// The walk fans out over sub-collectors concurrently, so the order results are
// merged in is not stable between runs. A second collect of an unchanged project
// must produce the SAME output as the first, node for node and edge for edge, or
// the carry-forward diff sees a change where the source has none. Build is where
// that is guaranteed: it sorts.
func TestBuildIsByteStableAcrossInputOrder(t *testing.T) {
	forward := gcpgraph.Result{
		Resources: []gcpgraph.Resource{
			{ID: "z-id", ResourceType: gcpgraph.ResourceTypeDisk, Name: "z"},
			{ID: "a-id", ResourceType: gcpgraph.ResourceTypeInstance, Name: "a"},
			{ID: "m-id", ResourceType: gcpgraph.ResourceTypeNetwork, Name: "m"},
		},
		Relations: []gcpgraph.Relation{
			{From: "z-id", To: "m-id", Type: gcpgraph.EdgeUsesNetwork},
			{From: "a-id", To: "m-id", Type: gcpgraph.EdgeUsesNetwork},
			{From: "a-id", To: "m-id", Type: gcpgraph.EdgeBoundTo},
		},
	}
	reversed := gcpgraph.Result{
		Resources: []gcpgraph.Resource{forward.Resources[2], forward.Resources[0], forward.Resources[1]},
		Relations: []gcpgraph.Relation{forward.Relations[2], forward.Relations[1], forward.Relations[0]},
	}

	nodesA, edgesA, err := gcpgraph.Build(forward)
	if err != nil {
		t.Fatalf("Build(forward): %v", err)
	}
	nodesB, edgesB, err := gcpgraph.Build(reversed)
	if err != nil {
		t.Fatalf("Build(reversed): %v", err)
	}

	if len(nodesA) != len(nodesB) || len(edgesA) != len(edgesB) {
		t.Fatalf("sizes differ: %d/%d nodes, %d/%d edges",
			len(nodesA), len(nodesB), len(edgesA), len(edgesB))
	}
	for i := range nodesA {
		if nodesA[i].ID != nodesB[i].ID {
			t.Fatalf("node %d differs between input orders: %q vs %q", i, nodesA[i].ID, nodesB[i].ID)
		}
	}
	for i := range edgesA {
		if edgesA[i] != edgesB[i] {
			t.Fatalf("edge %d differs between input orders: %+v vs %+v", i, edgesA[i], edgesB[i])
		}
	}
	// The known positive: the sort really did reorder, so an implementation that
	// simply returned its input in place could not pass this test by accident.
	if nodesA[0].ID != "a-id" {
		t.Errorf("nodes are not sorted by id: first is %q, want a-id", nodesA[0].ID)
	}
}

// TestBuildDedupesNodesByIDWhateverTheArrivalOrder pins the proxy case: two
// enumerations may both emit the same id, one having READ the resource and one
// having only REFERENCED it, and the id is the identity. Each row builds its two
// resources in both orders: one node survives each time, and it is the same
// node, because the walk fans out concurrently and "first wins" would make two
// collects of an unchanged project differ.
//
// THE READ NODE WINS EVEN WHEN THE PLACEHOLDER IS BIGGER, and the
// larger-placeholder row is the only one that observes the first clause of the
// rule at all: in the first row the node that was read also carries more
// content, so deleting the read-beats-referenced clause leaves it green and
// clause 2 decides. A placeholder is emitted by whichever converter happened to
// reference the resource, and a future one that stamped its whole referencing
// context into the placeholder would make it the longer of the two while still
// being the node that was never read. Two placeholders reach the final tiebreak,
// the canonical rendering.
func TestBuildDedupesNodesByIDWhateverTheArrivalOrder(t *testing.T) {
	const channel = "projects/p/notificationChannels/1"
	read := gcpgraph.Resource{
		ID: channel, ResourceType: gcpgraph.ResourceTypeNotificationChannel,
		Name: "on call", Content: []byte(`{"name":"on call","fields":{"type":"email"}}`),
	}
	referenced := gcpgraph.Resource{
		ID: channel, ResourceType: gcpgraph.ResourceTypeNotificationChannel,
		Name:     "1",
		Metadata: map[string]string{"collected": "false", "collected_reason": "referenced by a policy"},
	}
	smallRead := gcpgraph.Resource{
		ID: channel, ResourceType: gcpgraph.ResourceTypeNotificationChannel,
		Name: "on call", Content: []byte(`{"name":"on call"}`),
	}
	fatPlaceholder := gcpgraph.Resource{
		ID: channel, ResourceType: gcpgraph.ResourceTypeNotificationChannel,
		Name: "1",
		// Deliberately LONGER than the read node's content.
		Content: []byte(`{"name":"1","fields":{"referenced_by":"projects/p/alertPolicies/1",` +
			`"reason":"named in a policy's notification list and not read directly"}}`),
		Metadata: map[string]string{"collected": "false", "collected_reason": "referenced by a policy"},
	}
	if len(fatPlaceholder.Content) <= len(smallRead.Content) {
		t.Fatal("the fixture no longer inverts the two clauses; clause 2 would decide it and " +
			"clause 1 would go unobserved again")
	}
	placeholder := func(reason string) gcpgraph.Resource {
		return gcpgraph.Resource{
			ID: "gcp:ar-remote:docker.io", ResourceType: gcpgraph.ResourceTypeARRemote,
			Name: "docker.io", Metadata: map[string]string{"collected": "false", "why": reason},
		}
	}

	for _, row := range []struct {
		name          string
		first, second gcpgraph.Resource
		// wantRead names the read node's SymbolName when one of the two was read.
		wantRead string
	}{
		{name: "read_beats_referenced", first: read, second: referenced, wantRead: "on call"},
		{name: "read_beats_a_larger_placeholder", first: smallRead, second: fatPlaceholder, wantRead: "on call"},
		{name: "two_placeholders", first: placeholder("a"), second: placeholder("b")},
	} {
		t.Run(row.name, func(t *testing.T) {
			var survivors []collectorclient.Node
			for _, resources := range [][]gcpgraph.Resource{{row.first, row.second}, {row.second, row.first}} {
				nodes, _, err := gcpgraph.Build(gcpgraph.Result{Resources: resources})
				if err != nil {
					t.Fatalf("Build: %v", err)
				}
				if len(nodes) != 1 {
					t.Fatalf("Build(one id) = %d nodes for one id, want 1", len(nodes))
				}
				survivors = append(survivors, nodes[0])
			}
			if diff := cmp.Diff(survivors[0], survivors[1]); diff != "" {
				t.Errorf("which node survives depends on arrival order (-first arrival order +reversed):\n%s", diff)
			}
			if row.wantRead == "" {
				return
			}
			for _, node := range survivors {
				if node.Metadata[gcpgraph.MetadataCollected] == "false" {
					t.Errorf("the placeholder won over the resource that was actually read; the rule " +
						"is deciding on size or arrival rather than on whether the resource was read")
				}
				if node.SymbolName != row.wantRead {
					t.Errorf("the surviving node is %q, want the one that was read", node.SymbolName)
				}
			}
		})
	}
}

// TestBuildRefusesBadInput is the bad-input arm: a node with no id or no type,
// or an edge with no endpoint or no type, is a defect in a converter, and the
// walk fails loudly naming it rather than emitting something no edge can join
// and no consumer can classify.
func TestBuildRefusesBadInput(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result gcpgraph.Result
		wantIn string
	}{
		{name: "resource_with_no_id", wantIn: "empty id",
			result: gcpgraph.Result{Resources: []gcpgraph.Resource{{ResourceType: gcpgraph.ResourceTypeDisk}}}},
		{name: "resource_with_no_type", wantIn: "empty resource type",
			result: gcpgraph.Result{Resources: []gcpgraph.Resource{{ID: "x"}}}},
		{name: "resource_type_outside_the_floor", wantIn: "not in the resource-type floor",
			result: gcpgraph.Result{Resources: []gcpgraph.Resource{{ID: "x", ResourceType: "gcp:invented:thing"}}}},
		{name: "relation_with_no_from", wantIn: "empty from_id",
			result: gcpgraph.Result{Relations: []gcpgraph.Relation{{To: "b", Type: gcpgraph.EdgeBoundTo}}}},
		{name: "relation_with_no_to", wantIn: "empty to_id",
			result: gcpgraph.Result{Relations: []gcpgraph.Relation{{From: "a", Type: gcpgraph.EdgeBoundTo}}}},
		{name: "relation_with_no_type", wantIn: "empty edge type",
			result: gcpgraph.Result{Relations: []gcpgraph.Relation{{From: "a", To: "b"}}}},
		{name: "relation_type_outside_the_floor", wantIn: "not in the edge-type floor",
			result: gcpgraph.Result{Relations: []gcpgraph.Relation{{From: "a", To: "b", Type: "INVENTED_EDGE"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := gcpgraph.Build(tc.result)
			if err == nil {
				t.Fatalf("Build accepted %+v", tc.result)
			}
			if !strings.Contains(err.Error(), tc.wantIn) {
				t.Errorf("error %q does not name the condition %q", err, tc.wantIn)
			}
		})
	}
}

func TestResultAddMergesBothSlices(t *testing.T) {
	var got gcpgraph.Result
	got.Add(gcpgraph.Result{
		Resources: []gcpgraph.Resource{{ID: "a", ResourceType: gcpgraph.ResourceTypeDisk}},
		Relations: []gcpgraph.Relation{{From: "a", To: "b", Type: gcpgraph.EdgeBoundTo}},
	})
	got.Add(gcpgraph.Result{
		Resources: []gcpgraph.Resource{{ID: "b", ResourceType: gcpgraph.ResourceTypeInstance}},
	})
	if len(got.Resources) != 2 || len(got.Relations) != 1 {
		t.Errorf("Add: got %d resources and %d relations, want 2 and 1",
			len(got.Resources), len(got.Relations))
	}
}
