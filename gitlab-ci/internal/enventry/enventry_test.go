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
