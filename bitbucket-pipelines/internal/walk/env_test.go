// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/framework"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/enventry"
	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/walk"
)

// env_test.go — the credential arms and the history-depth arms, read through the
// REAL process environment rather than through an injected reader.
//
// t.Setenv IS THE SEAM. A reader field would be a double on the far side of the
// thing under test — the point of these rows is that the collector reads its
// environment, and a fake environment would prove only that it reads a field.

// TestBothCredentialHalvesAreRequiredAndAMissingOneNamesBoth holds the refusal
// arms beside the boundary they deliberately do not claim: a password of spaces
// is a value the operator set, so it is sent and refused by the provider rather
// than second-guessed here.
//
// EVERY ARM RUNS ON A CANCELLED CONTEXT. A refusal comes before any read, and an
// accepted credential shows itself by failing on the cancelled context instead
// of on a variable. Every arm sets its halves with t.Setenv, so an empty one is
// the present-and-empty state an entry writing ${NAME:-} produces.
func TestBothCredentialHalvesAreRequiredAndAMissingOneNamesBoth(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for _, arm := range []struct {
		username, appPassword string
		refused               bool
		why                   string
	}{
		{username: "", appPassword: "", refused: true, why: "neither is set"},
		{username: "user", appPassword: "", refused: true, why: "the app password is missing"},
		{username: "", appPassword: "password", refused: true, why: "the username is missing"},
		{username: "user", appPassword: "   ", refused: false, why: "a password of spaces is a value the operator set"},
	} {
		t.Setenv(enventry.UsernameVariable, arm.username)
		t.Setenv(enventry.AppPasswordVariable, arm.appPassword)

		_, err := offline(t).Walk(ctx, "acme", walk.Params{}, framework.ForeignContext{})
		if err == nil {
			t.Errorf("%s: the walk succeeded against a cancelled context", arm.why)
			continue
		}
		if !arm.refused {
			if strings.Contains(err.Error(), enventry.AppPasswordVariable) {
				t.Errorf("%s: a non-empty app password was refused as missing: %v", arm.why, err)
			}
			continue
		}
		// THE MESSAGE NAMES BOTH, always. An operator who set one and not the
		// other is one keystroke from working, and a message naming only the
		// missing half leaves them guessing which pair is expected.
		for _, want := range []string{enventry.UsernameVariable, enventry.AppPasswordVariable} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: the refusal does not name %q: %v", arm.why, want, err)
			}
			// AND IT SHOWS THE SHAPE THE ENTRY CARRIES. The installed entry
			// names each variable as a reference to the operator's own
			// environment; a message that told them to write the app password
			// into the entry as a value would instruct exactly what this
			// collector's documents forbid and what the installer will not
			// write.
			if !strings.Contains(err.Error(), "${"+want+"}") {
				t.Errorf("%s: the refusal does not show the reference form for %q: %v",
					arm.why, want, err)
			}
		}
		for _, forbidden := range []string{"as the value", "with your own"} {
			if strings.Contains(err.Error(), forbidden) {
				t.Errorf("%s: the refusal instructs a literal credential value (%q): %v",
					arm.why, forbidden, err)
			}
		}
	}
}

// TestTheHistoryDepthIsRefusedWhenItIsPresentAndUnusable holds the refusals
// beside the values the parse accepts, absent first.
//
// WHOSE REQUIREMENT THIS IS. The ticket pins only the default and the fact of
// the environment override; the fail-loud parse is this module's own call, and
// what mandates it is the repository's rule that bad input always errors, never
// silently coerces or defaults. The source provider parses this value with a
// condition that SILENTLY IGNORES a non-integer, a zero and a negative and walks
// at the default, so an operator who typed a letter into the number gets fifty
// runs and no indication that what they typed was never read.
//
// THE ACCEPTED VALUES SIT ON BOTH SIDES OF THE PROVIDER'S PAGE MAXIMUM. This
// enumeration PAGINATES to the depth, so a value above 100 is honored rather
// than refused, which is where this collector differs from the sibling that
// reads a single page and refuses a cap above it. An accepted value shows itself
// by failing on the cancelled context instead of on the variable.
func TestTheHistoryDepthIsRefusedWhenItIsPresentAndUnusable(t *testing.T) {
	t.Setenv(enventry.UsernameVariable, "user")
	t.Setenv(enventry.AppPasswordVariable, "password")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for _, arm := range []struct {
		value  string
		absent bool
		names  []string // empty: the value is accepted
	}{
		{value: "abc", names: []string{enventry.HistoryDepthVariable, `"abc"`, "whole number"}},
		{value: "10O", names: []string{enventry.HistoryDepthVariable, `"10O"`, "whole number"}},
		{value: "0", names: []string{enventry.HistoryDepthVariable, "0", "at least 1"}},
		{value: "-5", names: []string{enventry.HistoryDepthVariable, "-5", "at least 1"}},
		{value: "", names: []string{enventry.HistoryDepthVariable, "empty string"}},
		{value: "12.5", names: []string{enventry.HistoryDepthVariable, `"12.5"`}},
		{absent: true},
		{value: "1"},
		{value: "50"},
		{value: "100"},
		{value: "500"},
	} {
		label := fmt.Sprintf("%q", arm.value)
		t.Setenv(enventry.HistoryDepthVariable, arm.value)
		if arm.absent {
			label = "an unset history depth"
			os.Unsetenv(enventry.HistoryDepthVariable)
		}

		_, err := offline(t).Walk(ctx, "acme", walk.Params{}, framework.ForeignContext{})
		if err == nil {
			t.Errorf("%s: the walk succeeded against a cancelled context", label)
			continue
		}
		if len(arm.names) == 0 {
			if strings.Contains(err.Error(), enventry.HistoryDepthVariable) {
				t.Errorf("%s was refused: %v", label, err)
			}
			continue
		}
		for _, want := range arm.names {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("the refusal of %s does not name %s: %v", label, want, err)
			}
		}
		// AND IT NAMES THE DEFAULT, so an operator who wanted it knows how to ask
		// for it: by unsetting the variable rather than by finding the number.
		if !strings.Contains(err.Error(), "50") {
			t.Errorf("the refusal of %s does not name the default: %v", label, err)
		}
	}
}
