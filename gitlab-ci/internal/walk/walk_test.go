// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"

	"github.com/fulminate-io/knowledge-contrib/gitlab-ci/internal/walk"
)

// walk_test.go — the walk's own decisions: the completeness verdict it reports,
// the one case that is an error rather than an incomplete success, the shared
// discovery's gaps reaching the verdict once, and the foreign-context block it
// declares nothing of.

// TestARefusedReadMakesTheWalkIncompleteAndNamesIt is the completeness fix seen
// from the walk, which is where the assertion reaches the wire.
func TestARefusedReadMakesTheWalkIncompleteAndNamesIt(t *testing.T) {
	api := &recordingAPI{variablesFailure: refusal(http.StatusForbidden, "403 Forbidden")}
	got := mustWalk(t, api, fixtureGroup)

	if got.Complete.IsComplete() {
		t.Fatal("a walk that was refused one project's variables asserted it saw the whole group. " +
			"That assertion is what lets the server delete what the walk could not read")
	}
	reason := got.Complete.Reason()
	for _, want := range []string{fixtureGroup, "gitlab-variables", fixtureProject} {
		if !strings.Contains(reason, want) {
			t.Errorf("the incompleteness reason does not name %q: %s", want, reason)
		}
	}
	// Everything the other enumerations found is still returned.
	if len(got.Nodes) == 0 {
		t.Error("a refusal on one read cost the walk everything it did read")
	}
}

// TestTheSharedDiscoverysGapsReachTheVerdictExactlyOnce.
//
// Six of the seven enumerations read one project discovery, so a subgroup it
// could not list belongs to none of them in particular. The walk folds it in
// once; six copies of the same sentence would read like six failures.
func TestTheSharedDiscoverysGapsReachTheVerdictExactlyOnce(t *testing.T) {
	api := &recordingAPI{subgroupProjectsFailure: refusal(http.StatusForbidden, "403 Forbidden")}
	got := mustWalk(t, api, fixtureGroup)

	if got.Complete.IsComplete() {
		t.Fatal("a subgroup this collector could not list left the walk asserting it saw the " +
			"whole group")
	}
	reason := got.Complete.Reason()
	if n := strings.Count(reason, fixtureSubgroup); n != 1 {
		t.Errorf("the subgroup is named %d times in the reason, want exactly 1:\n%s", n, reason)
	}
	// The known positive: the group's own project was still walked, so this is a
	// partial discovery rather than a failed one.
	if len(got.Nodes) == 0 {
		t.Error("one unreadable subgroup cost the walk the group's own projects")
	}
}

// TestEveryEnumerationFailingIsAnErrorRatherThanAnIncompleteSuccess. A walk that
// learned nothing is not a partial answer: reporting it as an incomplete success
// would land an empty generation the server then reconciles against.
func TestEveryEnumerationFailingIsAnErrorRatherThanAnIncompleteSuccess(t *testing.T) {
	api := &recordingAPI{failure: refusal(http.StatusInternalServerError, "500 Server Error")}
	collector := walk.Collector{API: api.build}

	_, err := collector.Walk(context.Background(), fixtureGroup, walk.Params{},
		collectorclient.ForeignContext{})
	if err == nil {
		t.Fatal("a walk whose every enumeration failed returned a successful result")
	}
	if !strings.Contains(err.Error(), fixtureGroup) {
		t.Errorf("the error does not name the group: %v", err)
	}
}

