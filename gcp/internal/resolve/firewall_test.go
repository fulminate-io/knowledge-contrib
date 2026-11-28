// SPDX-License-Identifier: Apache-2.0

package resolve_test

import (
	"testing"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpcontent"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpgraph"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/resolve"
)

// firewall_test.go — THE FOUR POPULATED CELLS of a DIRECTION x SOURCE-KIND axis,
// and the fifth that is structurally absent.
//
// The rule's own direction picks BOTH the arm and the edge type, so no single
// rule ever yields both. Each cell has its own case and its own fixture shape so
// a mutation that empties one index reds one cell and leaves the others green;
// a single combined fixture would red all four together and locate nothing.
//
//	(i)   INGRESS + sourceRanges          -> ALLOWS_INGRESS_FROM, instance to CIDR
//	(ii)  INGRESS + sourceTags            -> ALLOWS_INGRESS_FROM, instance to instance
//	(iii) INGRESS + sourceServiceAccounts -> ALLOWS_INGRESS_FROM, instance to instance
//	(iv)  EGRESS  + destinationRanges     -> ALLOWS_EGRESS_TO,    instance to CIDR
//	(v)   EGRESS  + tags or accounts      -> NOTHING, and that is parity

const (
	vpc    = "https://www.googleapis.com/compute/v1/projects/proj-a/global/networks/vpc"
	vmWeb  = "https://www.googleapis.com/compute/v1/projects/proj-a/zones/z/instances/web"
	vmBast = "https://www.googleapis.com/compute/v1/projects/proj-a/zones/z/instances/bastion"
)

func instanceResource(t *testing.T, id, name string, c gcpcontent.Instance) gcpgraph.Resource {
	t.Helper()
	raw, err := gcpcontent.Marshal(c)
	if err != nil {
		t.Fatalf("marshaling the instance fixture: %v", err)
	}
	return gcpgraph.Resource{
		ID: id, Name: name, ResourceType: gcpgraph.ResourceTypeInstance, Content: raw,
	}
}

func firewallResource(t *testing.T, name string, c gcpcontent.Firewall) gcpgraph.Resource {
	t.Helper()
	raw, err := gcpcontent.Marshal(c)
	if err != nil {
		t.Fatalf("marshaling the firewall fixture: %v", err)
	}
	return gcpgraph.Resource{
		ID:           "https://www.googleapis.com/compute/v1/projects/proj-a/global/firewalls/" + name,
		Name:         name,
		ResourceType: gcpgraph.ResourceTypeFirewall,
		Content:      raw,
	}
}

// webInstance carries a tag, a service account and a network, so ONE fixture
// serves every cell and each case varies only the rule.
func webInstance(t *testing.T) gcpgraph.Resource {
	t.Helper()
	return instanceResource(t, vmWeb, "web", gcpcontent.Instance{
		Name:              "web",
		Tags:              []string{"web"},
		ServiceAccounts:   []string{"web@proj-a.iam.gserviceaccount.com"},
		NetworkInterfaces: []gcpcontent.NetworkInterface{{Network: vpc}},
	})
}

func bastionInstance(t *testing.T) gcpgraph.Resource {
	t.Helper()
	return instanceResource(t, vmBast, "bastion", gcpcontent.Instance{
		Name:              "bastion",
		Tags:              []string{"bastion"},
		ServiceAccounts:   []string{"bastion@proj-a.iam.gserviceaccount.com"},
		NetworkInterfaces: []gcpcontent.NetworkInterface{{Network: vpc}},
	})
}

func allowTCP443() []gcpcontent.FirewallRule {
	return []gcpcontent.FirewallRule{{Protocol: "tcp", Ports: []string{"443"}}}
}

// Cell (i). The rule names NEITHER targetTags NOR targetServiceAccounts, so its
// target resolves through the network index — which is deliberate, and keeps
// this cell green under the mutations that empty the tag and account indexes.
func TestFirewallIngressSourceRangesYieldsCIDREdgeOnly(t *testing.T) {
	got, err := resolve.Firewall(gcpgraph.Result{Resources: []gcpgraph.Resource{
		webInstance(t),
		firewallResource(t, "allow-https", gcpcontent.Firewall{
			Name: "allow-https", Network: vpc, Direction: "INGRESS",
			SourceRanges: []string{"0.0.0.0/0"}, Allowed: allowTCP443(),
		}),
	}})
	if err != nil {
		t.Fatalf("Firewall: %v", err)
	}
	sentinel := gcpgraph.CIDRSentinelID("0.0.0.0/0")
	if !hasEdge(got.Relations, vmWeb, sentinel, gcpgraph.EdgeAllowsIngressFrom) {
		t.Fatalf("no ALLOWS_INGRESS_FROM from the instance to the CIDR sentinel: %v",
			edgeKeys(got.Relations))
	}
	if len(got.Relations) != 1 {
		t.Errorf("an ingress-with-ranges rule yielded %d edges, want exactly 1: %v",
			len(got.Relations), edgeKeys(got.Relations))
	}
	// The sentinel node is materialized in the same result as the edge that
	// names it, so the endpoint exists.
	if len(got.Resources) != 1 || got.Resources[0].ID != sentinel {
		t.Fatalf("the CIDR sentinel node was not emitted: %+v", got.Resources)
	}
	if got.Resources[0].ResourceType != gcpgraph.ResourceTypeCIDRBlock {
		t.Errorf("sentinel type: got %q, want %q",
			got.Resources[0].ResourceType, gcpgraph.ResourceTypeCIDRBlock)
	}
	if got.Resources[0].Metadata["cidr"] != "0.0.0.0/0" {
		t.Errorf("sentinel metadata cidr: got %q", got.Resources[0].Metadata["cidr"])
	}
	// The evidence carries what the rule allowed, which is what makes one edge
	// between a pair distinguishable from another.
	ev := got.Relations[0].Metadata
	if ev["protocol"] != "tcp" || ev["ports"] != "443" || ev["cidr"] != "0.0.0.0/0" {
		t.Errorf("edge evidence: got %v", ev)
	}
	if _, ok := ev["egress"]; ok {
		t.Errorf("an ingress edge carries an egress marker: %v", ev)
	}
	if got.Relations[0].Method != "gcp-firewall-rule" {
		t.Errorf("edge method: got %q, want gcp-firewall-rule", got.Relations[0].Method)
	}
}

