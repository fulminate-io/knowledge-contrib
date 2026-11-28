// SPDX-License-Identifier: Apache-2.0

package collect_test

import (
	"errors"
	"strings"
	"testing"

	gogithub "github.com/google/go-github/v68/github"

	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/collect"
	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/ghgraph"
)

// completeness_test.go — EVERY READ OUTCOME REACHES THE VERDICT TRUTHFULLY.
//
// This is the file that proves the one place this collector does NOT reproduce
// the source provider's behavior. That provider logs a refused or failed
// per-repository read and continues with its walk still asserting COMPLETE, at
// nine separate sites. A complete walk is what lets the receiving server treat
// everything the walk did not carry as gone, so a token that lost a scope between
// two collects would silently delete what it could no longer read, and the
// collect would report success.
//
// Every row asserts BOTH the verdict and the reason text.

// TestAFailureListingTheRepositoriesFailsTheWholeEnumeration is the arm that is
// NOT a partial read. Six enumerations start from that listing, so a walk that
// could not read it never found out what the organization contains.
func TestAFailureListingTheRepositoriesFailsTheWholeEnumeration(t *testing.T) {
	repos, actions := fixtureAPI()
	repos.reposErr = refusal(500, "Server Error")

	for _, name := range enumerationNames(collect.API{Repos: repos, Actions: actions}) {
		got, err := runOneAllowingError(t, repos, actions, name)
		if err == nil {
			t.Errorf("%s survived a failure to list the organization's repositories", name)
			continue
		}
		if errors.Is(err, collect.ErrDenied) || errors.Is(err, collect.ErrPartial) {
			t.Errorf("%s reported a failure to list the repositories as a partial read: %v", name, err)
		}
		// NOTHING REPOSITORY-SCOPED SURVIVES, which is the observable half. The
		// ORGANIZATION-scoped reads are a different matter: two enumerations read
		// the organization's own runners and secrets before they ever ask for the
		// repository list, so what they had already read is still returned — and
		// the walk discards it anyway, because a hard error keeps none of an
		// enumeration's output.
		for _, res := range got.Resources {
			if res.ResourceType == ghgraph.ResourceTypeRepository || res.Metadata["repo"] != "" {
				t.Errorf("%s emitted the repository-scoped node %q from a walk that could not list "+
					"repositories", name, res.ID)
			}
		}
	}
}