// TestANonEmptyForeignContextChangesNoByteOfTheOutput is the pin on the declared
// foreign-graph context.
//
// This collector's registration declares none, so the block is always the zero
// value. Wiring it in without also declaring it in the entry would be a graph that
// silently depended on data the entry never asked for, so the consequence is
// pinned rather than described: handed a block, the walk produces the same bytes.
func TestANonEmptyForeignContextChangesNoByteOfTheOutput(t *testing.T) {
	without := mustWalk(t, &recordingAPI{}, fixtureGroup)

	collector := walk.Collector{API: (&recordingAPI{}).build}
	with, err := collector.Walk(context.Background(), fixtureGroup, walk.Params{},
		collectorclient.ForeignContext{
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
	// The known positive: the walk really produced something, so this is a walk
	// that ignored data rather than one handed nothing.
	if len(without.Nodes) == 0 {
		t.Fatal("both walks produced nothing, so their equality says nothing")
	}
}

// TestAProviderThatCannotBeBuiltFailsTheCollectWithItsCause.
//
// THE ONE PACKAGE THAT HOLDS A CREDENTIAL IS ALSO THE ONE THAT CAN REFUSE BEFORE
// A WALK STARTS: no token, a token present and empty, an instance selector
// carrying userinfo, a selector that is not a URL. Each of those is a refusal an
// operator has to act on, and each reaches this walk as one error from one call.
//
// TURNING IT INTO A SUCCESSFUL EMPTY WALK IS THE FAILURE THIS PINS. The collector
// client module would still refuse the result, because a zero completeness
// asserts nothing — but that refusal names neither the credential nor the cause,
// so an operator whose token expired would be told the collector returned
// something malformed.
// The CAUSE has to survive, which is why this asserts on the sentinel rather than
// only on the presence of an error.
func TestAProviderThatCannotBeBuiltFailsTheCollectWithItsCause(t *testing.T) {
	cause := errors.New("no GitLab token: this collector reads two names and neither is set")
	api := &recordingAPI{buildFailure: cause}

	got, err := walk.Collector{API: api.build}.Walk(
		context.Background(), fixtureGroup, walk.Params{}, collectorclient.ForeignContext{})
	if err == nil {
		t.Fatalf("a provider that could not be built produced a successful walk of %d node(s)",
			len(got.Nodes))
	}
	if !errors.Is(err, cause) {
		t.Errorf("the walk failed with %v, which does not carry the cause the provider reported; "+
			"an operator whose credential is the problem would be told something else", err)
	}
	if len(got.Nodes) != 0 || len(got.Edges) != 0 {
		t.Errorf("the failed walk still produced %d node(s) and %d edge(s)",
			len(got.Nodes), len(got.Edges))
	}
	// AND IT ASSERTS NOTHING ABOUT COMPLETENESS, which is what makes it an error
	// rather than an incomplete success: a walk that never dialed did not see PART
	// of the group.
	if got.Complete.IsAsserted() {
		t.Errorf("a failed walk carried a completeness assertion (%v): it enumerated nothing, so "+
			"there is nothing to assert about", got.Complete.IsComplete())
	}
	// The known positive: the builder really was reached, so this is a walk that
	// asked for a provider and was refused rather than one refused earlier.
	if !api.wasBuilt() {
		t.Error("the provider was never asked for; this row is measuring an earlier refusal")
	}
}

// TestAWalkWithNoAPIConfiguredIsRefused. A collector value built without its one
// required field would otherwise dereference nothing and look like an empty group.
func TestAWalkWithNoAPIConfiguredIsRefused(t *testing.T) {
	_, err := walk.Collector{}.Walk(context.Background(), fixtureGroup, walk.Params{},
		collectorclient.ForeignContext{})
	if err == nil {
		t.Fatal("a collector with no API was walked")
	}
}

// mustWalk runs one walk with this collector's default parameters and fails on
// error. The rows that drive the two caps set them explicitly and go through
// Walk directly, because what they assert is the REQUEST the walk made rather
// than the result it returned.
func mustWalk(t *testing.T, api *recordingAPI, id string) collectorclient.Result {
	t.Helper()
	got, err := walk.Collector{API: api.build}.Walk(
		context.Background(), id, walk.Params{}, collectorclient.ForeignContext{})
	if err != nil {
		t.Fatalf("walking %q: %v", id, err)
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
