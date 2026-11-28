// SPDX-License-Identifier: Apache-2.0

package collect_test

import (
	"slices"
	"strings"
	"testing"

	gogithub "github.com/google/go-github/v68/github"

	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/collect"
	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/ghgraph"
)

// enumerations_test.go — the input classes every enumeration meets: an empty
// organization, one repository with one of everything, the archived repository
// every enumeration must skip, and the two capped reads.

// TestAnEmptyOrganizationIsCompleteAndCarriesOnlyItself. An empty read is not an
// incomplete one, and this is the row that keeps those apart: an organization
// with no repositories yields the organization node and nothing else, and the
// enumerations report no incompleteness at all.
func TestAnEmptyOrganizationIsCompleteAndCarriesOnlyItself(t *testing.T) {
	repos := &fakeRepos{}
	actions := &fakeActions{}

	for _, name := range enumerationNames(collect.API{Repos: repos, Actions: actions}) {
		got, err := runOneAllowingError(t, repos, actions, name)
		if err != nil {
			t.Errorf("%s over an empty organization reported %v; an empty read is not an "+
				"incomplete one", name, err)
		}
		if len(got.Relations) != 0 {
			t.Errorf("%s over an empty organization emitted %d edges", name, len(got.Relations))
		}
		for _, res := range got.Resources {
			if res.ResourceType != ghgraph.ResourceTypeOrganization {
				t.Errorf("%s over an empty organization emitted a %q node (%s)",
					name, res.ResourceType, res.ID)
			}
		}
	}

	// The organization node itself IS emitted, unconditionally. Without this the
	// assertions above would pass on a walk that produced nothing at all.
	got := runOne(t, repos, actions, "github-repos")
	if ids := resourceIDs(got); ids["github:acme/Organization/acme"] != ghgraph.ResourceTypeOrganization {
		t.Errorf("the organization node is missing from an empty organization's walk: %v", ids)
	}
}

