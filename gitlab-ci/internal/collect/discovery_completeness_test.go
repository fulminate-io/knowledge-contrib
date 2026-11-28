// SPDX-License-Identifier: Apache-2.0

package collect_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/fulminate-io/knowledge-contrib/gitlab-ci/internal/collect"
	"github.com/fulminate-io/knowledge-contrib/gitlab-ci/internal/glgraph"
)

// discovery_completeness_test.go — the SHARED PROJECT DISCOVERY's own outcomes,
// which belong to no single enumeration.
//
// THE SPLIT IN THIS FILE IS THE ONE THE DISCOVERY MAKES. Failing to list the
// GROUP'S OWN projects means six enumerations never found out what the group
// contains, so it fails them all; failing to list ONE SUBGROUP of many, or
// stopping at the recursion limit, means the discovery learned most of it and is
// a partial read. The per-enumeration read outcomes are in completeness_test.go.

// TestTheSharedDiscoveryOutcomes runs every enumeration over one provider per row
// and asserts each enumeration's verdict and the gaps the shared discovery
// reported about itself.
//
// THE UNMODIFIED FIXTURE IS THE BASELINE every refusal row in this package is
// read against: without it, a collector that reported itself incomplete on every
// input would satisfy their assertions while proving nothing.
//
// FAILING TO LIST THE GROUP'S OWN PROJECTS is the arm that is NOT a partial read:
// six enumerations start from that discovery, so a walk that could not read it
// never found out what the group contains.
//
// ONE SUBGROUP OF MANY FAILING, or a tree deeper than the recursion limit, means
// the discovery learned most of it. THE SOURCE PROVIDER WARNS AND CONTINUES on
// the first and returns an empty list on the second, and its walk still asserts
// complete, so the projects below them, and everything in them, silently
// disappear from the graph.
//
// AN EMPTY READ IS NOT AN INCOMPLETE ONE: an empty group emits its group node and
// nothing else, and reports nothing.
func TestTheSharedDiscoveryOutcomes(t *testing.T) {
	for _, arm := range []struct {
		name       string
		api        func() *fakeAPI
		everyFails bool
		gaps       int    // -1: at least one
		gapSays    string // a substring every gap carries
		check      func(t *testing.T, got glgraph.Result)
	}{
		{
			name: "unmodified",
			api:  fixtureAPI,
			check: func(t *testing.T, got glgraph.Result) {
				if len(got.Resources) == 0 {
					t.Error("the clean read produced nothing, so its completeness says nothing")
				}
			},
		},
		{
			name: "group-projects-unlisted",
			api: func() *fakeAPI {
				api := fixtureAPI()
				api.groupProjectsErr = map[string]error{
					fixtureGroup: refusal(http.StatusInternalServerError, "500 Server Error"),
				}
				return api
			},
			everyFails: true,
		},
		{
			name: "subgroup-unlisted",
			api: func() *fakeAPI {
				api := fixtureAPI()
				api.groupProjectsErr = map[string]error{
					fixtureSubgroup: refusal(http.StatusForbidden, "403 Forbidden"),
				}
				return api
			},
			gaps:    1,
			gapSays: fixtureSubgroup,
			check: func(t *testing.T, got glgraph.Result) {
				// The top-level projects are still there, which is what makes this a
				// partial discovery rather than a failed one.
				if _, ok := resourceIDs(got)["gitlab:acme/Project/acme/api"]; !ok {
					t.Error("one unreadable subgroup cost the walk the group's own projects")
				}
			},
		},
		{
			name:    "deeper-than-the-limit",
			api:     func() *fakeAPI { return deepSubgroupAPI(12) },
			gaps:    -1,
			gapSays: "deeper than",
		},
		{
			// The known positive for the row above: a tree WITHIN the limit reports
			// nothing.
			name: "within-the-limit",
			api:  func() *fakeAPI { return deepSubgroupAPI(3) },
		},
		{
			name: "empty-group",
			api: func() *fakeAPI {
				return &fakeAPI{
					groupProjects: map[string]pages[gl.Project]{fixtureGroup: {{}}},
					subgroups:     map[string]pages[gl.Group]{},
					runnerDetails: map[int64]*gl.RunnerDetails{},
				}
			},
			check: func(t *testing.T, got glgraph.Result) {
				ids := resourceIDs(got)
				if _, ok := ids["gitlab:acme/Group/acme"]; !ok {
					t.Error("the group node was not emitted; it is unconditional and does not depend on the " +
						"group containing anything")
				}
				if len(ids) != 1 {
					t.Errorf("an empty group emitted %d nodes, want exactly the group node: %v", len(ids), ids)
				}
				if len(got.Relations) != 0 {
					t.Errorf("an empty group emitted %d edges", len(got.Relations))
				}
			},
		},
	} {
		t.Run(arm.name, func(t *testing.T) {
			got, errs, gaps := runAll(arm.api())
			for name, err := range errs {
				switch {
				case arm.everyFails && err == nil:
					t.Errorf("%s survived a failure to list the group's projects", name)
				case arm.everyFails && (errors.Is(err, collect.ErrDenied) || errors.Is(err, collect.ErrPartial)):
					t.Errorf("%s reported a failure to list the group's projects as a partial read: %v",
						name, err)
				case !arm.everyFails && err != nil:
					t.Errorf("%s reported %v; the discovery's own outcome belongs to no single enumeration",
						name, err)
				}
			}
			switch {
			case arm.gaps == -1 && len(gaps) == 0:
				t.Fatal("the discovery reported no gap, so what it could not reach was truncated with " +
					"nothing saying so, which is the source provider's own behavior")
			case arm.gaps >= 0 && len(gaps) != arm.gaps:
				t.Fatalf("the project discovery reported %d gaps, want %d: %v", len(gaps), arm.gaps, gaps)
			}
			for _, gap := range gaps {
				if !strings.Contains(gap, arm.gapSays) {
					t.Errorf("the gap does not say %q: %q", arm.gapSays, gap)
				}
			}
			if arm.check != nil {
				arm.check(t, got)
			}
		})
	}
}

// deepSubgroupAPI builds a group whose subgroups nest `depth` levels, each
// carrying one project.
func deepSubgroupAPI(depth int) *fakeAPI {
	api := &fakeAPI{
		groupProjects: map[string]pages[gl.Project]{},
		subgroups:     map[string]pages[gl.Group]{},
		runnerDetails: map[int64]*gl.RunnerDetails{},
	}
	path := fixtureGroup
	for level := range depth {
		child := fmt.Sprintf("%s/level%d", path, level)
		api.subgroups[path] = pages[gl.Group]{{{ID: int64(100 + level), FullPath: child}}}
		api.groupProjects[child] = pages[gl.Project]{{{
			ID:                int64(200 + level),
			Name:              fmt.Sprintf("p%d", level),
			PathWithNamespace: child + "/p",
			Visibility:        gl.PrivateVisibility,
		}}}
		path = child
	}
	return api
}
