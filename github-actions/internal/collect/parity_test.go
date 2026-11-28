// SPDX-License-Identifier: Apache-2.0

package collect_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/collect"
	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/ghgraph"
)

// parity_test.go — THE COVERAGE ASSERTION, and the one row that says whether
// this collector meets its target at all.
//
// The declared vocabulary is a promise: a consumer that queries a resource type
// or walks an edge type expects this collector to produce it. A module that
// declared the list and emitted three quarters of it would pass every other test
// in this suite — each converter is correct in isolation — and produce a graph
// missing whole classes of thing. This runs the WHOLE collector over one
// organization's recorded responses and asserts the emitted set covers the
// declared one.
//
// THE OTHER DIRECTION IS CLOSED BY CONSTRUCTION: the graph builder refuses a
// type outside the declared vocabulary, so the emitted set is a subset already
// and these assertions close it into an equality.

// walkTheFixtureOrganization runs every enumeration over its recorded response.
func walkTheFixtureOrganization(t *testing.T) ghgraph.Result {
	t.Helper()
	return walkTheFixtureOrganizationInOrder(t, func([]collect.Subcollector) {})
}

// walkTheFixtureOrganizationInOrder is the same walk with the enumeration order
// under the caller's control.
//
// THE ORDER IS A PARAMETER BECAUSE THE FIXTURES RUN SERIALLY AND THE REAL WALK
// DOES NOT. Production fans out concurrently, so two collects of one unchanged
// organization merge their results in whatever order the goroutines finished. A
// stability test that ran the same fixed order twice would produce identical
// input both times and pass with the sorting deleted.
func walkTheFixtureOrganizationInOrder(
	t *testing.T, arrange func([]collect.Subcollector),
) ghgraph.Result {
	t.Helper()
	repos, actions := fixtureAPI()
	subs := collect.All(collect.API{Repos: repos, Actions: actions}, collect.Caps{})
	arrange(subs)

	var out ghgraph.Result
	for _, sub := range subs {
		got, err := sub.Run(context.Background(), fixtureOrg)
		if err != nil {
			t.Fatalf("%s over the fixture organization: %v", sub.Name, err)
		}
		out.Add(got)
	}
	return out
}

func TestEveryDeclaredResourceTypeIsEmitted(t *testing.T) {
	got := walkTheFixtureOrganization(t)

	emitted := map[string]bool{}
	for _, res := range got.Resources {
		emitted[res.ResourceType] = true
	}

	var missing []string
	for _, want := range ghgraph.ResourceTypes() {
		if !emitted[want] {
			missing = append(missing, want)
		}
	}
	if len(missing) > 0 {
		t.Errorf(`%d declared resource types are never emitted: %s
A type in the declared vocabulary that nothing produces is a promise this collector does not keep.`, len(missing), strings.Join(missing, ", "))
	}

	// The control: the assertion above would pass just as well against a
	// collector that emitted EVERY string, so the emitted set is also checked for
	// anything outside the declared one.
	for emittedType := range emitted {
		if !ghgraph.IsDeclaredResourceType(emittedType) {
			t.Errorf("the walk emitted %q, which is not in the declared vocabulary", emittedType)
		}
	}
}

func TestEveryDeclaredEdgeTypeIsEmitted(t *testing.T) {
	got := walkTheFixtureOrganization(t)

	emitted := map[string]bool{}
	for _, rel := range got.Relations {
		emitted[rel.Type] = true
	}

	var missing []string
	for _, want := range ghgraph.EdgeTypes() {
		if !emitted[want] {
			missing = append(missing, want)
		}
	}
	if len(missing) > 0 {
		t.Errorf("%d declared edge types are never emitted: %s", len(missing), strings.Join(missing, ", "))
	}
	for emittedType := range emitted {
		if !ghgraph.IsDeclaredEdgeType(emittedType) {
			t.Errorf("the walk emitted the edge type %q, which is not in the declared vocabulary",
				emittedType)
		}
	}
}

