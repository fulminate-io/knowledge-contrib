// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/framework"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/collect"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpgraph"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/walk"
)

// walk_test.go — the whole walk, driven end to end over canned enumerations with
// no credential and no network.

func fixedEnumerations(subs ...collect.Subcollector) walk.Enumerations {
	return func(context.Context, string) ([]collect.Subcollector, func(), error) {
		return subs, func() {}, nil
	}
}

// staticSub is an enumeration that returns what it was given.
func staticSub(name string, out gcpgraph.Result) collect.Subcollector {
	return collect.Subcollector{
		Name: name,
		Run:  func(context.Context, string) (gcpgraph.Result, error) { return out, nil },
	}
}

func failingSub(name string, err error) collect.Subcollector {
	return collect.Subcollector{
		Name: name,
		Run:  func(context.Context, string) (gcpgraph.Result, error) { return gcpgraph.Result{}, err },
	}
}

func TestWalkReturnsWhatTheEnumerationsFound(t *testing.T) {
	got, err := walk.Collector{Enumerations: fixedEnumerations(
		staticSub("a", gcpgraph.Result{Resources: []gcpgraph.Resource{
			{ID: "id-a", Name: "a", ResourceType: gcpgraph.ResourceTypeInstance},
		}}),
		staticSub("b", gcpgraph.Result{
			Resources: []gcpgraph.Resource{
				{ID: "id-b", Name: "b", ResourceType: gcpgraph.ResourceTypeNetwork},
			},
			Relations: []gcpgraph.Relation{
				{From: "id-a", To: "id-b", Type: gcpgraph.EdgeUsesNetwork},
			},
		}),
	)}.Walk(t.Context(), "gcp-instance", walk.Params{Project: "proj-a"}, framework.ForeignContext{})
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
	if len(got.Nodes) != 2 || len(got.Edges) != 1 {
		t.Fatalf("Walk(gcp-instance) = %d nodes and %d edges, want 2 and 1", len(got.Nodes), len(got.Edges))
	}
	if !got.Complete.IsAsserted() || !got.Complete.IsComplete() {
		t.Errorf("a clean walk did not assert completeness: %+v", got.Complete)
	}
	// The nodes come back SORTED, which is what makes a re-collect comparable.
	if got.Nodes[0].ID != "id-a" || got.Nodes[1].ID != "id-b" {
		t.Errorf("nodes are not in a stable order: %q, %q", got.Nodes[0].ID, got.Nodes[1].ID)
	}
}

// A resolver failure fails the WALK. The derivations produce edges nothing else
// produces, so a walk that swallowed one would assert a complete graph missing
// them.
func TestWalkFailsWhenADerivationCannotRead(t *testing.T) {
	_, err := walk.Collector{Enumerations: fixedEnumerations(
		staticSub("firewalls", gcpgraph.Result{Resources: []gcpgraph.Resource{{
			ID: "fw-1", Name: "broken", ResourceType: gcpgraph.ResourceTypeFirewall,
			Content: []byte("{not json"),
		}}}),
	)}.Walk(t.Context(), "gcp-instance", walk.Params{Project: "proj-a"}, framework.ForeignContext{})
	if err == nil {
		t.Fatal("a derivation that could not read its input was swallowed")
	}
	if !strings.Contains(err.Error(), "broken") {
		t.Errorf("error %q does not name what could not be read", err)
	}
}

// A converter that emitted a type outside the declared vocabulary fails the
// walk, which is what keeps the emitted set a subset of the declared one.
func TestWalkRefusesAnUndeclaredResourceType(t *testing.T) {
	_, err := walk.Collector{Enumerations: fixedEnumerations(
		staticSub("invented", gcpgraph.Result{Resources: []gcpgraph.Resource{
			{ID: "x", Name: "x", ResourceType: "gcp:invented:thing"},
		}}),
	)}.Walk(t.Context(), "gcp-instance", walk.Params{Project: "proj-a"}, framework.ForeignContext{})
	if err == nil {
		t.Fatal("a resource type outside the declared vocabulary was emitted")
	}
	if !strings.Contains(err.Error(), "gcp:invented:thing") {
		t.Errorf("error %q does not name the offending type", err)
	}
}

