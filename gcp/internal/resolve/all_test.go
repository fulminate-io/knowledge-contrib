// SPDX-License-Identifier: Apache-2.0

package resolve_test

import (
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpcontent"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpgraph"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/resolve"
)

// all_test.go — the COMPOSITION row and the shared fixture helpers.
//
// All is not a substitute for the per-resolver cases: it catches the one thing
// they cannot, a resolver that is written, tested and then never called.

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := gcpcontent.Marshal(v)
	if err != nil {
		t.Fatalf("marshaling a fixture: %v", err)
	}
	return raw
}

type edgeKey struct{ from, to, edgeType string }

func edgeKeys(rels []gcpgraph.Relation) []edgeKey {
	out := make([]edgeKey, 0, len(rels))
	for _, r := range rels {
		out = append(out, edgeKey{r.From, r.To, r.Type})
	}
	return out
}

func hasEdge(rels []gcpgraph.Relation, from, to, edgeType string) bool {
	for _, r := range rels {
		if r.From == from && r.To == to && r.Type == edgeType {
			return true
		}
	}
	return false
}

// sameEdges reports whether rels holds exactly the edges in want, each as many
// times as want lists it, in any order.
func sameEdges(rels []gcpgraph.Relation, want []edgeKey) bool {
	count := map[edgeKey]int{}
	for _, k := range edgeKeys(rels) {
		count[k]++
	}
	for _, k := range want {
		count[k]--
	}
	for _, n := range count {
		if n != 0 {
			return false
		}
	}
	return true
}

func TestAllRunsEveryResolverOverOneWalk(t *testing.T) {
	in := gcpgraph.Result{
		Resources: []gcpgraph.Resource{
			webInstance(t),
			firewallResource(t, "allow-https", gcpcontent.Firewall{
				Name: "allow-https", Network: vpc, Direction: "INGRESS",
				SourceRanges: []string{"0.0.0.0/0"}, Allowed: allowTCP443(),
			}),
			subnetResource(t, hostVPC),
			arRepo(t),
			runService(t, runSvcID, "api", "us-central1-docker.pkg.dev/proj-a/images/api:v1"),
			serviceAccount(t, foreignSA, "foreign@proj-b.iam.gserviceaccount.com"),
			{ID: sqlID, Name: "db", ResourceType: gcpgraph.ResourceTypeSQLInstance,
				Content: mustMarshal(t, gcpcontent.SQLInstance{IPAddresses: []string{"35.1.2.3"}})},
			recordSet(t, "A", []string{"35.1.2.3"}),
			groupResource(t),
		},
		Relations: []gcpgraph.Relation{
			grant(foreignSA, "roles/iam.serviceAccountTokenCreator"),
			{From: "roles/viewer", To: "group:team@example.com", Type: gcpgraph.EdgeGrants},
		},
	}
	got, err := resolve.All("proj-a", in)
	if err != nil {
		t.Fatalf("All: %v", err)
	}

	for _, want := range []struct {
		what               string
		from, to, edgeType string
	}{
		{what: "firewall", from: vmWeb, to: gcpgraph.CIDRSentinelID("0.0.0.0/0"), edgeType: gcpgraph.EdgeAllowsIngressFrom},
		{what: "shared vpc", from: hostVPC, to: localSubID, edgeType: gcpgraph.EdgeSharedWith},
		{what: "image lineage", from: runSvcID, to: arRepoID, edgeType: gcpgraph.EdgeUsesImage},
		{what: "cross-project trust", from: foreignSA, to: "projects/proj-a", edgeType: gcpgraph.EdgeTrusts},
		{what: "dns targeting", from: recordID, to: sqlID, edgeType: gcpgraph.EdgeRoutesTo},
		{what: "iam group resolution", from: "roles/viewer", to: groupID, edgeType: gcpgraph.EdgeGrants},
	} {
		if !hasEdge(got.Relations, want.from, want.to, want.edgeType) {
			t.Errorf("All did not derive the %s edge (%s -> %s, %s)",
				want.what, want.from, want.to, want.edgeType)
		}
	}
	// The rewrite half survives composition: the placeholder is gone from the
	// final result, not merely absent from one resolver's return.
	if hasEdge(got.Relations, "roles/viewer", "group:team@example.com", gcpgraph.EdgeGrants) {
		t.Error("the raw group placeholder survived All")
	}
	// The CIDR sentinel node the firewall edges name is in the final result, so
	// no derived edge names an endpoint the walk does not carry.
	var sawSentinel bool
	for _, res := range got.Resources {
		if res.ID == gcpgraph.CIDRSentinelID("0.0.0.0/0") {
			sawSentinel = true
		}
	}
	if !sawSentinel {
		t.Error("All did not carry the CIDR sentinel node into the result")
	}
	if len(got.Resources) < len(in.Resources) {
		t.Errorf("All returned %d resources for a walk of %d; it must not drop enumerated ones",
			len(got.Resources), len(in.Resources))
	}
}

