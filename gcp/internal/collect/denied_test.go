// SPDX-License-Identifier: Apache-2.0

package collect_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"google.golang.org/api/googleapi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/collect"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpgraph"
)

// denied_test.go — A DENIED ENUMERATION IS NOT AN EMPTY ONE.
//
// The distinction is the whole subject of this file, and getting it wrong is a
// data-loss defect rather than a cosmetic one.
//
// "This project has no caches" and "I was not allowed to look for caches" are
// both an empty list. If the walk cannot tell them apart it asserts a COMPLETE
// walk in both cases, and a complete walk is what lets the receiving server
// treat everything the walk did not carry as gone. So a role revoked between two
// collects would delete a whole service's resources from the graph, and the
// second collect would report success.
//
// The denial therefore travels back as a distinguishable value: the enumeration
// does not fail — every other enumeration still runs and the collect still
// succeeds — but the walk that contains it is INCOMPLETE and says which
// enumeration was refused.

// TestRunClassifiesEveryListOutcome holds one row per (page, error) pair the
// lister can return, and checks the class Run gives it, how much of the page Run
// keeps, and what the error names.
//
// An empty page is not an error: it is what a project with none of that
// resource looks like, the first real run of any collector, and the same-run
// control for the denial rows. A denial on either transport is ErrDenied and
// carries the enumeration's name. A real failure is neither a denial nor a
// partial read, or a transport outage would be reported as a permissions
// problem and an operator would go looking at roles; without those rows an
// implementation that swallowed every error, or classified every error as a
// denial, would pass the denial rows.
//
// THE PAGE IS KEPT ON A PARTIAL READ AND ON A DENIAL, AND DROPPED ON A HARD
// FAILURE. Every one of the five channels a partial read arrives on is a
// PER-SCOPE signal: an aggregated list reports one unreachable zone or refuses
// one scope out of dozens, and discarding the page would cost every OTHER
// scope's resources, a larger loss than the one being reported. A hard failure
// is not a partial answer and its page is not trustworthy; without that row an
// implementation that returned its page on every error arm would pass the two
// retention rows.
func TestRunClassifiesEveryListOutcome(t *testing.T) {
	const (
		none    = "none"
		denied  = "denied"
		partial = "partial"
		other   = "other"
	)
	for _, tc := range []struct {
		name      string
		page      []string
		err       error
		wantClass string
		wantKept  int
		wantIn    []string
	}{
		{name: "every_listed_item", page: []string{"a", "b"}, wantClass: none, wantKept: 2},
		{name: "an_empty_page", wantClass: none},
		{name: "plain_failure", err: errors.New("the network went away"), wantClass: other},
		{name: "grpc_unavailable", err: status.Error(codes.Unavailable, "backend down"), wantClass: other},
		{name: "rest_500", err: &googleapi.Error{Code: 500}, wantClass: other},
		{name: "a_page_with_a_hard_failure", page: []string{"a", "b"},
			err: errors.New("the transport went away"), wantClass: other},
		{name: "grpc_permission_denied", err: status.Error(codes.PermissionDenied, "denied"), wantClass: denied},
		{name: "grpc_unauthenticated", err: status.Error(codes.Unauthenticated, "no credential"), wantClass: denied},
		{name: "rest_403", err: &googleapi.Error{Code: 403, Message: "forbidden"}, wantClass: denied},
		{name: "rest_401", err: &googleapi.Error{Code: 401, Message: "unauthorized"}, wantClass: denied},
		{name: "a_page_with_a_denial", page: []string{"a"},
			err: status.Error(codes.PermissionDenied, "one zone refused"), wantClass: denied, wantKept: 1},
		{name: "a_page_with_a_partial_read", page: []string{"a", "b"},
			err:       fmt.Errorf("%w: the provider did not read zones/europe-west1-b", collect.ErrPartial),
			wantClass: partial, wantKept: 2, wantIn: []string{"zones/europe-west1-b"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sub := collect.New("test-enum",
				func(context.Context, string) ([]string, error) { return tc.page, tc.err },
				okConverter)
			if sub.Name != "test-enum" {
				t.Errorf("Name: got %q", sub.Name)
			}
			got, err := sub.Run(t.Context(), "proj-a")

			switch tc.wantClass {
			case none:
				if err != nil {
					t.Fatalf("an enumeration that read its whole scope reported %v", err)
				}
			case denied:
				if err == nil {
					t.Fatal("a denied enumeration returned no signal at all; it is indistinguishable " +
						"from a project that genuinely has none of that resource")
				}
				if !errors.Is(err, collect.ErrDenied) {
					t.Fatalf("a denied enumeration returned %v, which does not classify as a denial", err)
				}
			case partial:
				if !errors.Is(err, collect.ErrPartial) {
					t.Fatalf("the partial read did not classify as one: %v", err)
				}
			case other:
				if err == nil {
					t.Fatal("the enumeration swallowed a real failure")
				}
				if errors.Is(err, collect.ErrPartial) || errors.Is(err, collect.ErrDenied) {
					t.Fatalf("a real failure classified as a partial read or a permission denial: %v", err)
				}
			}
			if len(got.Resources) != tc.wantKept {
				t.Fatalf("Run kept %d resources, want %d; a kept page that is not trustworthy, or a "+
					"dropped page that was, costs an operator resources", len(got.Resources), tc.wantKept)
			}
			for _, res := range got.Resources {
				if res.ResourceType != gcpgraph.ResourceTypeDisk {
					t.Errorf("a kept resource is not the converted one: %+v", res)
				}
			}
			if len(got.Relations) != 0 {
				t.Errorf("Run produced %d relations from a converter that emits none", len(got.Relations))
			}
			if err == nil {
				return
			}
			// The enumeration is named, so the walk's reason locates the gap; the
			// scope a lister named survives to the caller, because the walk's
			// incomplete reason is built from it.
			for _, want := range append([]string{"test-enum"}, tc.wantIn...) {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not name %q", err, want)
				}
			}
		})
	}
}
