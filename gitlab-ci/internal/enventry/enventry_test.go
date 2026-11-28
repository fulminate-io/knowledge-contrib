// SPDX-License-Identifier: Apache-2.0

package enventry_test

import (
	"slices"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/gitlab-ci/internal/enventry"
)

// enventry_test.go — the declared closure is exactly three names, and the token
// names are the credentials in consultation order. The census of the module's
// own source is enventry_policing_test.go's.

// TestTheClosureIsExactlyThreeNames is the declaration itself.
func TestTheClosureIsExactlyThreeNames(t *testing.T) {
	names := enventry.Names()
	want := []string{"GITLAB_TOKEN", "GITLAB_PRIVATE_TOKEN", "GITLAB_URL"}
	if !slices.Equal(names, want) {
		t.Errorf("the declared closure is %v, want %v with the two credentials in consultation "+
			"order", names, want)
	}

	classes := enventry.Classes()
	if len(classes) != len(names) {
		t.Errorf("%d names are classed and %d are declared", len(classes), len(names))
	}
	for name, want := range map[string]enventry.Class{
		enventry.PrimaryTokenVariable:  enventry.ClassSecret,
		enventry.FallbackTokenVariable: enventry.ClassSecret,
		enventry.BaseURLVariable:       enventry.ClassSelector,
	} {
		if classes[name] != want {
			t.Errorf("%q is classed %q, want %q", name, classes[name], want)
		}
	}
	// THE SELECTOR IS WHY THIS COLLECTOR'S INSTALLED ENTRY HAS AN ENVIRONMENT
	// BLOCK AT ALL. A module whose whole closure was secret-class would carry
	// none, and the install suite has a separate case for that shape.
	if classes[enventry.BaseURLVariable] == enventry.ClassSecret {
		t.Error("the instance selector is classed as a credential; it names a host, and an " +
			"installer writes it as a literal")
	}
}

// TestTheTokenNamesAreTheCredentialsInConsultationOrder. The resolver walks this
// list, so its order is the answer to which variable wins.
func TestTheTokenNamesAreTheCredentialsInConsultationOrder(t *testing.T) {
	want := []string{"GITLAB_TOKEN", "GITLAB_PRIVATE_TOKEN"}
	if got := enventry.TokenNames(); !slices.Equal(got, want) {
		t.Errorf("the credential names are %v, want %v", got, want)
	}
	for _, name := range enventry.TokenNames() {
		if !enventry.IsDeclared(name) {
			t.Errorf("%q is a credential name the whole closure does not declare", name)
		}
	}
	if enventry.IsDeclared("GITLAB_HOST") {
		t.Error("a name this collector does not read is declared")
	}
}
