// SPDX-License-Identifier: Apache-2.0

package collect_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/bbgraph"
)

// pipelines_parse_test.go — the pipeline definition's own input classes.
//
// THE SOURCE PROVIDER'S SUITE COVERS NONE OF THIS. It has no test of the parse,
// of the five trigger sections, of the reference extraction or of the built-in
// filter, so this file is where this module's suite exceeds its parity target
// rather than mirroring it.

// TestAllFiveTriggerSectionsBecomePipelines is the coverage row for the parse:
// exactly the five trigger sections become pipelines, and each carries its map
// key as its trigger key, empty for the default pipeline.
func TestAllFiveTriggerSectionsBecomePipelines(t *testing.T) {
	got := walkTheFixture(t)
	want := []struct{ id, triggerKey string }{
		{id: "bitbucket:acme/Pipeline/api/branches/trunk", triggerKey: "trunk"},
		{id: "bitbucket:acme/Pipeline/api/custom/nightly", triggerKey: "nightly"},
		{id: "bitbucket:acme/Pipeline/api/default", triggerKey: ""},
		{id: "bitbucket:acme/Pipeline/api/pull-requests/**", triggerKey: "**"},
		{id: "bitbucket:acme/Pipeline/api/tags/v*", triggerKey: "v*"},
	}

	var pipelines []string
	for _, res := range got.Resources {
		if res.ResourceType == bbgraph.ResourceTypePipeline {
			pipelines = append(pipelines, res.ID)
		}
	}
	slices.Sort(pipelines)
	wantIDs := make([]string, 0, len(want))
	for _, w := range want {
		wantIDs = append(wantIDs, w.id)
	}
	if !slices.Equal(pipelines, wantIDs) {
		t.Errorf("the parse produced the pipelines\n  %v\nwant\n  %v", pipelines, wantIDs)
	}

	for _, w := range want {
		pipeline, ok := resourceByID(got, w.id)
		if !ok {
			t.Errorf("no pipeline node %q", w.id)
			continue
		}
		if pipeline.Metadata["trigger_key"] != w.triggerKey {
			t.Errorf("%s: trigger_key is %q, want %q", w.id, pipeline.Metadata["trigger_key"], w.triggerKey)
		}
	}
}

// TestAReferenceRepeatedInOneStepIsOneEdge. The extraction deduplicates within a
// step, so a name mentioned on three script lines is one relationship and not
// three.
func TestAReferenceRepeatedInOneStepIsOneEdge(t *testing.T) {
	fixture := newFixture(t)
	fixture.raw["repositories/acme/api/src/trunk/bitbucket-pipelines.yml"] = `
pipelines:
  default:
    - step:
        name: repeated
        script:
          - echo "$API_KEY"
          - echo "$API_KEY again"
          - echo "${API_KEY} once more"
`
	got, err := walkTheFixtureAllowingError(fixture, nil)
	if err != nil {
		t.Fatalf("the walk: %v", err)
	}
	var edges int
	for _, rel := range got.Relations {
		if rel.Type == bbgraph.EdgeUsesSecret &&
			rel.ToID == "bitbucket:acme/Variable/repository/api/API_KEY" {
			edges++
		}
	}
	if edges != 1 {
		t.Errorf("a reference repeated three times in one step produced %d edges, want 1", edges)
	}
}

// TestAPipelineDefinitionThatIsNotYAMLIsAnIncompleteRead. It is not a 404 and it
// is not a clean empty: the repository HAS a definition and this collector could
// not read it, so the edges its steps declare are missing and the walk says so.
func TestAPipelineDefinitionThatIsNotYAMLIsAnIncompleteRead(t *testing.T) {
	fixture := newFixture(t)
	fixture.raw["repositories/acme/api/src/trunk/bitbucket-pipelines.yml"] =
		"pipelines:\n  default:\n  - step: [this is not a step body\n"

	_, err := runOne(t, fixture, "bitbucket-pipelines-config")
	if err == nil {
		t.Fatal("a definition that does not parse produced a clean read, so the relationships it " +
			"declares are missing with nothing saying so")
	}
	if !strings.Contains(err.Error(), "api") {
		t.Errorf("the reason does not name the repository: %v", err)
	}
}

// TestAnEmptyDefinitionIsCleanAndEmpty. A file that parses to no pipelines is a
// repository with the file checked in and nothing declared in it, which is a true
// reading rather than a failure.
func TestAnEmptyDefinitionIsCleanAndEmpty(t *testing.T) {
	fixture := newFixture(t)
	fixture.raw["repositories/acme/api/src/trunk/bitbucket-pipelines.yml"] = ""

	got, err := runOne(t, fixture, "bitbucket-pipelines-config")
	if err != nil {
		t.Fatalf("an empty definition was reported as a failure: %v", err)
	}
	if len(got.Resources) != 0 {
		t.Errorf("an empty definition emitted %d resources", len(got.Resources))
	}
}
