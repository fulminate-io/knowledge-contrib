// SPDX-License-Identifier: Apache-2.0

package collect_test

import (
	"testing"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/bbgraph"
)

// environments_test.go — THE DEPLOYMENT ENVIRONMENTS AND THE APPROVAL GATE A
// RESTRICTED ONE IMPLIES. Split out of enumerations_test.go, whose recorded
// workspace these rows walk.

// TestTheEnvironmentAndItsGate is the environments converter over both arms of
// the gate condition, a lock or an admin-only restriction, and the environment
// that has neither.
//
// The admin-only arm has no other way in. The `review` environment's lock is
// OPEN — `deployment_environment_lock_open`, which is what a live unlocked
// environment reports — so nothing but `restrictions.admin_only` can have minted
// its gate, which makes it the one observation of a boolean the module used to
// declare as a slice: read as anything but a bool, the whole environments page
// fails to decode. The `staging` environment, open the same way and unrestricted,
// mints nothing, so a converter that gated every environment it saw reds; its two
// conditional keys are absent rather than empty.
func TestTheEnvironmentAndItsGate(t *testing.T) {
	got := walkTheFixture(t)

	for _, tc := range []struct {
		env      string
		wantGate bool
		metadata map[string]string
		absent   []string
	}{
		{env: "review", wantGate: true},
		{env: "production", wantGate: true, metadata: map[string]string{
			"workspace": "acme", "repo": "api", "environment_type": "Production", "rank": "1",
		}},
		{env: "staging", wantGate: false, absent: []string{"environment_type", "rank"}},
	} {
		t.Run(tc.env, func(t *testing.T) {
			environment, ok := resourceByID(got, "bitbucket:acme/Environment/api/"+tc.env)
			if !ok {
				t.Fatalf("no node for the %s environment", tc.env)
			}
			for key, want := range tc.metadata {
				if environment.Metadata[key] != want {
					t.Errorf("the %s environment's %q is %q, want %q", tc.env, key, environment.Metadata[key], want)
				}
			}
			for _, absent := range tc.absent {
				if value, present := environment.Metadata[absent]; present {
					t.Errorf("the %s environment carries %q anyway: %q", tc.env, absent, value)
				}
			}
			gate, minted := resourceByID(got, "bitbucket:acme/ApprovalGate/api/"+tc.env)
			if minted != tc.wantGate {
				t.Fatalf("the %s environment minted an approval gate: %v, want %v", tc.env, minted, tc.wantGate)
			}
			if !minted {
				return
			}
			if gate.Content != "" {
				t.Errorf("the approval gate carries content %q; the source provider stores none", gate.Content)
			}
			if !hasRelation(got, environment.ID, gate.ID, bbgraph.EdgeRequiresApproval) {
				t.Errorf("no REQUIRES_APPROVAL edge from the %s environment to its gate", tc.env)
			}
		})
	}
}
