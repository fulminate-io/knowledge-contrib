// SPDX-License-Identifier: Apache-2.0

package collect_test

import (
	"strings"
	"testing"
)

// variables_path_test.go — THE TWO REPOSITORY-SCOPE LISTING PATHS, PINNED IN
// BOTH SPELLINGS.
//
// A DEFECT FOUND LIVE, AND THE REASON THE REST OF THIS SUITE COULD NOT SEE IT.
// The repository-scope variables read was composed with `pipelines-config`, the
// spelling its workspace-scope sibling and both runner reads use. Bitbucket
// serves the repository-scope VARIABLES listing only at `pipelines_config`, so
// every repository-scope variable in every workspace was missing from every
// graph this collector ever produced — and the collect reported success, because
// a 404 on a listing was read as a scope with nothing in it.
//
// EVERY OTHER TEST IN THIS PACKAGE AGREED WITH THE DEFECT BY CONSTRUCTION. The
// fixture was keyed on the module's own path strings, so the declaration and the
// recorded provider were the same claim written twice; the parity floor counted
// Variable as a covered resource type off a walk whose repository scope had
// silently answered nothing. A row that asserts a node exists cannot catch this.
// The two rows below assert the REQUESTS: which URL the walk asked for, and
// which one it must never ask for.
//
// THE PAIR IS THE POINT. A row pinning only the variables spelling would pass
// for a change that rewrote every `pipelines-config` in the module to
// `pipelines_config`, which would break the runners read that measurably needs
// the hyphen. The asymmetry is Bitbucket's own; each row is the other's control.

// TestTheRepositoryScopeListingsAreReadAtTheirOwnSpelling holds the pair, one
// row per enumeration. Each asserts the URL the walk asked for, the spelling it
// must never ask for, and the node that landed, without which the two request
// assertions would hold for a walk that read the right URL and dropped what it
// returned. The fixture serves each listing at its own spelling and answers 404
// at the other, exactly as the provider does: the same credential in the same
// run read `pipelines-config/runners` at 200 and `pipelines_config/runners` at
// 404, so the fix is one path rather than a normalization.
func TestTheRepositoryScopeListingsAreReadAtTheirOwnSpelling(t *testing.T) {
	for _, tc := range []struct {
		enumeration string
		served      string
		from, to    string
		landed      []string
		refusedWhy  string
	}{
		{enumeration: "bitbucket-variables", served: repoVariablesPath(fixtureAPIRepo),
			from: variablesSegment, to: wrongVariablesSegment,
			landed: []string{
				"bitbucket:acme/Variable/repository/api/API_KEY",
				"bitbucket:acme/Variable/repository/api/DEPLOY_KEY",
			},
			refusedWhy: "the hyphen is the RUNNERS spelling, and reading the variables through it is why no " +
				"repository-scope variable ever reached the graph"},
		{enumeration: "bitbucket-runners", served: repoRunnersPath(fixtureAPIRepo),
			from: runnersSegment, to: wrongRunnersSegment,
			landed: []string{"bitbucket:acme/Runner/{runner-api}"},
			refusedWhy: "normalizing every path segment to the underscore would fix the variables read and " +
				"break this one"},
	} {
		t.Run(tc.enumeration, func(t *testing.T) {
			fixture := newFixture(t)
			got, err := runOne(t, fixture, tc.enumeration)
			if err != nil {
				t.Fatalf("the %s enumeration over the recorded workspace: %v", tc.enumeration, err)
			}
			refused := replaceSegment(tc.served, tc.from, tc.to)
			if fixture.requests(tc.served) == 0 {
				t.Errorf("the walk never requested %q, which is the only path Bitbucket serves this listing at", tc.served)
			}
			if n := fixture.requests(refused); n != 0 {
				t.Errorf("the walk requested %q %d times. Bitbucket answers that path 404: %s", refused, n, tc.refusedWhy)
			}
			for _, id := range tc.landed {
				if _, ok := resourceIDs(got)[id]; !ok {
					t.Errorf("the repository-scope node %q is missing from the walk", id)
				}
			}
		})
	}
}

// replaceSegment swaps one path segment for another, so a row can name the
// spelling the walk must NOT ask for without writing the whole URL out twice and
// letting the two drift.
func replaceSegment(path, from, to string) string {
	return strings.Replace(path, "/"+from+"/", "/"+to+"/", 1)
}
