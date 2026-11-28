// SPDX-License-Identifier: Apache-2.0

package enventry_test

import (
	"slices"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/enventry"
)

// enventry_test.go — the declared closure: three names in two classes, and
// IsDeclared answering for both directions. The census of the module's own
// source is enventry_policing_test.go's.

// TestTheClosureIsThreeNamesInTwoClasses.
func TestTheClosureIsThreeNamesInTwoClasses(t *testing.T) {
	names := enventry.Names()
	want := []string{
		"BITBUCKET_USERNAME",
		"BITBUCKET_APP_PASSWORD",
		"BITBUCKET_PIPELINE_HISTORY_DEPTH",
	}
	if !slices.Equal(names, want) {
		t.Errorf("the declared closure is %v, want %v in consultation order", names, want)
	}

	classes := enventry.Classes()
	if len(classes) != len(names) {
		t.Errorf("%d names are declared and %d are classed", len(names), len(classes))
	}
	for name, want := range map[string]enventry.Class{
		"BITBUCKET_USERNAME":               enventry.ClassSecret,
		"BITBUCKET_APP_PASSWORD":           enventry.ClassSecret,
		"BITBUCKET_PIPELINE_HISTORY_DEPTH": enventry.ClassSelector,
	} {
		if classes[name] != want {
			t.Errorf("%s is classed %q, want %q", name, classes[name], want)
		}
	}
}

// TestIsDeclaredAnswersForBothDirections.
func TestIsDeclaredAnswersForBothDirections(t *testing.T) {
	for _, name := range enventry.Names() {
		if !enventry.IsDeclared(name) {
			t.Errorf("%q is in Names and IsDeclared says otherwise", name)
		}
	}
	for _, absent := range []string{
		"BITBUCKET_TOKEN", "GITHUB_TOKEN", "HOME", "PATH", "BITBUCKET_USERNAME_",
	} {
		if enventry.IsDeclared(absent) {
			t.Errorf("%q is not read by this collector and IsDeclared says it is", absent)
		}
	}
}
