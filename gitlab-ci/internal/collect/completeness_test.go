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

// completeness_test.go — EVERY READ OUTCOME REACHES THE VERDICT TRUTHFULLY.
//
// This is the file that proves the one place this collector does NOT reproduce
// the source provider's behavior. That provider logs a refused or failed
// per-project read and continues with its walk still asserting COMPLETE, at
// sixteen separate sites — two of them at DEBUG, which is invisible at default
// verbosity, so the work they dropped is reported nowhere at all. A complete walk
// is what lets the receiving server treat everything the walk did not carry as
// gone, so a token that lost a membership between two collects would silently
// delete what it could no longer read, and the collect would report success.
//
// Every row asserts BOTH the verdict and the reason text, and what the
// enumeration kept as well as what it lost.

// providerRefusalMessage is the message the recorded refusal carries. It is a
// distinctive string so an assertion that it reached the reason cannot pass on
// some other part of the text.
const providerRefusalMessage = "insufficient_scope"

// TestAFailedReadIsReportedAndKeepsWhatItRead injects one read failure per row,
// runs the one enumeration that makes the read, and asserts the error's classes,
// the reason text, the nodes that must survive and, per row, what is lost.
//
// THE FIRST ROW IS THE ONE THE COMPLETENESS FIX RESTS ON: the exact input class
// where the source provider is wrong. The baseline every row here is read against,
// an unmodified fixture that reads clean, is the first row of the shared
// discovery's table in discovery_completeness_test.go.
func TestAFailedReadIsReportedAndKeepsWhatItRead(t *testing.T) {
	const pipeline = "gitlab:acme/Pipeline/acme/api/main"
	const runner = "gitlab:acme/Runner/1"

	for _, arm := range []struct {
		name        string
		inject      func(api *fakeAPI)
		enumeration string
		sentinels   []error
		reason      []string
		survive     []string
		check       func(t *testing.T, got glgraph.Result, err error)
	}{
		{
			name: "variables-refused",
			inject: func(api *fakeAPI) {
				api.projectVarErr = map[int64]error{apiID: refusal(http.StatusForbidden, providerRefusalMessage)}
			},
			enumeration: "gitlab-variables",
			sentinels:   []error{collect.ErrDenied},
			// THE PROVIDER'S OWN MESSAGE REACHES THE REASON, and this is the
			// assertion that keeps the whole suite honest about reason TEXT rather
			// than only about verdicts.
			reason: []string{"gitlab-variables", apiPath, providerRefusalMessage},
			// THE GROUP'S OWN VARIABLES ARE STILL EMITTED. A refusal on one scope
			// may not cost the operator the scopes that answered.
			survive: []string{"gitlab:acme/Variable/acme/GROUP_DEPLOY_TOKEN"},
			check: func(t *testing.T, _ glgraph.Result, err error) {
				// The SDK's error renders the request and its own message; an error
				// fixture whose request is incomplete makes that rendering PANIC, fmt
				// recovers, and every reason a test reads carries a marker where the
				// message belongs, so a regression in how this module wraps the
				// provider's error would be invisible behind it.
				if strings.Contains(err.Error(), "PANIC=") {
					t.Errorf("the reason carries a panic marker where the provider's message belongs, so no "+
						"test here has seen what an operator will read: %v", err)
				}
			},
		},
		{
			name: "environments-not-answered",
			inject: func(api *fakeAPI) {
				api.environmentsErr = map[int64]error{apiID: refusal(http.StatusNotFound, "404 Not Found")}
			},
			enumeration: "gitlab-environments",
			sentinels:   []error{collect.ErrPartial},
			reason:      []string{apiPath},
			// The protection rules of the same project were a SEPARATE call and
			// still answered, so they are still emitted.
			survive: []string{"gitlab:acme/ProtectionRule/acme/api/production"},
		},
		{
			// A read whose FIRST page succeeded and whose second failed keeps the
			// first. DISCARDING IT WOULD BE THE LARGER LOSS: a group commonly
			// answers one page and then rate-limits or drops a connection.
			name: "partial-pagination",
			inject: func(api *fakeAPI) {
				api.environments[apiID] = pages[gl.Environment]{
					{{ID: 10, Name: "production", State: "available"}},
					{{ID: 12, Name: "review", State: "available"}},
				}
				api.failAfterPage = map[string]int64{fmt.Sprintf("environments:%d", apiID): 1}
			},
			enumeration: "gitlab-environments",
			survive:     []string{"gitlab:acme/Environment/acme/api/production"},
			check: func(t *testing.T, got glgraph.Result, _ error) {
				if _, ok := resourceIDs(got)["gitlab:acme/Environment/acme/api/review"]; ok {
					t.Error("the page that failed was returned anyway; this row is not measuring a partial read")
				}
			},
		},
		{
			// THE SOURCE PROVIDER DROPS THE NODE TOO, so a project with a broken
			// definition looks there like a project with none. Here the node is kept,
			// its two derived metadata keys are OMITTED rather than written as zero,
			// and the walk says what it could not understand.
			name: "definition-does-not-parse",
			inject: func(api *fakeAPI) {
				api.files["1/.gitlab-ci.yml"] = encodedFile("build:\n  script:\n   - echo\n\t- tab is not YAML\n")
			},
			enumeration: "gitlab-pipelines",
			sentinels:   []error{collect.ErrPartial},
			reason:      []string{apiPath},
			survive:     []string{pipeline},
			check: func(t *testing.T, got glgraph.Result, _ error) {
				res, _ := resourceByID(got, pipeline)
				if res.Content == "" {
					t.Error("the pipeline node carries no content; the document was read and it is what the " +
						"node is for")
				}
				for _, key := range []string{"job_count", "has_stages"} {
					if _, present := res.Metadata[key]; present {
						t.Errorf("the pipeline node declares %q from a document that did not parse; this "+
							"collector did not learn it and a zero would read as a fact", key)
					}
				}
				for _, rel := range got.Relations {
					if rel.FromID == pipeline && rel.Type != glgraph.EdgeBelongsTo {
						t.Errorf("a %s edge survived a definition that did not parse: %s -> %s",
							rel.Type, rel.FromID, rel.ToID)
					}
				}
			},
		},
		{
			// The source provider reports this one at DEBUG and returns, so at
			// default verbosity a runner's whole tag set disappears with no signal.
			name: "runner-detail-refused",
			inject: func(api *fakeAPI) {
				api.runnerDetailsErr = map[int64]error{1: refusal(http.StatusForbidden, "403 Forbidden")}
			},
			enumeration: "gitlab-runners",
			reason:      []string{"runner 1"},
			survive:     []string{runner},
			check: func(t *testing.T, got glgraph.Result, _ error) {
				if !hasRelation(got, runner, "gitlab:acme/Group/acme", glgraph.EdgeBelongsTo) {
					t.Error("the runner lost its parent edge too; the node and the edge are emitted before " +
						"the detail read, so a detail failure costs the tags and nothing else")
				}
				for _, rel := range got.Relations {
					if rel.FromID == runner && rel.Type == glgraph.EdgeHasLabel {
						t.Errorf("a HAS_LABEL edge survived a detail read that failed: %s -> %s",
							rel.FromID, rel.ToID)
					}
				}
				// The known positive: the OTHER runners still have their tags, so
				// this is one runner's loss rather than the enumeration's.
				if !hasRelation(got, "gitlab:acme/Runner/2", "gitlab:acme/RunnerTag/docker", glgraph.EdgeHasLabel) {
					t.Error("the other runners lost their tags too")
				}
			},
		},
		{
			// The second DEBUG-level swallow in the source provider.
			name: "protected-environments-refused",
			inject: func(api *fakeAPI) {
				api.protectedEnvsErr = map[int64]error{apiID: refusal(http.StatusForbidden, "403 Forbidden")}
			},
			enumeration: "gitlab-environments",
			reason:      []string{"protected environments"},
			survive:     []string{"gitlab:acme/Environment/acme/api/production"},
			check: func(t *testing.T, got glgraph.Result, _ error) {
				if countByType(got, glgraph.ResourceTypeProtectionRule) != 0 {
					t.Error("a protection rule survived a read that failed")
				}
			},
		},
		{
			// The run was enumerated and only its contents were unreadable.
			name: "job-listing-failed",
			inject: func(api *fakeAPI) {
				api.jobsErr = map[string]error{"1/100": refusal(http.StatusInternalServerError, "500")}
			},
			enumeration: "gitlab-pipeline-runs",
			reason:      []string{"pipeline run 100"},
			survive:     []string{"gitlab:acme/PipelineRun/acme/api/100"},
			check: func(t *testing.T, got glgraph.Result, _ error) {
				if countByType(got, glgraph.ResourceTypeJob) != 0 {
					t.Error("a job survived a listing that failed")
				}
			},
		},
		{
			// An enumeration refused one project and unable to reach another has two
			// different things wrong with it, and an operator fixes them differently.
			name: "both-classes",
			inject: func(api *fakeAPI) {
				api.projectVarErr = map[int64]error{
					apiID: refusal(http.StatusForbidden, "403 Forbidden"),
					webID: refusal(http.StatusInternalServerError, "500 Server Error"),
				}
			},
			enumeration: "gitlab-variables",
			sentinels:   []error{collect.ErrDenied, collect.ErrPartial},
			reason:      []string{apiPath, webPath},
		},
	} {
		t.Run(arm.name, func(t *testing.T) {
			api := fixtureAPI()
			arm.inject(api)

			got, err := runOneAllowingError(t, api, arm.enumeration)
			if err == nil {
				t.Fatalf("the failed read produced a clean result from %s. That is the source provider's "+
					"defect: a walk that could not look asserts it saw everything", arm.enumeration)
			}
			for _, sentinel := range arm.sentinels {
				if !errors.Is(err, sentinel) {
					t.Errorf("the error is not classified as %v: %v", sentinel, err)
				}
			}
			for _, want := range arm.reason {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the reason does not name %q: %v", want, err)
				}
			}
			ids := resourceIDs(got)
			for _, want := range arm.survive {
				if _, ok := ids[want]; !ok {
					t.Fatalf("%q was dropped along with the read that failed", want)
				}
			}
			if arm.check != nil {
				arm.check(t, got, err)
			}
		})
	}
}
