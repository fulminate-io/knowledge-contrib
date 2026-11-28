// SPDX-License-Identifier: Apache-2.0

package resolve_test

import (
	"testing"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpcontent"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpgraph"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/resolve"
)

// sharedvpc_test.go — a subnet whose parent VPC lives in another project.

const (
	hostVPC    = "https://www.googleapis.com/compute/v1/projects/host-proj/global/networks/shared"
	localVPC   = "https://www.googleapis.com/compute/v1/projects/proj-a/global/networks/vpc"
	localSubID = "https://www.googleapis.com/compute/v1/projects/proj-a/regions/r/subnetworks/sn"
)

// subnetResource is the one subnet every case here varies the PARENT of. The
// subnet's own identity is fixed, because what these cases are about is where
// its parent network lives.
func subnetResource(t *testing.T, parentNetwork string) gcpgraph.Resource {
	t.Helper()
	const name = "sn"
	return gcpgraph.Resource{
		ID: localSubID, Name: name, ResourceType: gcpgraph.ResourceTypeSubnetwork,
		Content: mustMarshal(t, gcpcontent.Subnetwork{
			Name: name, SelfLink: localSubID, Network: parentNetwork,
		}),
	}
}

// TestSharedVPCLinksASubnetToAForeignParentOnly varies where the subnet's
// parent network lives: in another project it yields the local half of the
// SHARED_WITH edge, in this project or unparseable it yields nothing. No row
// materializes a node. The remote half is not carried because the built-in
// resolver writes it into the host project's own graph, a cross-graph write a
// single custom graph has no mechanism for.
func TestSharedVPCLinksASubnetToAForeignParentOnly(t *testing.T) {
	for _, tc := range []struct {
		name   string
		parent string
		want   []edgeKey
	}{
		{name: "foreign parent network", parent: hostVPC,
			want: []edgeKey{{hostVPC, localSubID, gcpgraph.EdgeSharedWith}}},
		{name: "same-project parent network", parent: localVPC},
		{name: "unparseable parent network", parent: "not-a-self-link"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolve.SharedVPC("proj-a", gcpgraph.Result{Resources: []gcpgraph.Resource{
				subnetResource(t, tc.parent),
			}})
			if err != nil {
				t.Fatalf("SharedVPC: %v", err)
			}
			if !sameEdges(got.Relations, tc.want) {
				t.Errorf("SharedVPC(%s) = %v, want exactly %v", tc.name, edgeKeys(got.Relations), tc.want)
			}
			for _, r := range got.Relations {
				if r.Method != resolve.MethodSharedVPC {
					t.Errorf("edge method: got %q, want %q", r.Method, resolve.MethodSharedVPC)
				}
			}
			if len(got.Resources) != 0 {
				t.Errorf("the shared-VPC resolver materialized %d nodes; it derives edges only",
					len(got.Resources))
			}
		})
	}
}