// TestEveryEdgeArmIsEmittedByLiteralID pins every edge arm the fixture walk
// produces, by LITERAL id on both ends, and the exact count of each class whose
// every emission the table names.
//
// Every pair is written out rather than built from the id helpers: a test that
// asked the code under test what it should have produced would agree with it
// however wrong both were.
//
// BELONGS_TO: the seven sites the relationship is emitted from and the ten parent
// arms they take.
//
// REQUIRES_APPROVAL: the two materialized reviewers. Each target is asserted as a
// node of its own type, because an edge naming a node that is not there is the
// defect the materialization exists to fix.
//
// DEPLOYS_TO, the one edge type with two producers: with two producers EITHER ONE
// ALONE satisfies a type-level row, so each producer is a row of its own.
//
// ATTRIBUTED_TO, INITIATED_BY and CREATED_BY: three user-bearing fields, three
// classes, each resolving at both ends. A single class for all three would make a
// re-run, the one case where a run's two actors differ, unreadable in the graph.
//
// THE COUNTS make a site that started emitting a class twice, or a producer
// nobody meant to add, a red rather than a silent addition.
func TestEveryEdgeArmIsEmittedByLiteralID(t *testing.T) {
	got := walkTheFixtureOrganization(t)
	nodes := resourceIDs(got)

	for _, want := range []struct {
		edgeType, from, to string
		// targetType, when set, is the resource type the target node must carry.
		targetType string
		// resolves requires both endpoints to be nodes in the same result.
		resolves bool
	}{
		{edgeType: ghgraph.EdgeBelongsTo, from: "github:acme/Repository/acme/api", to: "github:acme/Organization/acme"},
		{edgeType: ghgraph.EdgeBelongsTo, from: "github:acme/Workflow/acme/api/.github/workflows/ci.yml", to: "github:acme/Repository/acme/api"},
		{edgeType: ghgraph.EdgeBelongsTo, from: "github:acme/WorkflowRun/acme/api/100", to: "github:acme/Workflow/acme/api/.github/workflows/ci.yml"},
		{edgeType: ghgraph.EdgeBelongsTo, from: "github:acme/Environment/acme/api/production", to: "github:acme/Repository/acme/api"},
		{edgeType: ghgraph.EdgeBelongsTo, from: "github:acme/Deployment/acme/api/500", to: "github:acme/Repository/acme/api"},
		{edgeType: ghgraph.EdgeBelongsTo, from: "github:acme/Runner/1", to: "github:acme/Organization/acme"},
		{edgeType: ghgraph.EdgeBelongsTo, from: "github:acme/Runner/2", to: "github:acme/Repository/acme/api"},
		{edgeType: ghgraph.EdgeBelongsTo, from: "github:acme/Secret/org/ORG_TOKEN", to: "github:acme/Organization/acme"},
		{edgeType: ghgraph.EdgeBelongsTo, from: "github:acme/Secret/acme/api/repo/API_KEY", to: "github:acme/Repository/acme/api"},
		{edgeType: ghgraph.EdgeBelongsTo, from: "github:acme/Secret/acme/api/env/production/PROD_DB_PASS",
			to: "github:acme/Environment/acme/api/production"},

		{edgeType: ghgraph.EdgeRequiresApproval, from: "github:acme/Environment/acme/api/production",
			to: "github:acme/User/ada", targetType: ghgraph.ResourceTypeUser},
		{edgeType: ghgraph.EdgeRequiresApproval, from: "github:acme/Environment/acme/api/production",
			to: "github:acme/Team/platform", targetType: ghgraph.ResourceTypeTeam},

		// The deployment's own edge. Its target is an environment the environments
		// enumeration returned for the same repository, so it resolves.
		{edgeType: ghgraph.EdgeDeploysTo, from: "github:acme/Deployment/acme/api/500",
			to: "github:acme/Environment/acme/api/production"},
		// The workflow's parsed edge, from the text of its definition: a different
		// producer of the same type.
		{edgeType: ghgraph.EdgeDeploysTo, from: "github:acme/Workflow/acme/api/.github/workflows/ci.yml",
			to: "github:acme/Environment/acme/api/production"},
		// The second workflow, whose environment nothing returns. It is emitted all
		// the same, which is the carried-forward behavior, and its target is
		// asserted as dangling by the resolution row.
		{edgeType: ghgraph.EdgeDeploysTo, from: "github:acme/Workflow/acme/web/.github/workflows/release.yml",
			to: "github:acme/Environment/acme/web/canary"},

		{edgeType: ghgraph.EdgeAttributedTo, from: "github:acme/WorkflowRun/acme/api/100",
			to: "github:acme/User/ada", resolves: true},
		{edgeType: ghgraph.EdgeInitiatedBy, from: "github:acme/WorkflowRun/acme/api/100",
			to: "github:acme/User/dependabot[bot]", resolves: true},
		{edgeType: ghgraph.EdgeCreatedBy, from: "github:acme/Deployment/acme/api/500",
			to: "github:acme/User/grace", resolves: true},
	} {
		if !hasRelation(got, want.from, want.to, want.edgeType) {
			t.Errorf("no %s edge from %q to %q", want.edgeType, want.from, want.to)
		}
		if want.targetType != "" && nodes[want.to] != want.targetType {
			t.Errorf("%q is a %q node, want %q — the %s edge names a node that is not there",
				want.to, nodes[want.to], want.targetType, want.edgeType)
		}
		if want.resolves {
			for _, end := range []string{want.from, want.to} {
				if _, ok := nodes[end]; !ok {
					t.Errorf("the %s edge names %q, which is not in the same result", want.edgeType, end)
				}
			}
		}
	}

	for edgeType, count := range map[string]int{
		ghgraph.EdgeDeploysTo:        3,
		ghgraph.EdgeRequiresApproval: 2,
		ghgraph.EdgeAttributedTo:     1,
		ghgraph.EdgeInitiatedBy:      1,
		ghgraph.EdgeCreatedBy:        1,
	} {
		emitted := 0
		for _, rel := range got.Relations {
			if rel.Type == edgeType {
				emitted++
			}
		}
		if emitted != count {
			t.Errorf("the walk emitted %d %s edges over this fixture, want %d", emitted, edgeType, count)
		}
	}
}