func TestWalkFailsWhenTheEnumerationsCannotBeBuilt(t *testing.T) {
	_, err := walk.Collector{Enumerations: func(context.Context, string) ([]collect.Subcollector, func(), error) {
		return nil, nil, errors.New("could not find Application Default Credentials")
	}}.Walk(t.Context(), "gcp-instance", walk.Params{Project: "proj-a"}, framework.ForeignContext{})
	if err == nil {
		t.Fatal("a walk with no usable client reported success")
	}
	if !strings.Contains(err.Error(), "Application Default Credentials") {
		t.Errorf("the credential failure was not surfaced: %q", err)
	}
}

// The fan-out is bounded and it releases what it held. The cancellation arm is
// where a leak would live: a walk cancelled mid-fan-out must not leave workers
// blocked on a channel nobody closes.
//
// THE CONTEXT IS CANCELLED BEFORE THE WALK, so every hand-out of the fifty
// enumerations races a done context, and a fan-out that watches it stops on
// the first hand-out that picks it: the walk then reports the cancellation, as
// a walk error when nothing was read and as an incomplete reason otherwise. A
// fan-out that ignored the context would run all fifty and report a complete
// walk. The walk runs on its own goroutine so a fan-out that never returned
// fails this row by name rather than at go test's timeout panic.
func TestWalkOnACancelledContextReturnsAndReleases(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	released := false
	type outcome struct {
		got framework.Result
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		got, err := walk.Collector{
			Concurrency: 2,
			Enumerations: func(context.Context, string) ([]collect.Subcollector, func(), error) {
				subs := make([]collect.Subcollector, 0, 50)
				for i := range 50 {
					subs = append(subs, staticSub(string(rune('a'+i%26)), gcpgraph.Result{
						Resources: []gcpgraph.Resource{{
							ID: string(rune('a' + i%26)), ResourceType: gcpgraph.ResourceTypeDisk,
						}},
					}))
				}
				return subs, func() { released = true }, nil
			},
		}.Walk(ctx, "gcp-instance", walk.Params{Project: "proj-a"}, framework.ForeignContext{})
		done <- outcome{got: got, err: err}
	}()

	var result outcome
	select {
	case result = <-done:
	case <-walk.UntilTestDeadline(t).Done():
		t.Fatal("a walk on a cancelled context had not returned when the test's deadline neared; " +
			"the fan-out left its workers blocked")
	}
	switch {
	case result.err != nil:
		if !strings.Contains(result.err.Error(), "walk cancelled") {
			t.Errorf("a cancelled walk failed without saying it was cancelled: %v", result.err)
		}
	case result.got.Complete.IsComplete():
		t.Error("a walk on a cancelled context reported a COMPLETE result; the fan-out handed out " +
			"work after the cancellation")
	case !strings.Contains(result.got.Complete.Reason(), "walk cancelled"):
		t.Errorf("a cancelled walk's incomplete reason does not say it was cancelled: %q",
			result.got.Complete.Reason())
	}
	if !released {
		t.Error("the walk did not release what the enumerations held")
	}
}

func TestToolNamesTheCollectTool(t *testing.T) {
	if got := (walk.Collector{}).Tool().Name; got != "" {
		t.Errorf("an unset tool name should defer to the framework default: got %q", got)
	}
	if got := (walk.Collector{ToolName: "collect_gcp"}).Tool().Name; got != "collect_gcp" {
		t.Errorf("Tool name override: got %q", got)
	}
	if (walk.Collector{}).Tool().Description == "" {
		t.Error("the served tool carries no description; an operator installing it reads that")
	}
}

