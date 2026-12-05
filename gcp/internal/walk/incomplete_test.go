// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/collect"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpgraph"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/walk"
)

// incomplete_test.go — WHAT THE WALK DOES WHEN AN ENUMERATION DID NOT SEE ITS
// WHOLE SCOPE, which is the one family of behavior in this package where getting
// it wrong destroys data rather than merely reporting it badly.
//
// Three outcomes reach the completeness verdict and they count equally, because
// in every one of them this run did not see all of the project: an enumeration
// that FAILED, one the provider REFUSED, and one the provider answered only IN
// PART. What separates them is the REASON, because an operator fixes them
// differently, and what they share is that a COMPLETE assertion would let the
// receiving server treat what the walk did not carry as gone.
//
// The cases are one table because they are one subject read together; the
// file they were split from carries the walk's ordinary behavior.

// TestWalkCompletenessMatrix drives the walk over a good enumeration and the
// three outcomes in every combination the verdict distinguishes. The rows that
// matter most are the ones where part of the project went unseen: a partial
// read reported as complete is what lets a server treat what this walk could
// not see as deleted.
//
// A REFUSAL is not a failure: the API answered, and it answered "not for you".
// Reporting it as a clean empty enumeration would let the walk assert COMPLETE,
// and a role revoked between two collects would then delete a whole service's
// resources with the second collect reporting success. A PARTIAL READ is about
// the provider: it answered, and said part of the answer is missing; treating it
// as clean is what lets the next full-replace collect delete a zone that was
// merely unreachable. Every enumeration being refused or partially read is an
// incomplete walk, not an error: the provider answered every time. Every
// enumeration FAILING is an error, not an empty success. The reason names the
// enumeration and keeps the causes apart, because an operator fixes a refusal by
// granting a role, a failure by looking at a service, and a partial read is
// usually the provider's and transient. A page an enumeration returned with its
// refusal or partial read still lands.
func TestWalkCompletenessMatrix(t *testing.T) {
	good := staticSub("good", gcpgraph.Result{Resources: []gcpgraph.Resource{
		{ID: "id-a", Name: "a", ResourceType: gcpgraph.ResourceTypeInstance},
	}})
	outcomeSub := func(name string, page []gcpgraph.Resource, err error) collect.Subcollector {
		return collect.Subcollector{
			Name: name,
			Run: func(context.Context, string) (gcpgraph.Result, error) {
				return gcpgraph.Result{Resources: page}, err
			},
		}
	}
	refused := func(name string) collect.Subcollector {
		return outcomeSub(name, nil, fmt.Errorf("%w: %s: forbidden", collect.ErrDenied, name))
	}
	partial := func(name string) collect.Subcollector {
		return outcomeSub(name, nil, fmt.Errorf("%w: %s: unreachable", collect.ErrPartial, name))
	}

	for _, row := range []struct {
		name string
		subs []collect.Subcollector
		// wantErrIn, when set, is what the walk's error must name; the walk must
		// then fail.
		wantErrIn    string
		wantComplete bool
		wantNodes    int
		wantReasonIn []string
	}{{
		name:         "a_clean_walk_is_complete",
		subs:         []collect.Subcollector{good},
		wantComplete: true,
		wantNodes:    1,
	}, {
		name:         "an_empty_project_is_complete_and_empty",
		subs:         []collect.Subcollector{staticSub("empty", gcpgraph.Result{})},
		wantComplete: true,
	}, {
		name:         "one_failure_is_incomplete_and_still_returns_what_was_read",
		subs:         []collect.Subcollector{good, failingSub("broken", errors.New("the backend went away"))},
		wantNodes:    1,
		wantReasonIn: []string{"broken"},
	}, {
		name:      "every_failure_is_an_error_not_an_empty_success",
		subs:      []collect.Subcollector{failingSub("one", errors.New("down")), failingSub("two", errors.New("down"))},
		wantErrIn: "every enumeration",
	}, {
		name:         "a_refused_enumeration_makes_the_walk_incomplete",
		subs:         []collect.Subcollector{good, refused("caches")},
		wantNodes:    1,
		wantReasonIn: []string{"caches", "refused"},
	}, {
		name: "a_partially_read_enumeration_makes_the_walk_incomplete",
		subs: []collect.Subcollector{good, outcomeSub("instances",
			[]gcpgraph.Resource{{ID: "id-b", Name: "b", ResourceType: gcpgraph.ResourceTypeDisk}},
			fmt.Errorf("%w: instances: the provider did not read zones/europe-west1-b", collect.ErrPartial))},
		wantNodes:    2,
		wantReasonIn: []string{"zones/europe-west1-b", "answered only in part"},
	}, {
		name: "a_refused_enumeration_keeps_what_it_already_read",
		subs: []collect.Subcollector{outcomeSub("disks",
			[]gcpgraph.Resource{{ID: "id-d", Name: "d", ResourceType: gcpgraph.ResourceTypeDisk}},
			fmt.Errorf("%w: disks: one zone refused", collect.ErrDenied))},
		wantNodes: 1,
	}, {
		name: "every_enumeration_partially_read_is_incomplete_not_an_error",
		subs: []collect.Subcollector{partial("a"), partial("b")},
	}, {
		name: "every_enumeration_refused_is_incomplete_not_an_error",
		subs: []collect.Subcollector{refused("a"), refused("b")},
	}} {
		t.Run(row.name, func(t *testing.T) {
			got, err := walk.Collector{Enumerations: fixedEnumerations(row.subs...)}.
				Walk(t.Context(), "gcp-instance", walk.Params{Project: "proj-a"}, collectorclient.ForeignContext{})
			if row.wantErrIn != "" {
				if err == nil {
					t.Fatal("a walk that read nothing at all reported success")
				}
				if !strings.Contains(err.Error(), row.wantErrIn) {
					t.Errorf("error %q does not name %q", err, row.wantErrIn)
				}
				return
			}
			if err != nil {
				t.Fatalf("the walk failed rather than reporting what it read: %v", err)
			}
			if got.Complete.IsComplete() != row.wantComplete {
				t.Fatalf("the walk asserted complete=%v, want %v (reason %q); a walk that did not "+
					"see all of the project and says it did lets the server treat the rest as deleted",
					got.Complete.IsComplete(), row.wantComplete, got.Complete.Reason())
			}
			if len(got.Nodes) != row.wantNodes {
				t.Errorf("Walk = %d nodes, want %d; a page an enumeration did read was dropped or invented",
					len(got.Nodes), row.wantNodes)
			}
			if row.wantComplete && len(got.Edges) != 0 {
				t.Errorf("Walk = %d edges from enumerations that carried none", len(got.Edges))
			}
			for _, want := range row.wantReasonIn {
				if !strings.Contains(got.Complete.Reason(), want) {
					t.Errorf("the incomplete reason does not name %q: %q", want, got.Complete.Reason())
				}
			}
		})
	}
}
