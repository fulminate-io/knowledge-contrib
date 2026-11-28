// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fulminate-io/knowledge-contrib/notion/internal/notionapi"
	"github.com/fulminate-io/knowledge-contrib/notion/internal/walk"
)

func limited(status int, retryAfter string) answer {
	return answer{status: status, retryAfter: retryAfter, body: errorBody(status, "rate_limited", "You have been rate limited. Please try again in a few minutes.")}
}

// TestEachReadOutcomeIsRetriedOrMarkedIncomplete holds one row per outcome of
// one read that does not end the collect. A 429 or a 529 naming a Retry-After
// is waited out and retried, and the walk completes. A persistent 429, a 429
// without Retry-After, and a Retry-After beyond the retry deadline, not a
// number, or negative each end the read as incomplete, keep the rest of the
// walk, and record only the waits the rule allows. A descendant page the token
// cannot read loses that page only.
func TestEachReadOutcomeIsRetriedOrMarkedIncomplete(t *testing.T) {
	kale := blocksKey(blockKale, "")
	kaleReason := func(why string) []string {
		return []string{"/blocks/" + blockKale + "/children", "429", why}
	}
	for _, c := range []struct {
		name    string
		key     string
		answers []answer
		// wantComplete is the walk's verdict; wantReason is what an incomplete
		// verdict's reason names.
		wantComplete bool
		wantReason   []string
		// wantWaits and wantCount are checked when wantCount is set: the waits
		// the client recorded and how often the key was requested.
		wantWaits []time.Duration
		wantCount int
		// kept, when set, is a page node the rest of the walk must still carry.
		kept string
	}{
		{name: "429_retried", key: kale, answers: []answer{limited(http.StatusTooManyRequests, "5"), corpus()[kale][0]},
			wantComplete: true, wantWaits: []time.Duration{5 * time.Second}, wantCount: 2},
		// THE ONLY CHECK that 529 is retried like 429.
		{name: "529_retried", key: kale, answers: []answer{limited(notionapi.StatusServiceOverload, "5"), corpus()[kale][0]},
			wantComplete: true, wantWaits: []time.Duration{5 * time.Second}, wantCount: 2},
		{name: "persistent_429", key: kale, answers: []answer{limited(http.StatusTooManyRequests, "1")},
			wantReason: kaleReason("3 attempts"), wantWaits: []time.Duration{time.Second, time.Second},
			wantCount: notionapi.MaxAttempts, kept: "notion:page:" + rowOne},
		{name: "429_without_Retry-After", key: kale, answers: []answer{limited(http.StatusTooManyRequests, "")},
			wantReason: kaleReason("no Retry-After"), wantCount: 1, kept: "notion:page:" + rowOne},
		{name: "Retry-After_beyond_the_deadline", key: kale, answers: []answer{limited(http.StatusTooManyRequests, "180")},
			wantReason: kaleReason("180"), wantCount: 1, kept: "notion:page:" + rowOne},
		{name: "Retry-After_not_a_number", key: kale, answers: []answer{limited(http.StatusTooManyRequests, "soon")},
			wantReason: kaleReason("not a whole number"), wantCount: 1, kept: "notion:page:" + rowOne},
		{name: "negative_Retry-After", key: kale, answers: []answer{limited(http.StatusTooManyRequests, "-3")},
			wantReason: kaleReason("negative"), wantCount: 1, kept: "notion:page:" + rowOne},
		{name: "a_descendant_not_found", key: pageKey(pageSub),
			answers:    []answer{{status: http.StatusNotFound, body: errorBody(404, "object_not_found", "Could not find page.")}},
			wantReason: []string{"page " + pageSub}, kept: "notion:page:" + pageRoadmap},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, withRoute(c.key, c.answers...))
			res := f.mustWalk(t, fullParams())
			if res.Complete.IsComplete() != c.wantComplete {
				t.Fatalf("the walk reported complete=%v, want %v: %s", res.Complete.IsComplete(), c.wantComplete,
					res.Complete.Reason())
			}
			for _, want := range c.wantReason {
				if !strings.Contains(res.Complete.Reason(), want) {
					t.Errorf("the reason does not name %q: %s", want, res.Complete.Reason())
				}
			}
			if c.wantCount != 0 {
				if !slices.Equal(f.waits, c.wantWaits) {
					t.Errorf("recorded waits %v, want %v", f.waits, c.wantWaits)
				}
				if n := f.count(c.key); n != c.wantCount {
					t.Errorf("the limited read was requested %d times, want %d", n, c.wantCount)
				}
			}
			if c.kept == "" {
				return
			}
			if _, kept := nodesOfType(res, walk.NodePage)[c.kept]; !kept {
				t.Errorf("the rest of the walk was not kept: %s is missing", c.kept)
			}
		})
	}
}