// TestTheArchivedRepositoryIsSkippedByEveryEnumeration. The fixture carries one
// archived repository beside two active ones, and nothing may reach it.
func TestTheArchivedRepositoryIsSkippedByEveryEnumeration(t *testing.T) {
	repos, actions := fixtureAPI()

	for _, name := range enumerationNames(collect.API{Repos: repos, Actions: actions}) {
		got, err := runOneAllowingError(t, repos, actions, name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, res := range got.Resources {
			if strings.Contains(res.ID, "legacy") {
				t.Errorf("%s emitted %q, which belongs to the archived repository", name, res.ID)
			}
		}
		for _, rel := range got.Relations {
			if strings.Contains(rel.FromID, "legacy") || strings.Contains(rel.ToID, "legacy") {
				t.Errorf("%s emitted the edge %s -> %s, which names the archived repository",
					name, rel.FromID, rel.ToID)
			}
		}
	}

	// The known positive: the two ACTIVE repositories were emitted in the same
	// run, so this is a walk that skipped one rather than one that read nothing.
	ids := resourceIDs(runOne(t, repos, actions, "github-repos"))
	for _, want := range []string{"github:acme/Repository/acme/api", "github:acme/Repository/acme/web"} {
		if _, ok := ids[want]; !ok {
			t.Errorf("the active repository %q was not emitted either", want)
		}
	}
}

// TestOneNodeOfEveryKindCarriesItsResourceType walks the fixture organization
// and requires, for one literal id of each of the eleven kinds, a node of that
// resource type. It reads nodes only; the BELONGS_TO edges between them are the
// literal-edge table's rows.
func TestOneNodeOfEveryKindCarriesItsResourceType(t *testing.T) {
	got := walkTheFixtureOrganization(t)
	ids := resourceIDs(got)

	for id, want := range map[string]string{
		"github:acme/Organization/acme":                          ghgraph.ResourceTypeOrganization,
		"github:acme/Repository/acme/api":                        ghgraph.ResourceTypeRepository,
		"github:acme/Workflow/acme/api/.github/workflows/ci.yml": ghgraph.ResourceTypeWorkflow,
		"github:acme/WorkflowRun/acme/api/100":                   ghgraph.ResourceTypeWorkflowRun,
		"github:acme/Runner/1":                                   ghgraph.ResourceTypeRunner,
		"github:acme/Environment/acme/api/production":            ghgraph.ResourceTypeEnvironment,
		"github:acme/Deployment/acme/api/500":                    ghgraph.ResourceTypeDeployment,
		"github:acme/Secret/acme/api/repo/API_KEY":               ghgraph.ResourceTypeSecret,
		"github:acme/User/ada":                                   ghgraph.ResourceTypeUser,
		"github:acme/Team/platform":                              ghgraph.ResourceTypeTeam,
		"github:acme/Label/self-hosted":                          ghgraph.ResourceTypeLabel,
	} {
		if ids[id] != want {
			t.Errorf("%q is a %q node, want %q", id, ids[id], want)
		}
	}
}

// TestTheDisabledWorkflowIsSkipped. A workflow that is not active runs nothing.
func TestTheDisabledWorkflowIsSkipped(t *testing.T) {
	repos, actions := fixtureAPI()
	got := runOne(t, repos, actions, "github-workflows")

	ids := resourceIDs(got)
	if _, present := ids["github:acme/Workflow/acme/api/.github/workflows/old.yml"]; present {
		t.Error("the disabled workflow was emitted")
	}
	if _, present := ids["github:acme/Workflow/acme/api/.github/workflows/ci.yml"]; !present {
		t.Error("the active workflow beside it was dropped too; the assertion above is not " +
			"measuring the state filter")
	}
}

// TestTheCapsAreHonoredPerRepositoryAtEveryAdmittedValue drives the run and
// deployment caps over the enumerations themselves, at the values a collect with
// no parameters uses and at every admitted cell of the cap matrix. The refusal
// cell lives with the parameter validation, which is where the refusal happens.
//
// THE DEFAULT ROW WANTS THE LITERALS 10 AND 20, not the exported constants,
// which the code under test declares, so a coordinated change to a constant and
// its use reds here. These two numbers are the SOURCE PROVIDER'S OWN defaults, carried across as one
// of the parity decisions this module is required to reproduce: a collect with no
// parameters must land the graph a consumer already has, and a change to either
// would also falsify the README's operator-facing table and the two jsonschema
// descriptions the served tool advertises.
//
// THE CAP IS PER REPOSITORY, and the second repository is what makes that
// observable rather than asserted: its own single run is untouched by the first
// repository's cap on every row.
func TestTheCapsAreHonoredPerRepositoryAtEveryAdmittedValue(t *testing.T) {
	for _, arm := range []struct {
		name              string
		caps              collect.Caps
		runs, deployments int
	}{
		{name: "defaults", caps: collect.Caps{}, runs: 10, deployments: 20},
		{name: "one", caps: collect.Caps{MaxRuns: 1, MaxDeployments: 1}, runs: 1, deployments: 1},
		{name: "seven", caps: collect.Caps{MaxRuns: 7, MaxDeployments: 7}, runs: 7, deployments: 7},
		{name: "ninety-nine", caps: collect.Caps{MaxRuns: 99, MaxDeployments: 99}, runs: 99, deployments: 99},
		{name: "one-hundred", caps: collect.Caps{MaxRuns: 100, MaxDeployments: 100}, runs: 100, deployments: 100},
	} {
		repos, actions := fixtureAPI()
		actions.runs["acme/api"] = &gogithub.WorkflowRuns{WorkflowRuns: manyRuns(150)}
		repos.deployments["acme/api"] = manyDeployments(150)

		runs := runOneWithCaps(t, repos, actions, "github-workflow-runs", arm.caps)
		if got := countByTypeInRepo(runs, ghgraph.ResourceTypeWorkflowRun, fixtureAPIRepo); got != arm.runs {
			t.Errorf("%s: a repository with 150 runs produced %d run nodes, want %d", arm.name, got, arm.runs)
		}
		if got := countByTypeInRepo(runs, ghgraph.ResourceTypeWorkflowRun, fixtureWebRepo); got != 1 {
			t.Errorf("%s: the second repository produced %d run nodes, want its own 1 — the cap is per "+
				"repository, not per walk", arm.name, got)
		}
		deployments := runOneWithCaps(t, repos, actions, "github-deployments", arm.caps)
		if got := countByTypeInRepo(deployments, ghgraph.ResourceTypeDeployment, fixtureAPIRepo); got != arm.deployments {
			t.Errorf("%s: a repository with 150 deployments produced %d deployment nodes, want %d",
				arm.name, got, arm.deployments)
		}
	}
}

// TestEveryPaginationLoopReadsEveryPage is the 99 / 100 / 101 row over every read
// that pages: the repositories, the organization's runners, the organization's
// secrets and a repository's environments.
//
// FOUR LOOPS, NO SHARED HELPER. Each enumeration carries its own break
// condition, so each loop has its own 99/100/101 rows.
//
// EXACTLY 100 IS THE CELL THAT MATTERS. A full page is not the last page: the
// provider answers a full page with a next-page number, and a reader that stopped
// counting items would lose the whole tail of an organization with exactly one
// page of anything.
func TestEveryPaginationLoopReadsEveryPage(t *testing.T) {
	for _, reader := range []struct {
		name        string
		enumeration string
		arrange     func(repos *fakeRepos, actions *fakeActions, count int)
		emitted     func(got ghgraph.Result) int
	}{
		{
			name:        "repositories",
			enumeration: "github-repos",
			arrange: func(repos *fakeRepos, _ *fakeActions, count int) {
				repos.repos = repositoryPages(count)
			},
			// The organization node is not a repository.
			emitted: func(got ghgraph.Result) int { return len(got.Resources) - 1 },
		},
		{
			name:        "organization-runners",
			enumeration: "github-runners",
			arrange: func(_ *fakeRepos, actions *fakeActions, count int) {
				actions.orgRunners = runnerPages(count)
			},
			emitted: func(got ghgraph.Result) int {
				n := 0
				for _, res := range got.Resources {
					if res.ResourceType == ghgraph.ResourceTypeRunner && res.Metadata["repo"] == "" {
						n++
					}
				}
				return n
			},
		},
		{
			name:        "organization-secrets",
			enumeration: "github-secrets",
			arrange: func(_ *fakeRepos, actions *fakeActions, count int) {
				actions.orgSecrets = secretPages(count, "ORG_SECRET_")
			},
			emitted: func(got ghgraph.Result) int {
				n := 0
				for _, res := range got.Resources {
					if res.ResourceType == ghgraph.ResourceTypeSecret && res.Metadata["scope"] == "org" {
						n++
					}
				}
				return n
			},
		},
		{
			name:        "environments",
			enumeration: "github-environments",
			arrange: func(repos *fakeRepos, _ *fakeActions, count int) {
				repos.environments["acme/api"] = environmentPages(count)
			},
			emitted: func(got ghgraph.Result) int {
				return countByTypeInRepo(got, ghgraph.ResourceTypeEnvironment, fixtureAPIRepo)
			},
		},
	} {
		for _, count := range []int{99, 100, 101} {
			t.Run(reader.name+"-"+itoa(count), func(t *testing.T) {
				repos, actions := fixtureAPI()
				reader.arrange(repos, actions, count)

				got := runOne(t, repos, actions, reader.enumeration)
				if emitted := reader.emitted(got); emitted != count {
					t.Errorf("%d %s produced %d nodes", count, reader.name, emitted)
				}
			})
		}
	}
}

// TestSplitFullNameHandlesAValueWithNoSeparator pins what a malformed repository
// name does. It is reached only through a provider answer this collector cannot
// produce itself, so the assertion is on the request it builds rather than on a
// refusal: the request fails and the scope is recorded, which is a partial read
// rather than a silent skip.
func TestSplitFullNameHandlesAValueWithNoSeparator(t *testing.T) {
	repos, actions := fixtureAPI()
	repos.repos = pages[gogithub.Repository]{{
		{FullName: new("nameless"), Name: new("nameless")},
	}}
	actions.workflowsErr = map[string]error{"nameless/": refusal(404, "Not Found")}

	got, err := runOneAllowingError(t, repos, actions, "github-workflows")
	if err == nil {
		t.Fatal("a repository name with no separator produced no incompleteness at all")
	}
	if !strings.Contains(err.Error(), "nameless") {
		t.Errorf("the incompleteness does not name the repository it happened on: %v", err)
	}
	if len(got.Resources) != 0 {
		t.Errorf("the failed read still produced %d resources", len(got.Resources))
	}
}

// manyRuns builds n recorded runs, each with a distinct id.
func manyRuns(n int) []*gogithub.WorkflowRun {
	out := make([]*gogithub.WorkflowRun, 0, n)
	for i := range n {
		out = append(out, &gogithub.WorkflowRun{
			ID:        new(int64(1000 + i)),
			Name:      new("CI"),
			RunNumber: new(i),
			Status:    new("completed"),
			Event:     new("push"),
			Path:      new(fixtureWorkflow),
		})
	}
	return out
}

// manyDeployments builds n recorded deployments, each with a distinct id.
func manyDeployments(n int) []*gogithub.Deployment {
	out := make([]*gogithub.Deployment, 0, n)
	for i := range n {
		out = append(out, &gogithub.Deployment{
			ID:          new(int64(2000 + i)),
			Environment: new(fixtureEnvironment),
			Ref:         new("main"),
		})
	}
	return out
}

// repositoryPages builds n repositories split into pages of 100, which is what
// the provider does.
func repositoryPages(n int) pages[gogithub.Repository] {
	var all []*gogithub.Repository
	for i := range n {
		name := "acme/repo-" + itoa(i)
		all = append(all, &gogithub.Repository{
			FullName: new(name),
			Name:     new("repo-" + itoa(i)),
		})
	}
	return chunk(all, 100)
}

// runnerPages builds n runners split into pages of 100.
func runnerPages(n int) pages[gogithub.Runner] {
	var all []*gogithub.Runner
	for i := range n {
		all = append(all, &gogithub.Runner{
			ID:     new(int64(100 + i)),
			Name:   new("runner-" + itoa(i)),
			Status: new("online"),
		})
	}
	return chunk(all, 100)
}

// chunk splits a recorded answer into provider-sized pages.
func chunk[T any](all []*T, size int) pages[T] {
	var out pages[T]
	for start := 0; start < len(all); start += size {
		out = append(out, slices.Clone(all[start:min(start+size, len(all))]))
	}
	return out
}

// itoa avoids a strconv import in a file that needs it for nothing else.
func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var digits []byte
	for i > 0 {
		digits = append([]byte{byte('0' + i%10)}, digits...)
		i /= 10
	}
	return string(digits)
}

// secretPages builds n recorded secrets split into pages of 100.
func secretPages(n int, prefix string) pages[gogithub.Secret] {
	var all []*gogithub.Secret
	for i := range n {
		all = append(all, &gogithub.Secret{Name: prefix + itoa(i), Visibility: "all"})
	}
	return chunk(all, 100)
}

// environmentPages builds n recorded environments split into pages of 100.
func environmentPages(n int) pages[gogithub.Environment] {
	var all []*gogithub.Environment
	for i := range n {
		all = append(all, &gogithub.Environment{
			ID:   new(int64(2000 + i)),
			Name: new("env-" + itoa(i)),
		})
	}
	return chunk(all, 100)
}