// THE FOREIGN-CONTEXT BLOCK CHANGES NOTHING, and that is the claim this
// collector's registration makes by declaring no foreign slice.
//
// WHY PIN IT. The block is a new input on this seam and the sibling collectors
// are wiring it in. If someone later reads it here without also declaring the
// slice in this collector's config entry, the walk would depend on data the
// entry never asked for — which arrives as the zero value in production and as
// something useful only in whatever test they wrote. That is a graph whose
// contents differ between a developer's machine and an operator's, and it fails
// silently. This test makes it a red instead.
//
// THE BLOCK BELOW IS DELIBERATELY NOT EMPTY. A zero-value block would make the
// two runs identical by construction and prove nothing; this one carries a
// resource in each family, so a walk that read either would produce a different
// result.
func TestTheForeignContextBlockChangesNothing(t *testing.T) {
	enumerations := fixedEnumerations(staticSub("a", gcpgraph.Result{
		Resources: []gcpgraph.Resource{
			{ID: "id-a", Name: "a", ResourceType: gcpgraph.ResourceTypeInstance},
		},
	}))

	populated := framework.ForeignContext{
		"aws": []framework.ForeignGraph{{
			GraphName: "cloud/other-project",
			Nodes: []framework.ForeignNode{{
				ID:   "https://www.googleapis.com/compute/v1/projects/other/zones/z/instances/vm",
				Type: "gcp:compute:instance", SymbolName: "vm",
				Metadata: map[string]string{"label/app.kubernetes.io/name": "api"},
			}},
			Edges: []framework.ForeignEdge{{FromID: "a", ToID: "b"}},
		}},
		framework.FamilyCode: []framework.ForeignGraph{{
			GraphName: "code/some-repo",
			Nodes:     []framework.ForeignNode{{ID: "chart/Chart.yaml", SymbolName: "api"}},
		}},
	}
	// The control on the fixture itself: a block that was empty would make the
	// comparison below vacuous.
	if populated.IsEmpty() {
		t.Fatal("the fixture block is empty; the comparison below would prove nothing")
	}

	empty, err := walk.Collector{Enumerations: enumerations}.
		Walk(t.Context(), "gcp-instance", walk.Params{Project: "proj-a"}, framework.ForeignContext{})
	if err != nil {
		t.Fatalf("Walk with an empty block: %v", err)
	}
	full, err := walk.Collector{Enumerations: enumerations}.
		Walk(t.Context(), "gcp-instance", walk.Params{Project: "proj-a"}, populated)
	if err != nil {
		t.Fatalf("Walk with a populated block: %v", err)
	}

	if len(empty.Nodes) != len(full.Nodes) || len(empty.Edges) != len(full.Edges) {
		t.Fatalf("the foreign block changed the output size: %d/%d nodes, %d/%d edges",
			len(empty.Nodes), len(full.Nodes), len(empty.Edges), len(full.Edges))
	}
	// Nodes carry a metadata map, so they are compared by their encoded form:
	// that reads every field including the map, and a map encodes with its keys
	// sorted, so the comparison is over contents rather than over iteration
	// order.
	for i := range empty.Nodes {
		if encoded(t, empty.Nodes[i]) != encoded(t, full.Nodes[i]) {
			t.Errorf("node %d differs when a foreign block is supplied: %s vs %s",
				i, encoded(t, empty.Nodes[i]), encoded(t, full.Nodes[i]))
		}
	}
	for i := range empty.Edges {
		if empty.Edges[i] != full.Edges[i] {
			t.Errorf("edge %d differs when a foreign block is supplied: %+v vs %+v",
				i, empty.Edges[i], full.Edges[i])
		}
	}
	if empty.Complete.IsComplete() != full.Complete.IsComplete() {
		t.Error("the foreign block changed the completeness assertion")
	}
}

// encoded renders a node for comparison; see the note at its call site.
func encoded(t *testing.T, node framework.Node) string {
	t.Helper()
	raw, err := json.Marshal(node)
	if err != nil {
		t.Fatalf("encoding a node for comparison: %v", err)
	}
	return string(raw)
}

// The collector satisfies the framework's interface. It is a compile-time
// assertion because the framework's entry points are generic over it, so a
// signature drift would otherwise surface only where main.go wires it up.
var _ framework.Collector[walk.Params] = walk.Collector{}
