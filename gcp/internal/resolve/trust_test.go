// SPDX-License-Identifier: Apache-2.0

package resolve_test

import (
	"testing"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpcontent"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpgraph"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/resolve"
)

// trust_test.go — cross-project trust, which fires behind a TWO-ROLE PREDICATE.
//
// A module that emitted trust for every cross-project inbound grant would pass
// the positive case and over-emit on every real project, so the role axis and
// the project axis each get their own closing cell.

const (
	localSA   = "projects/proj-a/serviceAccounts/local@proj-a.iam.gserviceaccount.com"
	foreignSA = "projects/proj-a/serviceAccounts/foreign@proj-b.iam.gserviceaccount.com"
)

func serviceAccount(t *testing.T, id, email string) gcpgraph.Resource {
	t.Helper()
	return gcpgraph.Resource{
		ID: id, Name: email, ResourceType: gcpgraph.ResourceTypeServiceAccount,
		Metadata: map[string]string{"email": email},
		Content:  mustMarshal(t, gcpcontent.Generic{Name: email}),
	}
}

func grant(to, role string) gcpgraph.Relation {
	return gcpgraph.Relation{
		From: "roles-node", To: to, Type: gcpgraph.EdgeGrants,
		Metadata: map[string]string{"role_name": role},
	}
}

// TestCrossProjectTrustFiresOnlyForAForeignImpersonatedAccount requires
// exactly the listed TRUSTS edges, each stamped with the trust method. Trust
// fires for an account in another project granted one of the two impersonation
// roles, with the role read from the edge source when the metadata carries
// none, and once per account however many such grants it holds. Any other
// role, an account in this project, a principal that is not a service account,
// and an account with no email to place it in a project yield nothing.
func TestCrossProjectTrustFiresOnlyForAForeignImpersonatedAccount(t *testing.T) {
	trusts := []edgeKey{{foreignSA, "projects/proj-a", gcpgraph.EdgeTrusts}}
	const humanID = "projects/proj-a/serviceAccounts/someone@example.com"
	for _, tc := range []struct {
		name      string
		resources func(t *testing.T) []gcpgraph.Resource
		relations []gcpgraph.Relation
		want      []edgeKey
	}{
		{
			name:      "roles/iam.serviceAccountTokenCreator",
			resources: foreignAccount,
			relations: []gcpgraph.Relation{grant(foreignSA, "roles/iam.serviceAccountTokenCreator")},
			want:      trusts,
		},
		{
			name:      "roles/iam.serviceAccountUser",
			resources: foreignAccount,
			relations: []gcpgraph.Relation{grant(foreignSA, "roles/iam.serviceAccountUser")},
			want:      trusts,
		},
		{
			name:      "any other role",
			resources: foreignAccount,
			relations: []gcpgraph.Relation{grant(foreignSA, "roles/viewer")},
		},
		{
			name: "same-project account",
			resources: func(t *testing.T) []gcpgraph.Resource {
				return []gcpgraph.Resource{serviceAccount(t, localSA, "local@proj-a.iam.gserviceaccount.com")}
			},
			relations: []gcpgraph.Relation{grant(localSA, "roles/iam.serviceAccountTokenCreator")},
		},
		{
			name: "non-service-account principal",
			resources: func(t *testing.T) []gcpgraph.Resource {
				return []gcpgraph.Resource{serviceAccount(t, humanID, "someone@example.com")}
			},
			relations: []gcpgraph.Relation{grant(humanID, "roles/iam.serviceAccountTokenCreator")},
		},
		{
			name:      "role read from the edge source",
			resources: foreignAccount,
			relations: []gcpgraph.Relation{{
				From: "roles/iam.serviceAccountTokenCreator", To: foreignSA, Type: gcpgraph.EdgeGrants,
			}},
			want: trusts,
		},
		{
			name: "account with no email",
			resources: func(*testing.T) []gcpgraph.Resource {
				return []gcpgraph.Resource{{
					ID: foreignSA, Name: "foreign", ResourceType: gcpgraph.ResourceTypeServiceAccount,
				}}
			},
			relations: []gcpgraph.Relation{grant(foreignSA, "roles/iam.serviceAccountTokenCreator")},
		},
		{
			name:      "two impersonation grants on one account",
			resources: foreignAccount,
			relations: []gcpgraph.Relation{
				grant(foreignSA, "roles/iam.serviceAccountTokenCreator"),
				grant(foreignSA, "roles/iam.serviceAccountUser"),
			},
			want: trusts,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolve.CrossProjectTrust("proj-a", gcpgraph.Result{
				Resources: tc.resources(t),
				Relations: tc.relations,
			})
			if err != nil {
				t.Fatalf("CrossProjectTrust: %v", err)
			}
			if !sameEdges(got.Relations, tc.want) {
				t.Errorf("CrossProjectTrust(%s) = %v, want exactly %v", tc.name, edgeKeys(got.Relations), tc.want)
			}
			for _, r := range got.Relations {
				if r.Method != resolve.MethodCrossProjectTrust {
					t.Errorf("edge method: got %q, want %q", r.Method, resolve.MethodCrossProjectTrust)
				}
			}
		})
	}
}

func foreignAccount(t *testing.T) []gcpgraph.Resource {
	t.Helper()
	return []gcpgraph.Resource{serviceAccount(t, foreignSA, "foreign@proj-b.iam.gserviceaccount.com")}
}