// TestTwoCollectsOfAnUnchangedOrganizationAreIdentical is the carry-forward row.
func TestTwoCollectsOfAnUnchangedOrganizationAreIdentical(t *testing.T) {
	first := walkTheFixtureOrganization(t)
	// THE SECOND COLLECT RUNS THE ENUMERATIONS IN REVERSE, which reverses every
	// pair's arrival order on every run, including the pair whose order decides
	// which copy of a person minted twice survives.
	second := walkTheFixtureOrganizationInOrder(t, slices.Reverse[[]collect.Subcollector])

	firstNodes, firstEdges, err := ghgraph.Build(first)
	if err != nil {
		t.Fatalf("building the first collect: %v", err)
	}
	secondNodes, secondEdges, err := ghgraph.Build(second)
	if err != nil {
		t.Fatalf("building the second collect: %v", err)
	}

	// COMPARED AS THE BYTES THAT GO ON THE WIRE, which is what "changes nothing"
	// means to the receiving server: it compares generations, not Go values. The
	// node struct carries a map and is not comparable in Go anyway, and a
	// field-by-field comparison would silently stop covering a field added later.
	if first, second := marshal(t, firstNodes), marshal(t, secondNodes); first != second {
		t.Errorf("two collects of an unchanged organization produced different nodes:\n%s\nvs\n%s",
			first, second)
	}
	if first, second := marshal(t, firstEdges), marshal(t, secondEdges); first != second {
		t.Errorf("two collects of an unchanged organization produced different edges:\n%s\nvs\n%s",
			first, second)
	}

	// The known positive: an empty walk would compare equal to itself. The
	// fixture organization is not empty, and this says so in the same run.
	if len(firstNodes) == 0 || len(firstEdges) == 0 {
		t.Fatalf("the fixture walk produced %d nodes and %d edges; two empty results are equal for "+
			"the wrong reason", len(firstNodes), len(firstEdges))
	}
}

// marshal renders a value as the JSON the envelope carries.
func marshal(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshaling a collect result: %v", err)
	}
	return string(raw)
}

// hasRelation reports whether the walk emitted exactly this edge.
func hasRelation(got ghgraph.Result, from, to, edgeType string) bool {
	return slices.ContainsFunc(got.Relations, func(rel ghgraph.Relation) bool {
		return rel.FromID == from && rel.ToID == to && rel.Type == edgeType
	})
}

// resourceIDs is every node id the walk emitted.
func resourceIDs(got ghgraph.Result) map[string]string {
	out := make(map[string]string, len(got.Resources))
	for _, res := range got.Resources {
		out[res.ID] = res.ResourceType
	}
	return out
}
