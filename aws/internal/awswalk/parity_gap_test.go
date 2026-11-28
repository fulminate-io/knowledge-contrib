// SPDX-License-Identifier: Apache-2.0

package awswalk

import (
	"slices"
	"testing"
)

// parity_gap_test.go — THE DECLARED SHORTFALL against the reference collector,
// and the two assertions that keep it honest.
//
// A COVERAGE CLAIM IS ONLY AS GOOD AS ITS SHORTFALL. The parity floor next door
// asserts that everything on the list is emitted, which stays green while the
// list itself shrinks — and shrinking the list is how a coverage claim gets
// quietly reduced to whatever was achieved. So the count is an EQUALITY, the
// missing type is DECLARED with the reason and the condition that would close it,
// and the declaration is re-measured against the pinned SDK on every run, by
// parity_gap_policing_test.go.

// TestParity_TheFloorIsFiftyThreeAndTheGapIsNamed is the EQUALITY that keeps the
// shortfall against the reference collector honest.
//
// A FLOOR ALONE CANNOT CARRY THIS. The floor asserts that everything on the list
// is emitted, which stays green while the list itself shrinks — and shrinking the
// list is exactly how a coverage claim gets quietly reduced to whatever was
// achieved. So the count is asserted for equality, the shortfall is declared, and
// the two have to add up to the reference collector's own number.
func TestParity_TheFloorIsFiftyThreeAndTheGapIsNamed(t *testing.T) {
	const wantFloor = 53
	if len(AllResourceTypes) != wantFloor {
		t.Errorf("this collector declares %d resource types, want exactly %d. Adding one is not a free "+
			"improvement and removing one is not a free simplification: this number is a coverage claim "+
			"against the reference collector's %d, so a change here is a deliberate change to that claim "+
			"and moves this assertion with it.",
			len(AllResourceTypes), wantFloor, ReferenceResourceTypeCount)
	}
	if got := len(AllResourceTypes) + len(ParityGaps); got != ReferenceResourceTypeCount {
		t.Errorf("the declared floor (%d) plus the declared gaps (%d) is %d, and the reference collector's "+
			"vocabulary is %d. Every type the reference emits is either emitted here or declared as a gap; "+
			"a type that is neither is an undeclared shortfall.",
			len(AllResourceTypes), len(ParityGaps), got, ReferenceResourceTypeCount)
	}
	for _, gap := range ParityGaps {
		if gap.ResourceType == "" || gap.Reason == "" {
			t.Errorf("parity gap %+v carries an empty type or reason; a gap with no reason is a hole in the "+
				"coverage claim rather than a declaration of one", gap)
		}
		// THE GAP MUST NOT ALSO BE EMITTED. A type that is both declared missing
		// and produced by a walk is the relabelling defect coming back.
		if slices.Contains(AllResourceTypes, gap.ResourceType) {
			t.Errorf("%q is declared as a parity gap and is also in AllResourceTypes; it is one or the other",
				gap.ResourceType)
		}
		res := runWalk(t, fixtureClients(), Params{})
		if resourceTypesIn(res)[gap.ResourceType] {
			t.Errorf("the walk emitted a node of type %q, which is declared as a parity GAP. Either the gap "+
				"closed and this declaration should go, or a walk is emitting some other object under that "+
				"label — which is the defect the declaration exists to prevent.", gap.ResourceType)
		}
	}
}