// TestEveryPerScopeReadFailureReachesTheVerdict is the per-SITE row, and it is
// the one the rows above do not imply.
//
// THE AXIS IS THE CARRIERS, NOT THE OUTCOME KINDS. The rows above cover five
// OUTCOMES — refused, not-returned, partial, failed, empty — and each one happens
// to be driven through whichever enumeration was convenient. But the requirement
// constrains a STATE: the walk's completeness assertion must reflect EVERY read
// that failed. So the axis is every place a failure is recorded, and there are
// ten of them across seven enumerations. Measured on this tree before this row
// existed: five of the ten could have their record call replaced with `_ = err`
// and the whole module stayed green — including the deployments and runners
// reads, which are exactly the inventory the fix exists to stop the server
// deleting.
//
// EACH ARM ASSERTS THE VERDICT AND THE REASON. A walk that reported itself
// incomplete without naming what it missed sends an operator looking through
// seven enumerations for a repository it will not name.
//
// THE OUTCOME ROWS RIDE THE SAME TABLE: the refused repository secrets the
// completeness fix rests on (the exact input class where the source provider is
// wrong), the environments read the provider does not return (which the source
// provider swallows with no log at all on its environment-secrets path), a page
// after the first failing (DISCARDING THE PAGE ALREADY READ WOULD BE THE LARGER
// LOSS), a workflow definition that cannot be read (the one read whose failure
// costs edges rather than nodes), and two classes at once, which an operator
// fixes differently.
func TestEveryPerScopeReadFailureReachesTheVerdict(t *testing.T) {
	for _, row := range []struct {
		name        string
		enumeration string
		// arrange installs one scope's failure on the recorded provider.
		arrange func(*fakeRepos, *fakeActions)
		// sentinels are the classes this failure must be reported as.
		sentinels []error
		// names is what the reason must carry: the enumeration and the scope.
		names []string
		// kept are node ids the enumeration must still return.
		kept []string
		// dropped are node ids the failed read must not return.
		dropped []string
		// absentEdge is an edge type the failed read must not return.
		absentEdge string
		// readsNothingElse marks a row whose failed scope is everything the
		// enumeration reads in this fixture, so it returns nothing.
		readsNothingElse bool
	}{
		{
			name:        "a repository's deployments are refused",
			enumeration: "github-deployments",
			arrange: func(repos *fakeRepos, _ *fakeActions) {
				repos.deploymentsErr = map[string]error{
					"acme/web": refusal(403, "Resource not accessible by personal access token"),
				}
			},
			sentinels: []error{collect.ErrDenied},
			names:     []string{"github-deployments", "acme/web"},
		},
		{
			name:        "the organization's runners are refused",
			enumeration: "github-runners",
			arrange: func(_ *fakeRepos, actions *fakeActions) {
				actions.orgRunnersErr = refusal(403, "Must have admin rights to Repository")
			},
			sentinels: []error{collect.ErrDenied},
			names:     []string{"github-runners", "the organization's runners"},
		},
		{
			name:        "a repository's runners are refused",
			enumeration: "github-runners",
			arrange: func(_ *fakeRepos, actions *fakeActions) {
				actions.repoRunnersErr = map[string]error{
					"acme/api": refusal(403, "Resource not accessible"),
				}
			},
			sentinels: []error{collect.ErrDenied},
			names:     []string{"github-runners", "acme/api"},
		},
		{
			name:        "the organization's secrets are refused",
			enumeration: "github-secrets",
			arrange: func(_ *fakeRepos, actions *fakeActions) {
				actions.orgSecretsErr = refusal(403, "Resource not accessible")
			},
			sentinels: []error{collect.ErrDenied},
			names:     []string{"github-secrets", "the organization's secrets"},
		},
		{
			name:        "a repository's workflow runs fail",
			enumeration: "github-workflow-runs",
			arrange: func(_ *fakeRepos, actions *fakeActions) {
				actions.runsErr = map[string]error{"acme/api": refusal(500, "Server Error")}
			},
			sentinels: []error{collect.ErrPartial},
			names:     []string{"github-workflow-runs", "acme/api"},
		},
		{
			name:        "a repository's secrets are refused",
			enumeration: "github-secrets",
			arrange: func(_ *fakeRepos, actions *fakeActions) {
				actions.repoSecretsErr = map[string]error{
					"acme/web": refusal(403, "Resource not accessible by personal access token"),
				}
			},
			sentinels: []error{collect.ErrDenied},
			names:     []string{"github-secrets", "acme/web"},
			kept:      []string{"github:acme/Secret/acme/api/repo/API_KEY", "github:acme/Secret/org/ORG_TOKEN"},
		},
		{
			name:        "a repository's environments are not returned to the environments enumeration",
			enumeration: "github-environments",
			arrange: func(repos *fakeRepos, _ *fakeActions) {
				repos.environmentsErr = map[string]error{"acme/api": refusal(404, "Not Found")}
			},
			sentinels: []error{collect.ErrPartial},
			names:     []string{"acme/api"},
			// acme/web carries no environment in this fixture.
			readsNothingElse: true,
		},
		{
			name:        "a repository's environments are not returned to the secrets enumeration",
			enumeration: "github-secrets",
			arrange: func(repos *fakeRepos, _ *fakeActions) {
				repos.environmentsErr = map[string]error{"acme/api": refusal(404, "Not Found")}
			},
			sentinels: []error{collect.ErrPartial},
			names:     []string{"acme/api"},
			kept:      []string{"github:acme/Secret/org/ORG_TOKEN"},
		},
		{
			name:        "a page of workflows after the first fails",
			enumeration: "github-workflows",
			arrange: func(_ *fakeRepos, actions *fakeActions) {
				actions.workflows["acme/api"] = pages[gogithub.Workflow]{
					{{Name: new("CI"), Path: new(fixtureWorkflow), State: new("active")}},
					{{Name: new("Release"), Path: new(".github/workflows/release.yml"), State: new("active")}},
				}
				actions.workflowsFailAfter = map[string]int{"acme/api": 1}
			},
			kept:    []string{"github:acme/Workflow/acme/api/.github/workflows/ci.yml"},
			dropped: []string{"github:acme/Workflow/acme/api/.github/workflows/release.yml"},
		},
		{
			name:        "a workflow definition cannot be read",
			enumeration: "github-workflows",
			arrange: func(repos *fakeRepos, _ *fakeActions) {
				repos.contentsErr = map[string]error{
					"acme/api/" + fixtureWorkflow: refusal(404, "Not Found"),
				}
			},
			names: []string{fixtureWorkflow},
			// The workflow NODE is still emitted: it was enumerated, and only its
			// text was unreadable. The edges its text declares are what is gone.
			kept:       []string{"github:acme/Workflow/acme/api/.github/workflows/ci.yml"},
			absentEdge: ghgraph.EdgeUsesSecret,
		},
		{
			name:        "one repository's secrets are refused and another's fail",
			enumeration: "github-secrets",
			arrange: func(_ *fakeRepos, actions *fakeActions) {
				actions.repoSecretsErr = map[string]error{
					"acme/api": refusal(403, "Resource not accessible"),
					"acme/web": refusal(500, "Server Error"),
				}
			},
			sentinels: []error{collect.ErrDenied, collect.ErrPartial},
			names:     []string{"acme/api", "acme/web"},
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			repos, actions := fixtureAPI()
			row.arrange(repos, actions)

			got, err := runOneAllowingError(t, repos, actions, row.enumeration)
			if err == nil {
				t.Fatalf("%s reported a clean read. The walk then asserts it enumerated the whole "+
					"organization, and the receiving server treats what this read could not see "+
					"as deleted", row.enumeration)
			}
			for _, sentinel := range row.sentinels {
				if !errors.Is(err, sentinel) {
					t.Errorf("the failure was not classified as %v: %v", sentinel, err)
				}
			}
			for _, want := range row.names {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the reason does not name %q: %v", want, err)
				}
			}
			// EVERYTHING ELSE THE ENUMERATION READ IS STILL RETURNED. A failure on
			// one scope may not cost the operator the scopes that answered, and an
			// enumeration that returned nothing would satisfy the assertions above
			// while being a far worse outcome.
			if !row.readsNothingElse && len(got.Resources) == 0 && len(got.Relations) == 0 {
				t.Errorf("%s returned nothing at all; one scope's failure discarded every scope "+
					"that answered", row.enumeration)
			}
			ids := resourceIDs(got)
			for _, want := range row.kept {
				if _, ok := ids[want]; !ok {
					t.Errorf("the failure dropped %q, which was readable", want)
				}
			}
			for _, banned := range row.dropped {
				if _, ok := ids[banned]; ok {
					t.Errorf("%q was returned from the read that failed; this row is not measuring a "+
						"partial read", banned)
				}
			}
			for _, rel := range got.Relations {
				if row.absentEdge != "" && rel.Type == row.absentEdge {
					t.Errorf("a %s edge survived the read that failed: %s -> %s",
						rel.Type, rel.FromID, rel.ToID)
				}
			}
		})
	}
}
