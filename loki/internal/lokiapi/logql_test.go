// SPDX-License-Identifier: Apache-2.0

package lokiapi

import "testing"

// logql_test.go — the query one collect sends.

// TestBuildLogQL holds every exact query a collect can send. The level filter
// is excluded from the selector because severity is derived from the line BODY
// on this side, so selecting on a `level` LABEL would drop every entry whose
// level is in its body, which is most of them; with only a level filter there
// is nothing to select, so the query falls back rather than sending `{}`, which
// Loki refuses. The structured filters reach this collector from a tool call,
// so they are untrusted in exactly the way a query parameter is: both the name
// and the value lose every character that could close the matcher or open a new
// stage, and the VALUE sanitizer keeps spaces and '=', which are harmless inside
// the quoted matcher the value is rendered into.
func TestBuildLogQL(t *testing.T) {
	cases := []struct {
		name string
		q    Query
		want string
	}{
		{
			name: "a verbatim selector is used as written",
			q:    Query{Selector: `{app="checkout", env="prod"}`},
			want: `{app="checkout", env="prod"}`,
		},
		{
			name: "a verbatim selector wins over the structured fields",
			q:    Query{Selector: `{app="checkout"}`, Source: "prod", FieldFilters: map[string]string{"pod": "p1"}},
			want: `{app="checkout"}`,
		},
		{
			name: "the source becomes a namespace matcher",
			q:    Query{Source: "prod"},
			want: `{namespace="prod"}`,
		},
		{
			name: "field filters are mapped to this provider's own label names",
			q:    Query{FieldFilters: map[string]string{"service": "checkout", "host": "n1"}},
			want: `{node="n1", service_name="checkout"}`,
		},
		{
			name: "an unmapped field passes through, because a Loki's labels are its operator's",
			q:    Query{FieldFilters: map[string]string{"tier": "gold"}},
			want: `{tier="gold"}`,
		},
		{
			name: "nothing to select falls back to every namespaced stream",
			q:    Query{},
			want: `{namespace=~".+"}`,
		},
		{
			name: "a blank selector falls back, because an operator who sent one meant to send none",
			q:    Query{Selector: "   "},
			want: `{namespace=~".+"}`,
		},
		{
			name: "the level filter does not reach the selector",
			q:    Query{FieldFilters: map[string]string{"level": "error", "pod": "p1"}},
			want: `{pod="p1"}`,
		},
		{
			name: "a level filter alone falls back",
			q:    Query{FieldFilters: map[string]string{"level": "error"}},
			want: `{namespace=~".+"}`,
		},
		{
			name: "a field name and value lose every character that could escape the matcher",
			q:    Query{FieldFilters: map[string]string{`pod"} | drop __error__ | {x="`: `p1"} or {y="`}},
			want: `{poddrop__error__x="p1 or y="}`,
		},
		{
			name: "a field name that sanitizes to nothing is dropped",
			q:    Query{FieldFilters: map[string]string{`{}"'`: "v", "pod": "p1"}},
			want: `{pod="p1"}`,
		},
		{name: "a text filter becomes a line filter", q: Query{Source: "prod", TextFilter: "timeout"}, want: `{namespace="prod"} |= "timeout"`},
		{name: "a text filter is quoted, so a quote inside it cannot escape", q: Query{Source: "prod", TextFilter: `say "hi"`}, want: `{namespace="prod"} |= "say \"hi\""`},
		{name: "a raw query is appended verbatim", q: Query{Source: "prod", RawQuery: `| json | line_format "{{.msg}}"`}, want: `{namespace="prod"} | json | line_format "{{.msg}}"`},
		{name: "both are appended in order", q: Query{Source: "prod", TextFilter: "timeout", RawQuery: "| json"}, want: `{namespace="prod"} |= "timeout" | json`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := BuildLogQL(tc.q); got != tc.want {
				t.Fatalf("BuildLogQL = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestMatchersAreSortedForDeterminism. The matchers come out of a Go map, so
// without the sort two collects over identical input would send different query
// strings. Fifty runs over a three-matcher set is what makes the failure
// certain rather than occasional.
func TestMatchersAreSortedForDeterminism(t *testing.T) {
	q := Query{FieldFilters: map[string]string{"pod": "p1", "container": "c1", "namespace": "n1"}}
	want := `{container="c1", namespace="n1", pod="p1"}`
	for i := range 50 {
		if got := BuildLogQL(q); got != want {
			t.Fatalf("run %d: BuildLogQL = %q, want %q", i, got, want)
		}
	}
}
