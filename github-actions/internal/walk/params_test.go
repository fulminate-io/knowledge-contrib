// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"context"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/framework"

	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/collect"
	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/walk"
)

// params_test.go — the collect id and the two caps, on every value a correctly
// typed call can carry.
//
// A VALUE OF THE WRONG KIND NEVER REACHES THIS CODE. The framework advertises
// this params type's inferred schema and the SDK validates a call against it
// before the walk runs, so `"max_runs": "ten"` is refused by the transport. That
// arm is asserted over the real transport in serve_test.go; what is asserted here
// is every value that IS an integer and is still wrong.

// TestTheCapsAreHonoredOrRefusedByName holds the cap matrix: an omitted cap
// takes the default, every admitted value is asked of the provider exactly, and
// a value below one or above the ceiling is refused naming the parameter before
// the provider is dialed.
//
// EXACTLY 100 IS THE CELL THAT MUST NOT BE OFF BY ONE. It is the provider's own
// page maximum, so it is the largest value that can be honored — and a refusal
// written as `>= ceiling` rather than `> ceiling` would refuse the one value at
// the boundary while every other row passed.
//
// REFUSED RATHER THAN CLAMPED. These two enumerations read a single page, so a
// request for 500 would be answered with 100 and reported as a successful collect
// of 500 — the caller would be told it got five times what it did. Zero items to
// read is not a thing to collect, and a plain int would have made it
// indistinguishable from an omitted value.
func TestTheCapsAreHonoredOrRefusedByName(t *testing.T) {
	for _, row := range []struct {
		name   string
		params walk.Params
		// wantRuns and wantDeployments are the per-page counts asked of the
		// provider; wantErrIn, when set, is what the refusal must name.
		wantRuns, wantDeployments int
		wantErrIn                 []string
	}{
		{name: "omitted", wantRuns: collect.DefaultMaxRuns, wantDeployments: collect.DefaultMaxDeployments},
		{name: "admitted_1", params: walk.Params{MaxRuns: new(1), MaxDeployments: new(1)}, wantRuns: 1, wantDeployments: 1},
		{name: "admitted_7", params: walk.Params{MaxRuns: new(7), MaxDeployments: new(7)}, wantRuns: 7, wantDeployments: 7},
		{name: "admitted_99", params: walk.Params{MaxRuns: new(99), MaxDeployments: new(99)}, wantRuns: 99, wantDeployments: 99},
		{name: "admitted_100", params: walk.Params{MaxRuns: new(100), MaxDeployments: new(100)}, wantRuns: 100, wantDeployments: 100},
		{name: "max_runs_above_the_ceiling", params: walk.Params{MaxRuns: new(101)}, wantErrIn: []string{"max_runs", "100"}},
		{name: "max_deployments_above_the_ceiling", params: walk.Params{MaxDeployments: new(500)},
			wantErrIn: []string{"max_deployments", "100"}},
		{name: "max_runs_0", params: walk.Params{MaxRuns: new(0)}, wantErrIn: []string{"max_runs"}},
		{name: "max_runs_-1", params: walk.Params{MaxRuns: new(-1)}, wantErrIn: []string{"max_runs"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			recorder := &recordingAPI{}
			collector := walk.Collector{API: recorder.build}
			_, err := collector.Walk(context.Background(), "acme", row.params, framework.ForeignContext{})
			if row.wantErrIn != nil {
				if err == nil {
					t.Fatal("the out-of-range cap was accepted")
				}
				for _, want := range row.wantErrIn {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("the refusal does not name %q: %v", want, err)
					}
				}
				if recorder.built {
					t.Error("the provider was dialed before the parameters were validated")
				}
				return
			}
			if err != nil {
				t.Fatalf("the cap was refused: %v", err)
			}
			if recorder.runsPerPage != row.wantRuns {
				t.Errorf("max_runs asked the provider for %d per page, want %d", recorder.runsPerPage, row.wantRuns)
			}
			if recorder.deploymentsPerPage != row.wantDeployments {
				t.Errorf("max_deployments asked for %d per page, want %d",
					recorder.deploymentsPerPage, row.wantDeployments)
			}
		})
	}
}

// TestTheCollectIDIsValidatedOnceAndNamesWhatIsWrong. The id is interpolated into
// every request path AND into every node id, so a malformed one reaches the
// caller as seven per-enumeration errors or as a walk that looked empty; it is
// refused naming what is wrong before the provider is dialed. THE ACCEPTED ROWS
// ARE THE KNOWN POSITIVE: a validator that refused everything would satisfy the
// refusals otherwise. A padded id is trimmed before it is used, because a
// trailing space in a config file or a shell substitution is the ordinary way
// one arrives, and no node id carries the space.
func TestTheCollectIDIsValidatedOnceAndNamesWhatIsWrong(t *testing.T) {
	for _, row := range []struct{ id, tell string }{
		{id: "", tell: "no organization"},
		{id: "   ", tell: "no organization"},
		{id: "acme/api", tell: "letters, digits and hyphens"},
		{id: "https://github.com/acme", tell: "letters, digits and hyphens"},
		{id: "acme_corp", tell: "letters, digits and hyphens"},
		{id: "-acme", tell: "hyphen"},
		{id: "acme-", tell: "hyphen"},
		{id: strings.Repeat("a", 40), tell: "at most 39"},
		{id: "acme"},
		{id: "acme-corp"},
		{id: "Acme2"},
		{id: " acme "},
		{id: "  acme  "},
		{id: strings.Repeat("a", 39)},
	} {
		recorder := &recordingAPI{}
		collector := walk.Collector{API: recorder.build}

		got, err := collector.Walk(context.Background(), row.id, walk.Params{},
			framework.ForeignContext{})
		if row.tell == "" {
			if err != nil {
				t.Errorf("the well-formed id %q was refused: %v", row.id, err)
				continue
			}
			for _, node := range got.Nodes {
				if strings.Contains(node.ID, " ") {
					t.Errorf("a node id carries the untrimmed organization %q: %q", row.id, node.ID)
				}
			}
			continue
		}
		if err == nil {
			t.Errorf("the collect id %q was accepted", row.id)
			continue
		}
		if !strings.Contains(err.Error(), row.tell) {
			t.Errorf("the refusal of %q does not say %q: %v", row.id, row.tell, err)
		}
		if recorder.built {
			t.Errorf("the provider was dialed for the malformed id %q", row.id)
		}
	}
}
