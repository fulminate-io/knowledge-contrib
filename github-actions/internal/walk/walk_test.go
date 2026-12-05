// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"

	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/walk"
)

// walk_test.go — the walk's own decisions: the completeness verdict it reports,
// the one case that is an error rather than an incomplete success, and the
// foreign-context block it declares nothing of.

// TestARefusedReadMakesTheWalkIncompleteAndNamesIt is the completeness fix seen
// from the walk, which is where the assertion reaches the wire.
func TestARefusedReadMakesTheWalkIncompleteAndNamesIt(t *testing.T) {
	api := &recordingAPI{secretsFailure: refusal(403, "Resource not accessible")}
	got := mustWalk(t, api, walk.Params{})

	if got.Complete.IsComplete() {
		t.Fatal("a walk that was refused one repository's secrets asserted it saw the whole " +
			"organization. That assertion is what lets the server delete what the walk could " +
			"not read")
	}
	reason := got.Complete.Reason()
	for _, want := range []string{"acme", "github-secrets", "acme/api"} {
		if !strings.Contains(reason, want) {
			t.Errorf("the incompleteness reason does not name %q: %s", want, reason)
		}
	}
	// Everything the other enumerations found is still returned.
	if len(got.Nodes) == 0 {
		t.Error("a refusal on one read cost the walk everything it did read")
	}
}

// TestEveryEnumerationFailingIsAnErrorRatherThanAnIncompleteSuccess. A walk that
// learned nothing is not a partial answer: reporting it as an incomplete success
// would land an empty generation the server then reconciles against.
func TestEveryEnumerationFailingIsAnErrorRatherThanAnIncompleteSuccess(t *testing.T) {
	api := &recordingAPI{failure: refusal(500, "Server Error")}
	collector := walk.Collector{API: api.build}

	_, err := collector.Walk(context.Background(), "acme", walk.Params{}, collectorclient.ForeignContext{})
	if err == nil {
		t.Fatal("a walk whose every enumeration failed returned a successful result")
	}
	if !strings.Contains(err.Error(), "acme") {
		t.Errorf("the error does not name the organization: %v", err)
	}
}

// TestANonEmptyForeignContextChangesNoByteOfTheOutput is the pin on SEAM 6.
//
// This collector's registration declares no foreign-graph context, so the block
// is always the zero value. Wiring it in without also declaring it in the entry
// would be a graph that silently depended on data the entry never asked for, so
// the consequence is pinned rather than described: handed a block, the walk
// produces the same bytes.
func TestANonEmptyForeignContextChangesNoByteOfTheOutput(t *testing.T) {
	without := mustWalk(t, &recordingAPI{}, walk.Params{})

	collector := walk.Collector{API: (&recordingAPI{}).build}
	with, err := collector.Walk(context.Background(), "acme", walk.Params{}, collectorclient.ForeignContext{
		"code": {{
			GraphName: "api",
			Nodes: []collectorclient.ForeignNode{
				{ID: "deploy/Chart.yaml", FilePath: "deploy/Chart.yaml", Content: "name: api"},
			},
		}},
		"acme-aws": {{GraphName: "prod-aws"}},
	})
	if err != nil {
		t.Fatalf("walking with a context block: %v", err)
	}

	if a, b := render(t, without), render(t, with); a != b {
		t.Errorf("a non-empty context block changed the output:\n%s\nvs\n%s", a, b)
	}
	// The known positive: the block really was non-empty, so this is a walk that
	// ignored data rather than one handed nothing.
	if len(without.Nodes) == 0 {
		t.Fatal("both walks produced nothing, so their equality says nothing")
	}
}

// TestAWalkWithNoAPIConfiguredIsRefused. A collector value built without its one
// required field would otherwise dereference nothing and look like an empty
// organization.
func TestAWalkWithNoAPIConfiguredIsRefused(t *testing.T) {
	_, err := walk.Collector{}.Walk(context.Background(), "acme", walk.Params{},
		collectorclient.ForeignContext{})
	if err == nil {
		t.Fatal("a collector with no API was walked")
	}
}

// mustWalk runs one walk of the graph acme and fails on error.
func mustWalk(t *testing.T, api *recordingAPI, params walk.Params) collectorclient.Result {
	t.Helper()
	got, err := walk.Collector{API: api.build}.Walk(
		context.Background(), "acme", params, collectorclient.ForeignContext{})
	if err != nil {
		t.Fatalf("walking acme: %v", err)
	}
	return got
}

// render is a walk's nodes and edges as the bytes the envelope carries.
func render(t *testing.T, got collectorclient.Result) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"nodes": got.Nodes, "edges": got.Edges})
	if err != nil {
		t.Fatalf("rendering a walk result: %v", err)
	}
	return string(raw)
}
