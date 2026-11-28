// SPDX-License-Identifier: Apache-2.0

package resolve_test

import (
	"cmp"
	"maps"
	"slices"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpcontent"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpgraph"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/resolve"
)

// groups_test.go — the ONE resolver that REWRITES the walk instead of adding to
// it: an IAM binding naming a group placeholder is re-targeted onto the group's
// node AND the placeholder edge is dropped. Skipping the drop half leaves a
// permanently dangling endpoint that no membership assertion ever notices, so
// both halves are asserted in the same case.

const groupID = "groups/01abcdef"

const groupEmail = "team@example.com"

func groupResource(t *testing.T) gcpgraph.Resource {
	t.Helper()
	email := groupEmail
	return gcpgraph.Resource{
		ID: groupID, Name: email, ResourceType: gcpgraph.ResourceTypeCloudIdentityGroup,
		Metadata: map[string]string{"email": email},
		Content:  mustMarshal(t, gcpcontent.Generic{Name: email}),
	}
}

// TestIAMBindingGroupsRewritesOnlyACollectedGroupPlaceholder compares the whole
// relation list each row yields, method and metadata included, and requires
// every resource to pass through. A placeholder for a collected group is
// re-targeted onto the group node with the placeholder dropped, once however
// often it repeats; a placeholder for an uncollected group, a grant already
// naming the group node, and every other relation pass through unchanged, as
// does the whole walk when no group is collected.
func TestIAMBindingGroupsRewritesOnlyACollectedGroupPlaceholder(t *testing.T) {
	placeholder := gcpgraph.Relation{From: "roles/viewer", To: "group:team@example.com", Type: gcpgraph.EdgeGrants}
	retargeted := gcpgraph.Relation{
		From: "roles/viewer", To: groupID, Type: gcpgraph.EdgeGrants, Method: resolve.MethodIAMGroupResolve,
	}
	for _, tc := range []struct {
		name      string
		resources func(t *testing.T) []gcpgraph.Resource
		relations []gcpgraph.Relation
		want      []gcpgraph.Relation
	}{
		{
			name:      "collected group",
			resources: func(t *testing.T) []gcpgraph.Resource { return []gcpgraph.Resource{groupResource(t)} },
			relations: []gcpgraph.Relation{placeholder},
			want:      []gcpgraph.Relation{retargeted},
		},
		{
			name:      "uncollected group",
			resources: func(t *testing.T) []gcpgraph.Resource { return []gcpgraph.Resource{groupResource(t)} },
			relations: []gcpgraph.Relation{{From: "roles/viewer", To: "group:other@example.com", Type: gcpgraph.EdgeGrants}},
			want:      []gcpgraph.Relation{{From: "roles/viewer", To: "group:other@example.com", Type: gcpgraph.EdgeGrants}},
		},
		{
			name:      "other relations",
			resources: func(t *testing.T) []gcpgraph.Resource { return []gcpgraph.Resource{groupResource(t)} },
			relations: []gcpgraph.Relation{
				{From: "a", To: "b", Type: gcpgraph.EdgeBoundTo},
				placeholder,
				{From: "c", To: "user:someone@example.com", Type: gcpgraph.EdgeGrants},
			},
			want: []gcpgraph.Relation{
				{From: "a", To: "b", Type: gcpgraph.EdgeBoundTo},
				retargeted,
				{From: "c", To: "user:someone@example.com", Type: gcpgraph.EdgeGrants},
			},
		},
		{
			name:      "already resolved grant",
			resources: func(t *testing.T) []gcpgraph.Resource { return []gcpgraph.Resource{groupResource(t)} },
			relations: []gcpgraph.Relation{{
				From: "roles/viewer", To: groupID, Type: gcpgraph.EdgeGrants,
				Metadata: map[string]string{"role_name": "roles/viewer"},
			}},
			want: []gcpgraph.Relation{{
				From: "roles/viewer", To: groupID, Type: gcpgraph.EdgeGrants,
				Metadata: map[string]string{"role_name": "roles/viewer"},
			}},
		},
		{
			name:      "repeated binding",
			resources: func(t *testing.T) []gcpgraph.Resource { return []gcpgraph.Resource{groupResource(t)} },
			relations: []gcpgraph.Relation{placeholder, placeholder},
			want:      []gcpgraph.Relation{retargeted},
		},
		{
			name:      "no groups collected",
			resources: func(*testing.T) []gcpgraph.Resource { return nil },
			relations: []gcpgraph.Relation{placeholder},
			want:      []gcpgraph.Relation{placeholder},
		},
		{
			name: "resources only",
			resources: func(t *testing.T) []gcpgraph.Resource {
				return []gcpgraph.Resource{
					groupResource(t),
					{ID: "projects/proj-a/topics/t", ResourceType: gcpgraph.ResourceTypePubSubTopic},
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := gcpgraph.Result{Resources: tc.resources(t), Relations: tc.relations}
			got := resolve.IAMBindingGroups(in)
			if !sameRelations(got.Relations, tc.want) {
				t.Errorf("IAMBindingGroups(%s) relations = %+v, want %+v", tc.name, got.Relations, tc.want)
			}
			if len(got.Resources) != len(in.Resources) {
				t.Errorf("IAMBindingGroups(in) = %d resources, want %d", len(got.Resources), len(in.Resources))
			}
		})
	}
}

// sameRelations reports whether got and want hold the same relations, compared
// on From, To, Type, Method and Metadata, in any order.
func sameRelations(got, want []gcpgraph.Relation) bool {
	if len(got) != len(want) {
		return false
	}
	byKey := func(a, b gcpgraph.Relation) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To), cmp.Compare(a.Type, b.Type))
	}
	g, w := slices.Clone(got), slices.Clone(want)
	slices.SortFunc(g, byKey)
	slices.SortFunc(w, byKey)
	return slices.EqualFunc(g, w, func(a, b gcpgraph.Relation) bool {
		return a.From == b.From && a.To == b.To && a.Type == b.Type && a.Method == b.Method &&
			maps.Equal(a.Metadata, b.Metadata)
	})
}