// Cell (iv): the ONLY cell that observes ALLOWS_EGRESS_TO at all.
func TestFirewallEgressDestinationRangesYieldsEgressEdgeOnly(t *testing.T) {
	got, err := resolve.Firewall(gcpgraph.Result{Resources: []gcpgraph.Resource{
		webInstance(t),
		firewallResource(t, "allow-out", gcpcontent.Firewall{
			Name: "allow-out", Network: vpc, Direction: "EGRESS",
			DestinationRanges: []string{"10.0.0.0/8"}, Allowed: allowTCP443(),
		}),
	}})
	if err != nil {
		t.Fatalf("Firewall: %v", err)
	}
	sentinel := gcpgraph.CIDRSentinelID("10.0.0.0/8")
	if !hasEdge(got.Relations, vmWeb, sentinel, gcpgraph.EdgeAllowsEgressTo) {
		t.Fatalf("no ALLOWS_EGRESS_TO from the instance to the CIDR sentinel: %v",
			edgeKeys(got.Relations))
	}
	if len(got.Relations) != 1 {
		t.Errorf("Firewall(egress rule) = %d edges, want 1: %v", len(got.Relations), edgeKeys(got.Relations))
	}
	if got.Relations[0].Metadata["egress"] != "true" {
		t.Errorf("an egress edge does not carry the egress marker: %v", got.Relations[0].Metadata)
	}
}

// TestFirewallRuleYieldsExactlyItsEdges runs one rule per row against the web
// instance (and the bastion where the row needs a second instance) and requires
// exactly the listed edges: cells (ii) and (iii) resolve through the tag and the
// service-account index, cell (v) is an EGRESS rule with source tags and no
// destination ranges, and the rest are rules that must yield nothing, including
// one whose target and source both match one instance.
func TestFirewallRuleYieldsExactlyItsEdges(t *testing.T) {
	for _, tc := range []struct {
		name    string
		bastion bool
		rule    gcpcontent.Firewall
		want    []edgeKey
	}{
		{
			name: "ingress source tags", bastion: true,
			rule: gcpcontent.Firewall{
				Name: "allow-bastion", Network: vpc, Direction: "INGRESS",
				TargetTags: []string{"web"}, SourceTags: []string{"bastion"},
				Allowed: allowTCP443(),
			},
			want: []edgeKey{{vmWeb, vmBast, gcpgraph.EdgeAllowsIngressFrom}},
		},
		{
			name: "ingress source service accounts", bastion: true,
			rule: gcpcontent.Firewall{
				Name: "allow-bastion-sa", Network: vpc, Direction: "INGRESS",
				TargetServiceAccounts: []string{"web@proj-a.iam.gserviceaccount.com"},
				SourceServiceAccounts: []string{"bastion@proj-a.iam.gserviceaccount.com"},
				Allowed:               allowTCP443(),
			},
			want: []edgeKey{{vmWeb, vmBast, gcpgraph.EdgeAllowsIngressFrom}},
		},
		{
			name: "egress with source tags", bastion: true,
			rule: gcpcontent.Firewall{
				Name: "egress-with-sources", Network: vpc, Direction: "EGRESS",
				TargetTags: []string{"web"},
				SourceTags: []string{"bastion"},
				Allowed:    allowTCP443(),
			},
		},
		{
			name: "disabled",
			rule: gcpcontent.Firewall{
				Name: "off", Network: vpc, Direction: "INGRESS", Disabled: true,
				SourceRanges: []string{"0.0.0.0/0"}, Allowed: allowTCP443(),
			},
		},
		{
			name: "deny only",
			rule: gcpcontent.Firewall{
				Name: "deny", Network: vpc, Direction: "INGRESS",
				SourceRanges: []string{"0.0.0.0/0"},
				Denied:       []gcpcontent.FirewallRule{{Protocol: "tcp"}},
			},
		},
		{
			name: "target and source match one instance",
			rule: gcpcontent.Firewall{
				Name: "self", Network: vpc, Direction: "INGRESS",
				TargetTags: []string{"web"}, SourceTags: []string{"web"},
				Allowed: allowTCP443(),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resources := []gcpgraph.Resource{webInstance(t)}
			if tc.bastion {
				resources = append(resources, bastionInstance(t))
			}
			resources = append(resources, firewallResource(t, tc.rule.Name, tc.rule))
			got, err := resolve.Firewall(gcpgraph.Result{Resources: resources})
			if err != nil {
				t.Fatalf("Firewall: %v", err)
			}
			if !sameEdges(got.Relations, tc.want) {
				t.Errorf("Firewall(%s rule) = %v, want exactly %v", tc.name, edgeKeys(got.Relations), tc.want)
			}
		})
	}
}
