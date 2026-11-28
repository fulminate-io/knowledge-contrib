// SPDX-License-Identifier: Apache-2.0

package collect_test

import (
	"fmt"
	"strings"
	"testing"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/fulminate-io/knowledge-contrib/gitlab-ci/internal/collect"
	"github.com/fulminate-io/knowledge-contrib/gitlab-ci/internal/glgraph"
)

// enumerations_test.go — the INPUT CLASSES each enumeration is specified over: a
// group-level runner in an empty group, the archived project, the project with no
// default branch and the active one beside them.
//
// EVERY ID IS ASSERTED AGAINST A LITERAL. There is no id helper called on the
// expectation side anywhere in this file: every node id in this graph is built by
// a helper the code under test also calls, so an expectation built the same way
// would agree with a wrong spelling on both sides.

// TestAGroupLevelRunnerInAnEmptyGroupStillGetsItsParentEdge is the one
// interaction the empty arm has with the runner parent edge: the group node is
// unconditional, so the edge resolves even with no projects at all.
func TestAGroupLevelRunnerInAnEmptyGroupStillGetsItsParentEdge(t *testing.T) {
	api := &fakeAPI{
		groupProjects: map[string]pages[gl.Project]{fixtureGroup: {{}}},
		subgroups:     map[string]pages[gl.Group]{},
		groupRunners:  pages[gl.Runner]{{{ID: 7, Status: "online"}}},
		runnerDetails: map[int64]*gl.RunnerDetails{7: {ID: 7}},
	}

	got := runOne(t, api, "gitlab-runners")
	if !hasRelation(got, "gitlab:acme/Runner/7", "gitlab:acme/Group/acme", glgraph.EdgeBelongsTo) {
		t.Error("a group-level runner in a group with no projects has no parent edge")
	}
}

// TestEachProjectInputClassIsWalked runs one whole walk and asserts, per
// project input class, the project node's metadata and whether the pipelines
// enumeration produced its pipeline node.
//
// AN ARCHIVED PROJECT IS EMITTED AND WALKED. The source provider records the flag
// and walks the project anyway; the sibling GitHub collector skips its archived
// repositories, and inheriting that here would silently drop a project's whole
// inventory.
//
// A PROJECT WITH NO DEFAULT BRANCH is skipped by the pipelines enumeration only:
// there is no ref to read a definition from, and that is not a failure, but the
// project itself is still inventoried. This walk's provider records a definition
// for that project, so the skip is the only thing that keeps its pipeline node
// out.
//
// THE ACTIVE PROJECT is the control: it carries no archived key at all, so the
// archived row is reading a value rather than a default.
func TestEachProjectInputClassIsWalked(t *testing.T) {
	api := fixtureAPI()
	api.files[fmt.Sprintf("%d/.gitlab-ci.yml", emptyID)] = encodedFile(legacyPipelineYAML)
	got := walkTheFixtureGroupInOrder(t, api, func([]collect.Subcollector) {})

	for _, arm := range []struct {
		project      string
		archived     string // empty: the key is absent
		pipeline     string // the pipeline id, or the id prefix a skipped project must not carry
		wantPipeline bool
	}{
		{project: "gitlab:acme/Project/acme/legacy", archived: "true",
			pipeline: "gitlab:acme/Pipeline/acme/legacy/master", wantPipeline: true},
		{project: "gitlab:acme/Project/acme/empty",
			pipeline: "gitlab:acme/Pipeline/acme/empty/"},
		{project: "gitlab:acme/Project/acme/api",
			pipeline: "gitlab:acme/Pipeline/acme/api/main", wantPipeline: true},
	} {
		res, ok := resourceByID(got, arm.project)
		if !ok {
			t.Errorf("the project %q produced no node; every project is inventoried whatever its class",
				arm.project)
			continue
		}
		archived, present := res.Metadata["archived"]
		switch {
		case arm.archived == "" && present:
			t.Errorf("%s carries archived=%q", arm.project, archived)
		case arm.archived != "" && archived != arm.archived:
			t.Errorf("%s carries archived=%q, want %q", arm.project, archived, arm.archived)
		}

		_, emitted := resourceByID(got, arm.pipeline)
		if arm.wantPipeline && !emitted {
			t.Errorf("%s's pipeline definition was never read, so the project node is emitted but the "+
				"project is not actually walked", arm.project)
		}
		if !arm.wantPipeline {
			for id := range resourceIDs(got) {
				if strings.HasPrefix(id, arm.pipeline) {
					t.Errorf("a project with no default branch produced the pipeline node %q", id)
				}
			}
		}
	}
}
