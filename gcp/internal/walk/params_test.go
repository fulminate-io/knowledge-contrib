// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/walk"
)

// params_test.go — THE PROJECT ID AS INPUT, validated rather than passed through.
//
// The project id is the ONE value a caller supplies, and it is interpolated into
// every request path this collector builds. Passing a malformed one through
// means the caller learns their mistake as a wall of forty per-service errors,
// or worse as an enumeration that quietly matched nothing. Bad input errors
// here, once, naming what is wrong with it.
//
// THE RULES ARE THE PROVIDER'S OWN, not this collector's invention: 6 to 30
// characters, lowercase letters, digits and hyphens, starting with a letter and
// not ending with a hyphen.

// TestWalkValidatesTheProjectID refuses each malformed id with a message saying
// what is wrong and quoting the value, so a caller building the id
// programmatically can see what it actually sent; a blank id is refused saying
// that no environment variable is read, because an operator whose tooling
// resolves a project from the environment will otherwise assume this one does
// too. THE ACCEPTED ROWS ARE THE SAME-RUN CONTROL: without them, a validator
// that refused everything would pass every refusal. They are real project id
// shapes, and a walk with no enumerations over one is complete.
func TestWalkValidatesTheProjectID(t *testing.T) {
	for _, tc := range []struct {
		name    string
		project string
		// wantIn is what the refusal must name; empty means the id is accepted.
		wantIn []string
	}{
		{name: "empty", project: "", wantIn: []string{"project", "environment variable"}},
		{name: "blank", project: "   ", wantIn: []string{"project", "environment variable"}},
		{name: "too_short", project: "abcde", wantIn: []string{"6 and 30"}},
		{name: "too_long", project: strings.Repeat("a", 31), wantIn: []string{"6 and 30"}},
		{name: "leading_digit", project: "1project", wantIn: []string{"start with a letter"}},
		{name: "leading_hyphen", project: "-project", wantIn: []string{"start with a letter"}},
		{name: "trailing_hyphen", project: "project-", wantIn: []string{"end with a hyphen"}},
		{name: "leading_uppercase", project: "MyProject", wantIn: []string{"lowercase"}},
		// An uppercase letter after the first reaches the character check, which
		// the leading-letter check above never lets MyProject reach.
		{name: "uppercase_after_the_first_letter", project: "myProject",
			wantIn: []string{"lowercase letters, digits and hyphens"}},
		{name: "underscore", project: "my_project", wantIn: []string{"lowercase"}},
		{name: "dot", project: "my.project", wantIn: []string{"lowercase"}},
		{name: "slash", project: "projects/mine", wantIn: []string{"lowercase"}},
		{name: "space", project: "my project", wantIn: []string{"lowercase"}},
		{name: "a_whole_resource_name", project: "projects/my-project", wantIn: []string{"lowercase"}},
		{name: "accepted_my-project", project: "my-project"},
		{name: "accepted_with_digits", project: "proj-a-123456"},
		{name: "accepted_at_the_6_character_bound", project: "a12345"},
		{name: "accepted_at_the_30_character_bound", project: strings.Repeat("a", 30)},
		{name: "accepted_fulminate-services", project: "fulminate-services"},
		// Surrounding space is trimmed, not refused.
		{name: "accepted_with_surrounding_space", project: "  my-project  "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := walk.Collector{Enumerations: fixedEnumerations()}.
				Walk(t.Context(), "gcp-instance", walk.Params{Project: tc.project},
					collectorclient.ForeignContext{})
			if tc.wantIn == nil {
				if err != nil {
					t.Fatalf("the well-formed project id %q was refused: %v", tc.project, err)
				}
				if !got.Complete.IsComplete() {
					t.Errorf("%q: a walk with no enumerations should be complete", tc.project)
				}
				return
			}
			if err == nil {
				t.Fatalf("the malformed project id %q was walked anyway", tc.project)
			}
			for _, want := range tc.wantIn {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the refusal does not say what is wrong: got %q, want it to mention %q",
						err, want)
				}
			}
			if strings.TrimSpace(tc.project) != "" && !strings.Contains(err.Error(), tc.project) {
				t.Errorf("the refusal does not quote the offending value: %v", err)
			}
		})
	}
}