// TestEveryResolverFailsLoudlyOnCorruptContent hands each resolver, and All,
// one resource of its kind whose content does not decode, and requires an error
// that names the resource rather than a quietly smaller graph.
func TestEveryResolverFailsLoudlyOnCorruptContent(t *testing.T) {
	brokenFirewall := gcpgraph.Resource{
		ID:           "https://www.googleapis.com/compute/v1/projects/proj-a/global/firewalls/broken",
		Name:         "broken",
		ResourceType: gcpgraph.ResourceTypeFirewall,
		Content:      []byte("{not json"),
	}
	for _, tc := range []struct {
		name      string
		run       func(gcpgraph.Result) error
		resources func(t *testing.T) []gcpgraph.Resource
		names     string
		silent    string
	}{
		{
			name: "all",
			run: func(in gcpgraph.Result) error {
				_, err := resolve.All("proj-a", in)
				return err
			},
			resources: func(*testing.T) []gcpgraph.Resource { return []gcpgraph.Resource{brokenFirewall} },
			names:     "broken",
			silent:    "All swallowed a resolver failure",
		},
		{
			name: "dns record targets",
			run: func(in gcpgraph.Result) error {
				_, err := resolve.DNSRecordTargets(in)
				return err
			},
			resources: func(*testing.T) []gcpgraph.Resource {
				return []gcpgraph.Resource{{
					ID: recordID, Name: "a.example.com.", ResourceType: gcpgraph.ResourceTypeDNSRecordSet,
					Content: []byte("{not json"),
				}}
			},
			names:  "a.example.com.",
			silent: "a record set with undecodable content was skipped silently",
		},
		{
			name: "firewall",
			run: func(in gcpgraph.Result) error {
				_, err := resolve.Firewall(in)
				return err
			},
			resources: func(*testing.T) []gcpgraph.Resource { return []gcpgraph.Resource{brokenFirewall} },
			names:     "broken",
			silent:    "a firewall rule with undecodable content was skipped silently",
		},
		{
			// The repository keeps the index non-empty, so the resolver reads the
			// service instead of returning before it.
			name: "cloud run images",
			run: func(in gcpgraph.Result) error {
				_, err := resolve.CloudRunImages(in)
				return err
			},
			resources: func(t *testing.T) []gcpgraph.Resource {
				return []gcpgraph.Resource{
					arRepo(t),
					{ID: runSvcID, Name: "api", ResourceType: gcpgraph.ResourceTypeRunService,
						Content: []byte("{not json")},
				}
			},
			names:  "api",
			silent: "a service with undecodable content was skipped silently",
		},
		{
			name: "shared vpc",
			run: func(in gcpgraph.Result) error {
				_, err := resolve.SharedVPC("proj-a", in)
				return err
			},
			resources: func(*testing.T) []gcpgraph.Resource {
				return []gcpgraph.Resource{{
					ID: localSubID, Name: "sn", ResourceType: gcpgraph.ResourceTypeSubnetwork,
					Content: []byte("{not json"),
				}}
			},
			names:  "sn",
			silent: "a subnet with undecodable content was skipped silently",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.run(gcpgraph.Result{Resources: tc.resources(t)})
			if err == nil {
				t.Fatal(tc.silent)
			}
			if !strings.Contains(err.Error(), tc.names) {
				t.Errorf("error %q does not name the resource %q it could not read", err, tc.names)
			}
		})
	}
}

// TestAllOnAnEmptyWalkIsEmpty is the same-run control for every zero the cases
// above assert: with nothing to read the composition derives nothing and errors
// on nothing, so a zero elsewhere is a measured zero.
func TestAllOnAnEmptyWalkIsEmpty(t *testing.T) {
	got, err := resolve.All("proj-a", gcpgraph.Result{})
	if err != nil {
		t.Fatalf("All(empty): %v", err)
	}
	if len(got.Relations) != 0 || len(got.Resources) != 0 {
		t.Errorf("an empty walk derived %d relations and %d resources",
			len(got.Relations), len(got.Resources))
	}
}
