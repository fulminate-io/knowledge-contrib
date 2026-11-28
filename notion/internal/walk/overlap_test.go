// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/notion/internal/walk"
)

const (
	filterDone  = `{"property": "Status", "select": {"equals": "Done"}}`
	filterDoing = `{"property": "Status", "select": {"equals": "Doing"}}`
)

// filterOf decodes raw into the filter a param carries and returns it with
// its JSON encoding, which is what the fixture routes a filtered POST by.
func filterOf(t *testing.T, raw string) (map[string]any, string) {
	t.Helper()
	var filter map[string]any
	if err := json.Unmarshal([]byte(raw), &filter); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(filter)
	if err != nil {
		t.Fatal(err)
	}
	return filter, string(encoded)
}

// hitSourceRoutes serves data source sourceHit: retrieving it, and a query of
// it that answers rowOne under filterDone, rowTwo under filterDoing, and both
// unfiltered.
func hitSourceRoutes(t *testing.T) map[string][]answer {
	t.Helper()
	routes := corpus()
	_, done := filterOf(t, filterDone)
	_, doing := filterOf(t, filterDoing)
	routes[dataSourceKey(sourceHit)] = []answer{ok(fmt.Sprintf(`{"object": "data_source", "id": %q, "title": %s,
		"parent": {"type": "database_id", "database_id": %q}}`, sourceHit, rich("Roadmap tracker"), databaseTasks))}
	routes[filteredKey(queryKey(sourceHit, ""), done)] = []answer{ok(listOf("page_or_data_source", "",
		row(rowOne, "Done task", sourceHit, "2022-03-01T10:00:00.000Z")))}
	routes[filteredKey(queryKey(sourceHit, ""), doing)] = []answer{ok(listOf("page_or_data_source", "",
		row(rowTwo, "Doing task", sourceHit, "2022-03-01T11:00:00.000Z")))}
	routes[queryKey(sourceHit, "")] = []answer{ok(listOf("page_or_data_source", "",
		row(rowOne, "Done task", sourceHit, "2022-03-01T10:00:00.000Z"),
		row(rowTwo, "Doing task", sourceHit, "2022-03-01T11:00:00.000Z")))}
	return routes
}

// TestEachDataSourceReadIsQueriedOncePerDistinctFilter holds one row per way a
// data source is reached more than once, and checks the filter each query of
// sourceHit carried on the wire ("none" for an unfiltered one). Two filters on
// one data source each run, and the entries either selects are emitted. A
// title search hit on a data source the collect queried with a filter queries
// it again with no filter, and every entry is emitted. The same filter twice
// is one query, and a filtered selector after the data source was read
// unfiltered makes no query.
func TestEachDataSourceReadIsQueriedOncePerDistinctFilter(t *testing.T) {
	done, doneJSON := filterOf(t, filterDone)
	doing, doingJSON := filterOf(t, filterDoing)
	again, _ := filterOf(t, filterDone)
	for _, row := range []struct {
		name   string
		params walk.Params
		// entries requires a complete walk that emitted rowOne and rowTwo.
		entries bool
		// wantHitFilters is the filter of each query of sourceHit, in any order.
		wantHitFilters []string
		// wantArchiveQueries, when set, is how often sourceArchive was queried.
		wantArchiveQueries int
	}{
		{name: "two_filters_on_one_data_source",
			params:         walk.Params{DataSources: []walk.DataSourceQuery{{ID: sourceHit, Filter: done}, {ID: sourceHit, Filter: doing}}},
			entries:        true,
			wantHitFilters: []string{doingJSON, doneJSON}},
		{name: "a_filtered_data_source_reached_again_by_search",
			params:         walk.Params{DataSources: []walk.DataSourceQuery{{ID: sourceHit, Filter: done}}, TitleSearch: []string{"roadmap"}},
			entries:        true,
			wantHitFilters: []string{doneJSON, "none"}},
		{name: "the_same_filter_twice",
			params:         walk.Params{DataSources: []walk.DataSourceQuery{{ID: sourceHit, Filter: done}, {ID: sourceHit, Filter: again}}},
			wantHitFilters: []string{doneJSON}},
		{name: "a_filtered_selector_after_an_unfiltered_read",
			params: walk.Params{TitleSearch: []string{"roadmap"}, DataSources: []walk.DataSourceQuery{{ID: sourceArchive, Filter: done}},
				Databases: []string{databaseTasks}},
			entries:            true,
			wantHitFilters:     []string{"none"},
			wantArchiveQueries: 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			f := newFixture(t, hitSourceRoutes(t))
			res := f.mustWalk(t, row.params)
			if row.entries {
				if !res.Complete.IsComplete() {
					t.Fatalf("the walk reported incomplete: %s", res.Complete.Reason())
				}
				pages := nodesOfType(res, walk.NodePage)
				for _, id := range []string{rowOne, rowTwo} {
					if _, read := pages[walk.PageID(id)]; !read {
						t.Errorf("entry %s was not emitted; emitted %v", id, sortedKeys(pages))
					}
				}
			}
			var filters []string
			for _, r := range f.requestsWith("POST /data_sources/" + sourceHit) {
				filter, filtered := r.body["filter"]
				if !filtered {
					filters = append(filters, "none")
					continue
				}
				encoded, err := json.Marshal(filter)
				if err != nil {
					t.Fatalf("re-encoding a recorded filter: %v", err)
				}
				filters = append(filters, string(encoded))
			}
			want := slices.Clone(row.wantHitFilters)
			slices.Sort(filters)
			slices.Sort(want)
			if !slices.Equal(filters, want) {
				t.Errorf("data source %s was queried with the filters %q, want %q", sourceHit, filters, want)
			}
			if row.wantArchiveQueries == 0 {
				return
			}
			if n := len(f.requestsWith("POST /data_sources/" + sourceArchive)); n != row.wantArchiveQueries {
				t.Errorf("a filtered selector after the unfiltered database read made %d queries of the data "+
					"source in all, want %d", n, row.wantArchiveQueries)
			}
		})
	}
}

// TestAFilterThatDoesNotEncodeIsRefusedNamingItsParam.
func TestAFilterThatDoesNotEncodeIsRefusedNamingItsParam(t *testing.T) {
	f := newFixture(t, hitSourceRoutes(t))
	_, err := f.walkWith(t.Context(), t, walk.Params{DataSources: []walk.DataSourceQuery{{ID: sourceHit, Filter: map[string]any{"number": math.Inf(1)}}}})
	if err == nil || !strings.Contains(err.Error(), "params.data_sources[0].filter") || !strings.Contains(err.Error(), "does not encode as JSON") {
		t.Fatalf("got %v, want an error naming params.data_sources[0].filter", err)
	}
	if n := len(f.requestsWith("POST /data_sources/" + sourceHit)); n != 0 {
		t.Errorf("an unencodable filter made %d queries", n)
	}
}
