// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/walk"
)

// params_test.go — the collect id and the one parameter, refused loudly.

// TestTheCollectIDIsValidatedBeforeAnythingIsRead holds the validator's refusals
// beside its acceptances, in one table over one offline collector.
//
// THE ID IS THE WORKSPACE AND ALSO THE GRAPH, so a malformed one passed through
// would reach the caller as six per-enumeration failures, or worse as a walk
// that matched nothing and looked like an empty workspace.
//
// A VALID ID FAILS LATER, ON THE CREDENTIAL, which is the observable that it
// passed: the credential is read after the id is validated and before any
// request, and both halves are empty for the whole table. The same rows show an
// omitted max_concurrency is accepted, since it is resolved between the two.
func TestTheCollectIDIsValidatedBeforeAnythingIsRead(t *testing.T) {
	t.Setenv("BITBUCKET_USERNAME", "")
	t.Setenv("BITBUCKET_APP_PASSWORD", "")

	for _, arm := range []struct {
		id     string
		names  []string
		forbid []string
		why    string
	}{
		{id: "", names: []string{"--graph-name", "workspace", "no environment variable", "no parameter", "fall back"},
			why: "an empty id has nothing to quote, so the message names what the id IS and that " +
				"this collector reads no variable and takes no parameter naming a workspace"},
		{id: "   ", names: []string{"--graph-name", "workspace"},
			why: "whitespace trims to empty and takes the same arm"},
		{id: "acme/api", names: []string{"acme/api", "'/'"},
			why: "a repository path is the most likely wrong value and the message says so"},
		{id: "https://bitbucket.org/acme", names: []string{"https://bitbucket.org/acme"},
			why: "a URL quotes what was sent"},
		{id: "ACME", names: []string{"ACME"},
			why: "a workspace id is lower-case"},
		{id: "-acme", names: []string{"-acme", "hyphen"},
			why: "a leading hyphen is refused by its own arm"},
		{id: "acme-", names: []string{"acme-", "hyphen"},
			why: "and so is a trailing one"},
		{id: strings.Repeat("a", 63), names: []string{"63", "62"},
			why: "an over-length id names both the length and the bound"},
		{id: "acme", names: []string{"BITBUCKET_USERNAME"}, forbid: []string{"workspace id"},
			why: "a valid id reaches the credential read"},
		{id: "acme-team", names: []string{"BITBUCKET_USERNAME"}, forbid: []string{"workspace id"},
			why: "an inner hyphen is valid"},
		{id: "acme_team", names: []string{"BITBUCKET_USERNAME"}, forbid: []string{"workspace id"},
			why: "an underscore is valid"},
		{id: "a", names: []string{"BITBUCKET_USERNAME"}, forbid: []string{"workspace id"},
			why: "one character is valid"},
		{id: "acme1", names: []string{"BITBUCKET_USERNAME"}, forbid: []string{"workspace id"},
			why: "a digit is valid"},
	} {
		_, err := offline(t).Walk(context.Background(), arm.id, walk.Params{},
			collectorclient.ForeignContext{})
		if err == nil {
			t.Errorf("the walk of %q returned no error with no credential set; %s", arm.id, arm.why)
			continue
		}
		for _, want := range arm.names {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("the walk of %q failed without naming %q (%s): %v", arm.id, want, arm.why, err)
			}
		}
		for _, forbidden := range arm.forbid {
			if strings.Contains(err.Error(), forbidden) {
				t.Errorf("the valid workspace %q was refused by the validator (%s): %v", arm.id, arm.why, err)
			}
		}
	}
}

// TestMaxConcurrencyIsRefusedOutsideItsBounds, naming the parameter, the value
// and the bound. The zero row's refusal offers the default an omitted bound takes,
// and the oversized row names the ceiling it applied, each formatted from the
// exported constant the README gate compares against the parameter table.
func TestMaxConcurrencyIsRefusedOutsideItsBounds(t *testing.T) {
	for _, arm := range []struct {
		value int
		names []string
	}{
		{value: 0, names: []string{"max_concurrency", "0", "at least 1",
			fmt.Sprintf("this collector's default of %d", walk.DefaultConcurrency)}},
		{value: -1, names: []string{"max_concurrency", "-1", "at least 1"}},
		{value: walk.ConcurrencyCeiling + 1, names: []string{"max_concurrency", "33",
			fmt.Sprintf("above the maximum of %d", walk.ConcurrencyCeiling)}},
		{value: 500, names: []string{"max_concurrency", "500", "32"}},
	} {
		value := arm.value
		_, err := offline(t).Walk(context.Background(), "acme",
			walk.Params{MaxConcurrency: &value}, collectorclient.ForeignContext{})
		if err == nil {
			t.Errorf("max_concurrency %d was accepted", arm.value)
			continue
		}
		for _, want := range arm.names {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("the refusal of %d does not name %q: %v", arm.value, want, err)
			}
		}
	}
}
