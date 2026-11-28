// SPDX-License-Identifier: Apache-2.0

package resolve_test

import (
	"testing"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpcontent"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpgraph"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/resolve"
)

// images_test.go — the REGISTRY-KIND axis, which has TWO populated arms.
//
// A module implementing only the Artifact Registry arm silently drops every
// legacy-registry service's edge while the edge type stays in the declared
// vocabulary, so each arm is its own case and the third cell closes the axis.

const (
	arRepoID  = "projects/proj-a/locations/us-central1/repositories/images"
	runSvcID  = "projects/proj-a/locations/us-central1/services/api"
	runSvcID2 = "projects/proj-a/locations/us-central1/services/legacy"
)

func arRepo(t *testing.T) gcpgraph.Resource {
	t.Helper()
	return gcpgraph.Resource{
		ID: arRepoID, Name: "images", ResourceType: gcpgraph.ResourceTypeArtifactRegistryRepo,
		Content: mustMarshal(t, gcpcontent.Generic{Name: "images"}),
	}
}

func runService(t *testing.T, id, name string, images ...string) gcpgraph.Resource {
	t.Helper()
	return gcpgraph.Resource{
		ID: id, Name: name, ResourceType: gcpgraph.ResourceTypeRunService,
		Content: mustMarshal(t, gcpcontent.RunService{Name: name, Images: images}),
	}
}

// TestCloudRunImagesResolvesEachRegistryKind runs one service per row against
// the collected repository proj-a/images and requires exactly the listed edges,
// each stamped with the lineage method. The Artifact Registry row also checks
// the edge carries the image reference. In the unknown-host row the first image
// carries the collected repository's path on a host neither registry claims, so
// only the registry-kind classification declines it.
func TestCloudRunImagesResolvesEachRegistryKind(t *testing.T) {
	for _, tc := range []struct {
		name      string
		svcID     string
		images    []string
		want      []edgeKey
		wantImage string
	}{
		{
			name: "artifact registry", svcID: runSvcID,
			images:    []string{"us-central1-docker.pkg.dev/proj-a/images/api:v1"},
			want:      []edgeKey{{runSvcID, arRepoID, gcpgraph.EdgeUsesImage}},
			wantImage: "us-central1-docker.pkg.dev/proj-a/images/api:v1",
		},
		{
			name: "legacy registry", svcID: runSvcID2,
			images: []string{"gcr.io/proj-a/images:v1"},
			want:   []edgeKey{{runSvcID2, arRepoID, gcpgraph.EdgeUsesImage}},
		},
		{
			name: "regional legacy host", svcID: runSvcID2,
			images: []string{"us.gcr.io/proj-a/images:v1"},
			want:   []edgeKey{{runSvcID2, arRepoID, gcpgraph.EdgeUsesImage}},
		},
		{
			name: "unknown host", svcID: runSvcID,
			images: []string{"docker.io/proj-a/images/api:v1", "docker.io/library/nginx:latest", "nginx"},
		},
		{
			name: "uncollected repository", svcID: runSvcID,
			images: []string{"us-central1-docker.pkg.dev/proj-a/elsewhere/api:v1"},
		},
		{
			name: "two images in one repository", svcID: runSvcID,
			images: []string{
				"us-central1-docker.pkg.dev/proj-a/images/api:v1",
				"us-central1-docker.pkg.dev/proj-a/images/sidecar:v1",
			},
			want: []edgeKey{{runSvcID, arRepoID, gcpgraph.EdgeUsesImage}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolve.CloudRunImages(gcpgraph.Result{Resources: []gcpgraph.Resource{
				arRepo(t),
				runService(t, tc.svcID, "svc", tc.images...),
			}})
			if err != nil {
				t.Fatalf("CloudRunImages: %v", err)
			}
			if !sameEdges(got.Relations, tc.want) {
				t.Fatalf("CloudRunImages(%v) = %v, want exactly %v", tc.images, edgeKeys(got.Relations), tc.want)
			}
			for _, r := range got.Relations {
				if r.Method != resolve.MethodImageLineage {
					t.Errorf("edge method: got %q, want %q", r.Method, resolve.MethodImageLineage)
				}
			}
			if tc.wantImage != "" && got.Relations[0].Metadata["image"] != tc.wantImage {
				t.Errorf("edge evidence should carry the image reference %q: %v", tc.wantImage, got.Relations[0].Metadata)
			}
		})
	}
}
