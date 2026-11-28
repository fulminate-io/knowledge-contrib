// SPDX-License-Identifier: Apache-2.0

package resolve_test

import (
	"testing"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpcontent"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpgraph"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/resolve"
)

// dns_test.go — DNS record targeting.
//
// THIS RESOLVER IS NOT A RE-TARGET. The enumeration deliberately emits no
// routing edge at all; every one is produced HERE against a typed address index,
// so an edge naming a bare address never enters the graph in the first place.
// Both halves are asserted: the resolved edges exist, and no edge points at an
// address.

const (
	recordID = "projects/proj-a/managedZones/z/rrsets/a.example.com./A"
	sqlID    = "projects/proj-a/instances/db"
	frID     = "https://www.googleapis.com/compute/v1/projects/proj-a/regions/r/forwardingRules/fr"
)

// recordSet takes its data as an EXPLICIT SLICE rather than a variadic tail.
// The variadic form let a call that passed one argument too many compile
// silently, with the extra value landing in the record TYPE and the case going
// green against a record that resolved nothing.
func recordSet(t *testing.T, recType string, rrdatas []string) gcpgraph.Resource {
	t.Helper()
	return gcpgraph.Resource{
		ID: recordID, Name: "a.example.com.", ResourceType: gcpgraph.ResourceTypeDNSRecordSet,
		Content: mustMarshal(t, gcpcontent.RecordSet{
			Name: "a.example.com.", Type: recType, Rrdatas: rrdatas,
		}),
	}
}

// One address may be shared by several resources — a reserved address behind
// both a regional and a global forwarding rule, an address in transition — so
// every match yields an edge rather than one being picked arbitrarily.
func TestDNSRecordTargetsResolvesEveryResourceHoldingTheAddress(t *testing.T) {
	got, err := resolve.DNSRecordTargets(gcpgraph.Result{Resources: []gcpgraph.Resource{
		instanceResource(t, vmWeb, "web", gcpcontent.Instance{
			Name:              "web",
			NetworkInterfaces: []gcpcontent.NetworkInterface{{ExternalIP: "34.1.2.3"}},
		}),
		{ID: sqlID, Name: "db", ResourceType: gcpgraph.ResourceTypeSQLInstance,
			Content: mustMarshal(t, gcpcontent.SQLInstance{Name: "db", IPAddresses: []string{"34.1.2.3"}})},
		{ID: frID, Name: "fr", ResourceType: gcpgraph.ResourceTypeForwardingRule,
			Content: mustMarshal(t, gcpcontent.ForwardingRule{Name: "fr", IPAddress: "34.1.2.3"})},
		recordSet(t, "A", []string{"34.1.2.3"}),
	}})
	if err != nil {
		t.Fatalf("DNSRecordTargets: %v", err)
	}
	for _, target := range []string{vmWeb, sqlID, frID} {
		if !hasEdge(got.Relations, recordID, target, gcpgraph.EdgeRoutesTo) {
			t.Errorf("no ROUTES_TO from the record to %q: %v", target, edgeKeys(got.Relations))
		}
	}
	if len(got.Relations) != 3 {
		t.Errorf("DNSRecordTargets(A record) = %d edges, want 3: %v", len(got.Relations), edgeKeys(got.Relations))
	}
	for _, r := range got.Relations {
		if r.To == "34.1.2.3" {
			t.Errorf("an edge points at a bare address rather than a resource: %+v", r)
		}
		if r.Method != resolve.MethodDNSResolve {
			t.Errorf("edge method: got %q, want %q", r.Method, resolve.MethodDNSResolve)
		}
	}
}

// TestDNSRecordTargetsOneRecordAgainstOneInstance pairs one instance interface
// with one record and requires either the ROUTES_TO edge from the record to the
// instance or no edge at all. The TXT row is the one the record-type filter
// alone decides: its data is the instance's external address, and the A row
// with the same data is its known positive. The CNAME row has nothing in the
// address index to match, the not-an-address row is declined by the parse
// guard, and the internal-address row by the external-only index.
func TestDNSRecordTargetsOneRecordAgainstOneInstance(t *testing.T) {
	for _, tc := range []struct {
		name     string
		nic      gcpcontent.NetworkInterface
		recType  string
		rrdatas  []string
		wantEdge bool
	}{
		{name: "hostname-valued CNAME", nic: gcpcontent.NetworkInterface{ExternalIP: "34.1.2.3"},
			recType: "CNAME", rrdatas: []string{"other.example.com."}},
		{name: "TXT whose data is the address", nic: gcpcontent.NetworkInterface{ExternalIP: "34.1.2.3"},
			recType: "TXT", rrdatas: []string{"34.1.2.3"}},
		{name: "A with the same data", nic: gcpcontent.NetworkInterface{ExternalIP: "34.1.2.3"},
			recType: "A", rrdatas: []string{"34.1.2.3"}, wantEdge: true},
		{name: "AAAA with a trailing dot", nic: gcpcontent.NetworkInterface{ExternalIP: "2001:db8::1"},
			recType: "AAAA", rrdatas: []string{"2001:db8::1."}, wantEdge: true},
		{name: "not an address", nic: gcpcontent.NetworkInterface{ExternalIP: "not-an-address"},
			recType: "A", rrdatas: []string{"not-an-address"}},
		{name: "internal address", nic: gcpcontent.NetworkInterface{NetworkIP: "10.0.0.5"},
			recType: "A", rrdatas: []string{"10.0.0.5"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolve.DNSRecordTargets(gcpgraph.Result{Resources: []gcpgraph.Resource{
				instanceResource(t, vmWeb, "web", gcpcontent.Instance{
					NetworkInterfaces: []gcpcontent.NetworkInterface{tc.nic},
				}),
				recordSet(t, tc.recType, tc.rrdatas),
			}})
			if err != nil {
				t.Fatalf("DNSRecordTargets: %v", err)
			}
			if tc.wantEdge {
				if !hasEdge(got.Relations, recordID, vmWeb, gcpgraph.EdgeRoutesTo) {
					t.Errorf("a %s record did not resolve to the instance: %v", tc.name, edgeKeys(got.Relations))
				}
				return
			}
			if len(got.Relations) != 0 {
				t.Errorf("a %s record produced %d edges, want 0: %v",
					tc.name, len(got.Relations), edgeKeys(got.Relations))
			}
		})
	}
}
