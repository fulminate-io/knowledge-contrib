// SPDX-License-Identifier: Apache-2.0

package gcpgraph_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpgraph"
)

// vocab_test.go — THE PARITY FLOOR AS A TEST.
//
// The two lists in vocab.go are the checked-in parity list the walk's emitted
// vocabulary is asserted to be a SUPERSET of (the module suite's R3(b) row lives
// in walk_test.go and reads these). This file asserts the lists themselves are
// what the floor says: the counts, no duplicates, and the one deliberate
// spelling break.

// TestTheFloorsHoldTheirParityCountsWithNoDuplicate checks each floor's count
// against the parity census, then that no type appears twice in it.
func TestTheFloorsHoldTheirParityCountsWithNoDuplicate(t *testing.T) {
	for _, row := range []struct {
		name string
		list func() []string
		want int
	}{
		{name: "ResourceTypes", list: gcpgraph.ResourceTypes, want: 49},
		{name: "EdgeTypes", list: gcpgraph.EdgeTypes, want: 32},
	} {
		t.Run(row.name, func(t *testing.T) {
			got := row.list()
			if len(got) != row.want {
				t.Fatalf("gcpgraph.%s() returned %d types, want the %d the parity census recorded",
					row.name, len(got), row.want)
			}
			seen := map[string]bool{}
			for _, typ := range got {
				if seen[typ] {
					t.Errorf("gcpgraph.%s() returns %q twice", row.name, typ)
				}
				seen[typ] = true
			}
		})
	}
}

// TestCIDRSentinelBreaksTheColonConvention pins the ONE deliberate spelling
// break. The ticket's O6 is settled by the owner's parity decision: the internal
// vocabulary is carried forward VERBATIM including gcp-cidr-block, so a later
// author who "fixes" it to gcp:cidr:block breaks parity rather than a style rule.
func TestCIDRSentinelBreaksTheColonConvention(t *testing.T) {
	if !slices.Contains(gcpgraph.ResourceTypes(), gcpgraph.ResourceTypeCIDRBlock) {
		t.Fatalf("the cidr sentinel %q is not in the resource-type floor", gcpgraph.ResourceTypeCIDRBlock)
	}
	if gcpgraph.ResourceTypeCIDRBlock != "gcp-cidr-block" {
		t.Errorf("cidr sentinel spelling: got %q, want the verbatim internal spelling gcp-cidr-block",
			gcpgraph.ResourceTypeCIDRBlock)
	}
	// The control: every OTHER type is colon-namespaced, so the break is one
	// type rather than an unenforced convention.
	for _, rt := range gcpgraph.ResourceTypes() {
		if rt == gcpgraph.ResourceTypeCIDRBlock {
			continue
		}
		if !strings.HasPrefix(rt, "gcp:") {
			t.Errorf("resource type %q is neither the cidr sentinel nor colon-namespaced", rt)
		}
	}
}

// TestFloorsAreCopies proves a caller cannot mutate the parity floor out from
// under the assertion that reads it.
func TestFloorsAreCopies(t *testing.T) {
	first := gcpgraph.ResourceTypes()
	first[0] = "mutated"
	if gcpgraph.ResourceTypes()[0] == "mutated" {
		t.Error("ResourceTypes returns the backing array; a caller can rewrite the parity floor")
	}
	firstEdges := gcpgraph.EdgeTypes()
	firstEdges[0] = "mutated"
	if gcpgraph.EdgeTypes()[0] == "mutated" {
		t.Error("EdgeTypes returns the backing array; a caller can rewrite the parity floor")
	}
}
