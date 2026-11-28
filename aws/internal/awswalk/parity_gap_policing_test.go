// SPDX-License-Identifier: Apache-2.0

//go:build policing

package awswalk

import (
	"path/filepath"
	"testing"
)

// TestParity_TheDeclaredGapIsStillGenuine reads the PINNED SDK and reds when the
// gap becomes closable.
//
// THIS IS THE HALF THAT MAKES THE DECLARATION MORE THAN A NOTE. A declared gap
// with no check against reality is permanent by construction: the SDK gains the
// operation, nobody looks, and the shortfall outlives its own cause. This asserts
// the absence that justifies each gap, with a same-run known positive so that a
// glob typo or a moved module directory cannot render as a satisfied absence.
func TestParity_TheDeclaredGapIsStillGenuine(t *testing.T) {
	fenceTestCacheOnPinnedModules(t)

	for _, gap := range ParityGaps {
		dir := moduleDir(t, gap.SDKModule)

		matches, err := filepath.Glob(filepath.Join(dir, gap.OperationGlob))
		if err != nil {
			t.Fatalf("glob %q in %s: %v", gap.OperationGlob, dir, err)
		}
		if len(matches) > 0 {
			t.Errorf(`the gap declared for %q says %s carries no matching operation, and %d file(s) now match %q: %v.
The pinned SDK has gained what the gap was waiting on. Implement the walk, add the type back to AllResourceTypes, and delete the gap.`,
				gap.ResourceType, gap.SDKModule, len(matches), gap.OperationGlob, matches)
		}

		// THE KNOWN POSITIVE, in the same directory through the same glob call.
		// Without it a wrong module directory, an unreadable path or a glob that
		// matches nothing by construction all render identically to a genuine
		// absence — and every one of them would report the gap as still open
		// forever.
		control, err := filepath.Glob(filepath.Join(dir, "api_op_*.go"))
		if err != nil {
			t.Fatalf("control glob in %s: %v", dir, err)
		}
		if len(control) == 0 {
			t.Fatalf("the control glob api_op_*.go matched nothing in %s, so the absence above was measured "+
				"through an instrument that finds nothing at all", dir)
		}
	}
}
