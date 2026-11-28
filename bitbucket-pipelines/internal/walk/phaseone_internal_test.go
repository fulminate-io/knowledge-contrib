// SPDX-License-Identifier: Apache-2.0

package walk

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/collect"
)

// phaseone_internal_test.go — WHAT THE REPOSITORIES ENUMERATION'S ERROR MEANS.
//
// The walk-level row drives the FATAL side end to end: a provider that 500s the
// listing fails the whole collect and the five later enumerations never run. The
// other side cannot be driven that way. The only incompleteness that enumeration
// can report today is a detail it could not render, and no recorded response can
// provoke one — every value it marshals is a struct of scalars. So the decision
// is asserted here, where both sides are reachable, and the walk-level row is its
// integration half.

// TestAnIncompletenessInThePhaseOneReadMarksTheWalkRatherThanEndingIt drives
// both arms of the decision: each sentinel class keeps the walk alive with one
// mark, and an unclassified error ends it with no marks, which is the same-run
// control that the decision refuses one class rather than every class.
func TestAnIncompletenessInThePhaseOneReadMarksTheWalkRatherThanEndingIt(t *testing.T) {
	for _, arm := range []struct {
		name      string
		err       error
		wantFatal []string // empty: the walk is marked rather than ended
	}{
		{name: "denied", err: fmt.Errorf("%w: bitbucket-repos (acme/api: rendering its detail)", collect.ErrDenied)},
		{name: "rate-limited", err: fmt.Errorf("%w: bitbucket-repos (acme/api: rendering its detail)", collect.ErrRateLimited)},
		{name: "partial", err: fmt.Errorf("%w: bitbucket-repos (acme/api: rendering its detail)", collect.ErrPartial)},
		{name: "unclassified", err: errors.New("listing the workspace's repositories: bitbucket API 500: down"),
			wantFatal: []string{"acme", "could not be enumerated", "500"}},
	} {
		incomplete, fatal := phaseOneOutcome("acme", arm.err)
		if len(arm.wantFatal) == 0 {
			if fatal != nil {
				t.Errorf("%s ended the walk: %v. The listing answered; one repository could not be "+
					"carried, and the rest of the workspace is still walkable", arm.name, fatal)
			}
			if len(incomplete) != 1 {
				t.Errorf("%s produced %d marks, want 1", arm.name, len(incomplete))
				continue
			}
			if !strings.Contains(incomplete[0], "acme/api") {
				t.Errorf("%s: the mark does not name what was dropped: %q", arm.name, incomplete[0])
			}
			continue
		}
		if fatal == nil {
			t.Errorf("%s: a walk that could not list the workspace's repositories was allowed to "+
				"continue. Five enumerations start from that list, so it would land an empty "+
				"generation the server then reconciles against", arm.name)
			continue
		}
		if len(incomplete) != 0 {
			t.Errorf("%s: the fatal arm also produced %d marks", arm.name, len(incomplete))
		}
		for _, want := range arm.wantFatal {
			if !strings.Contains(fatal.Error(), want) {
				t.Errorf("%s: the failure does not name %q: %v", arm.name, want, fatal)
			}
		}
	}
}

// TestThePhaseOneMarksReachTheVerdict closes the wiring, which the decision rows
// above do not: a mark the fan-out never received is a mark the completeness
// assertion never sees, and no fixture can produce one because the only
// incompleteness phase one reports today is a detail it could not render.
//
// SO THE SEED IS ASSERTED THROUGH fanOutToVerdict, the call Walk makes with
// phase one's marks. It is a PARAMETER rather than an append after the call
// precisely so a later edit cannot drop it silently, and this row is what says
// the parameter is used rather than merely accepted.
func TestThePhaseOneMarksReachTheVerdict(t *testing.T) {
	collector := Collector{}
	seed := []string{"bitbucket-repos: acme/api: rendering its detail"}

	_, verdict := collector.fanOutToVerdict(t.Context(), 1, "acme", nil, seed)

	// IT REACHES THE ASSERTION, which is the thing that decides whether the
	// server may treat what this walk did not carry as gone.
	if verdict.IsComplete() {
		t.Fatal("a walk carrying a phase-one mark asserted it saw the whole workspace")
	}
	reason := verdict.Reason()
	if !strings.Contains(reason, "1 of 1 enumerations") {
		t.Errorf("the reason does not count phase one as the walk's one enumeration: %s", reason)
	}
	if !strings.Contains(reason, "did not return their whole scope") || !strings.Contains(reason, "acme/api") {
		t.Errorf("the reason does not carry the mark as an incompleteness: %s", reason)
	}
	if strings.Contains(reason, "failed:") {
		t.Errorf("the seed was recorded as a failure rather than an incompleteness: %s", reason)
	}
}