// TestRefusalsFailTheCollectNamingTheCause holds one row per refusal that
// ends the collect: the error names the cause, the refused route is requested
// once, and no wait is recorded. A named page's 404 fails the collect, where a
// descendant's marks it incomplete. A 400 on a query that sent the collect's
// filter names that filter's param.
func TestRefusalsFailTheCollectNamingTheCause(t *testing.T) {
	filterRefused := cappedRoutes(answer{status: http.StatusBadRequest,
		body: errorBody(400, "validation_error", "Could not find property with name or id: Status.")})
	for _, c := range []struct {
		name   string
		key    string
		answer answer
		// routes and params, when set, replace the corpus with the route already
		// in place and fullParams.
		routes    map[string][]answer
		params    *walk.Params
		wants     []string
		wantCount int
	}{
		{name: "401", key: pageKey(pageRoadmap),
			answer: answer{status: http.StatusUnauthorized, body: errorBody(401, "unauthorized", "API token is invalid.")},
			wants:  []string{"unauthorized", walk.TokenVariable}, wantCount: 1},
		{name: "403_on_comments", key: commentsKey(pageRoadmap, ""),
			answer: answer{status: http.StatusForbidden, body: errorBody(403, "restricted_resource", "Insufficient permissions for this endpoint.")},
			wants:  []string{"/comments", "restricted_resource", "Insufficient permissions for this endpoint."}, wantCount: 1},
		{name: "blocked_connection", key: pageKey(pageRoadmap),
			answer: answer{status: http.StatusTooManyRequests, retryAfter: "1", body: `{"object": "error", "status": 429, "code": "rate_limited",
				"message": "This connection's API access has been restricted.", "additional_data": {"rate_limit_reason": "public_api_request_blocked"}}`},
			wants: []string{notionapi.BlockedReason}, wantCount: 1},
		{name: "named_page_not_found", key: pageKey(pageRoadmap),
			answer: answer{status: http.StatusNotFound, body: errorBody(404, "object_not_found", "Could not find page.")},
			wants:  []string{pageRoadmap, "not shared with or visible to"}, wantCount: 1},
		{name: "unknown_4xx", key: pageKey(pageRoadmap),
			answer: answer{status: http.StatusConflict, body: errorBody(409, "conflict_error", "Transaction could not be completed.")},
			wants:  []string{"409", "conflict_error"}, wantCount: 1},
		{name: "a_filter_notion_refuses", key: queryKey(sourceCapped, ""), routes: filterRefused,
			params: new(cappedParams(t)), wants: []string{"params.data_sources[0].filter", "validation_error"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			routes, params := c.routes, fullParams()
			if routes == nil {
				routes = withRoute(c.key, c.answer)
			}
			if c.params != nil {
				params = *c.params
			}
			f := newFixture(t, routes)
			res, err := f.walkWith(t.Context(), t, params)
			if err == nil {
				t.Fatalf("got a result with %d nodes and no error, want the collect to fail", len(res.Nodes))
			}
			for _, want := range c.wants {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the error does not name %q: %v", want, err)
				}
			}
			if c.wantCount != 0 {
				if n := f.count(c.key); n != c.wantCount {
					t.Errorf("%s was requested %d times, want %d", c.key, n, c.wantCount)
				}
			}
			if len(f.waits) != 0 {
				t.Errorf("a refusal recorded waits %v", f.waits)
			}
		})
	}
}

