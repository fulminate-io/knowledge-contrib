// SPDX-License-Identifier: Apache-2.0

package enventry_test

import (
	"slices"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/enventry"
)

// enventry_test.go — the declared closure is exactly two credential names. The
// census of the module's own source is enventry_policing_test.go's.

// TestTheClosureIsExactlyTwoCredentialNames is the declaration itself.
func TestTheClosureIsExactlyTwoCredentialNames(t *testing.T) {
	names := enventry.Names()
	if want := []string{"GITHUB_TOKEN", "GH_TOKEN"}; !slices.Equal(names, want) {
		t.Errorf("the declared closure is %v, want %v in consultation order", names, want)
	}
	classes := enventry.Classes()
	for _, name := range names {
		if classes[name] != enventry.ClassSecret {
			t.Errorf("%q is declared as %q; both names are credentials, and a credential's value "+
				"is never written into a config file in any state", name, classes[name])
		}
	}
	if len(classes) != len(names) {
		t.Errorf("%d names are classed and %d are declared", len(classes), len(names))
	}
}
