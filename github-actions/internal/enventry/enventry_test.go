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
}