// TestWalkCompleteIsTruthful: a 5xx in mid-pagination and a cancel each make
// the walk incomplete and keep what was read; empty reads are complete.
func TestWalkCompleteIsTruthful(t *testing.T) {
	t.Run("MidPagination5xx", func(t *testing.T) {
		f := newFixture(t, withRoute(blocksKey(pageRoadmap, "c2Vjb25kLXBhZ2U"), answer{status: http.StatusBadGateway, body: "bad gateway"}))
		res := f.mustWalk(t, fullParams())
		if res.Complete.IsComplete() || !strings.Contains(res.Complete.Reason(), "502") {
			t.Fatalf("got complete=%v reason %q, want incomplete naming 502", res.Complete.IsComplete(), res.Complete.Reason())
		}
		if got := nodesOfType(res, walk.NodePage)["notion:page:"+pageRoadmap].Content; !strings.Contains(got, "Lacinato kale") {
			t.Errorf("the first block page was not kept: %q", got)
		}
	})
	t.Run("CancelDuringAWait", func(t *testing.T) {
		k := blocksKey(blockKale, "")
		f := newFixture(t, withRoute(k, limited(http.StatusTooManyRequests, "1")))
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		f.onWait = cancel
		res, err := f.walkWith(ctx, t, fullParams())
		if err != nil {
			t.Fatalf("got %v, want an incomplete walk", err)
		}
		if res.Complete.IsComplete() || !strings.Contains(res.Complete.Reason(), "the walk was cancelled") {
			t.Fatalf("got complete=%v reason %q, want incomplete naming the cancellation", res.Complete.IsComplete(), res.Complete.Reason())
		}
		if n := len(f.requestsWith("POST ")); n != 0 {
			t.Errorf("the cancelled walk made %d requests after the cancellation", n)
		}
	})
	t.Run("EmptyReadsAreComplete", func(t *testing.T) {
		routes := corpus()
		routes[blocksKey(pageRoadmap, "")] = []answer{ok(blockList(""))}
		routes[queryKey(sourceTasks, "")] = []answer{ok(listOf("page_or_data_source", ""))}
		routes[searchKey("nothing", "")] = []answer{ok(listOf("page_or_data_source", ""))}
		f := newFixture(t, routes)
		res := f.mustWalk(t, walk.Params{Pages: []string{pageRoadmap}, Databases: []string{databaseTasks}, TitleSearch: []string{"nothing"}})
		if !res.Complete.IsComplete() {
			t.Fatalf("empty reads reported incomplete: %s", res.Complete.Reason())
		}
		if got := nodesOfType(res, walk.NodePage)["notion:page:"+pageRoadmap].Content; got != "" {
			t.Errorf("a page with no blocks has content %q", got)
		}
	})
}

// TestParamsAreRefusedNamingTheParam: each refusal names the param path and
// makes no request.
func TestParamsAreRefusedNamingTheParam(t *testing.T) {
	for _, c := range []struct {
		name   string
		params walk.Params
		want   string
	}{
		{name: "no target", params: walk.Params{}, want: "params.pages"},
		{name: "malformed page id", params: walk.Params{Pages: []string{"not-an-id"}}, want: "params.pages[0]"},
		{name: "empty database id", params: walk.Params{Databases: []string{""}}, want: "params.databases[0]"},
		{name: "malformed data source id", params: walk.Params{DataSources: []walk.DataSourceQuery{{ID: "x"}}}, want: "params.data_sources[0].id"},
		{name: "empty title search", params: walk.Params{TitleSearch: []string{" "}}, want: "params.title_search[0]"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, corpus())
			_, err := f.walkWith(t.Context(), t, c.params)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want a refusal naming %s", err, c.want)
			}
			if n := len(f.requestsWith("")); n != 0 {
				t.Errorf("a refused collect made %d requests", n)
			}
		})
	}
}
