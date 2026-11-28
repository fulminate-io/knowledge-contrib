// SPDX-License-Identifier: Apache-2.0

package logpipe

import (
	"crypto/sha256"
	"fmt"
	"testing"
	"time"
)

// drain_test.go — clustering, and the template id's documented preimage.

func at(offset time.Duration) time.Time {
	return time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC).Add(offset)
}

func msg(text string, offset time.Duration) Entry {
	return Entry{Timestamp: at(offset), Severity: SeverityInfo, Message: text}
}

// TestTemplateIDIsTheDocumentedPreimage asserts the id against sha256 computed
// HERE from the documented rule — the first 16 bytes of sha256(pattern), hex —
// rather than against TemplateID's own output. An id checked against the
// function that produced it agrees with any rule.
func TestTemplateIDIsTheDocumentedPreimage(t *testing.T) {
	const pattern = "disk pressure detected"
	sum := sha256.Sum256([]byte(pattern))
	want := fmt.Sprintf("%x", sum[:16])
	got := TemplateID(pattern)
	if len(got) != 32 {
		t.Fatalf("TemplateID(%q) = %q is %d hex characters, want 32 (16 bytes)", pattern, got, len(got))
	}
	if got != want {
		t.Fatalf("TemplateID(%q) = %q, want %q", pattern, got, want)
	}
}

func TestDrainClustersMessagesByShape(t *testing.T) {
	t.Run("one entry makes one template", func(t *testing.T) {
		d := NewDrainEngine(DefaultDrainConfig())
		if tpl := d.AddMessage(msg("service checkout started", 0)); tpl == nil {
			t.Fatal("no template")
		}
		if n := len(d.Templates()); n != 1 {
			t.Fatalf("templates = %d, want 1", n)
		}
	})

	// A cluster's pattern is the product of the merges it has seen so far, so
	// arrival order could change it. The two orders converge on one literal
	// pattern and one id here, and both are asserted, so a change that broke
	// the convergence is visible.
	t.Run("same-shape-merges-in-either-arrival-order", func(t *testing.T) {
		const want = "service checkout started <*>"
		for _, order := range [][2]string{
			{"service checkout started ok", "service checkout started fine"},
			{"service checkout started fine", "service checkout started ok"},
		} {
			d := NewDrainEngine(DefaultDrainConfig())
			a := d.AddMessage(msg(order[0], 0))
			b := d.AddMessage(msg(order[1], time.Second))
			if a != b || len(d.Templates()) != 1 {
				t.Fatalf("%q then %q produced %d clusters, want 1", order[0], order[1], len(d.Templates()))
			}
			if a.Pattern != want {
				t.Fatalf("%q then %q merged to pattern %q, want %q", order[0], order[1], a.Pattern, want)
			}
			if a.ID != TemplateID(want) {
				t.Fatalf("%q then %q merged to id %q, want the id of %q", order[0], order[1], a.ID, want)
			}
			if a.Count != 2 {
				t.Fatalf("count = %d, want 2", a.Count)
			}
		}
	})

	t.Run("two entries of different shapes do not merge", func(t *testing.T) {
		d := NewDrainEngine(DefaultDrainConfig())
		d.AddMessage(msg("service checkout started ok", 0))
		d.AddMessage(msg("cache eviction ran twice", time.Second))
		if n := len(d.Templates()); n != 2 {
			t.Fatalf("templates = %d, want 2", n)
		}
	})

	// THE PREFIX TREE SEPARATES BEFORE SIMILARITY IS EVER SCORED, and this is
	// the cell that surprises: the two messages below agree at three of four
	// positions, which is far above the 0.4 threshold, and they still produce
	// two templates — the tree branches on the first MaxDepth-1 tokens, and
	// they differ at token 1, so they never reach a common leaf to be compared.
	// A reader who knows only the threshold predicts one template here.
	t.Run("similar messages differing inside the tree depth do not merge", func(t *testing.T) {
		d := NewDrainEngine(DefaultDrainConfig())
		a := d.AddMessage(msg("service checkout started ok", 0))
		b := d.AddMessage(msg("service payments started ok", time.Second))
		if a == b {
			t.Fatal("the two messages merged; they differ at token 1, which is inside the tree's branching depth")
		}
		if n := len(d.Templates()); n != 2 {
			t.Fatalf("templates = %d, want 2", n)
		}
	})

	t.Run("an empty message produces no template", func(t *testing.T) {
		d := NewDrainEngine(DefaultDrainConfig())
		if tpl := d.AddMessage(msg("   ", 0)); tpl != nil {
			t.Fatalf("a whitespace-only message produced template %q", tpl.ID)
		}
		if n := len(d.Templates()); n != 0 {
			t.Fatalf("templates = %d, want 0", n)
		}
	})
}

// TestDrainTokenCountBucketsAreDisjoint asserts the first-level branch: two
// messages in different buckets never compare, so they cannot merge however
// similar their words are.
func TestDrainTokenCountBucketsAreDisjoint(t *testing.T) {
	for _, tc := range []struct {
		n    int
		want string
	}{
		{n: 1, want: "short"}, {n: 3, want: "short"}, {n: 4, want: "medium"}, {n: 8, want: "medium"},
		{n: 9, want: "long"}, {n: 15, want: "long"}, {n: 16, want: "vlong"}, {n: 100, want: "vlong"},
	} {
		if got := tokenCountBucket(tc.n); got != tc.want {
			t.Fatalf("tokenCountBucket(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}

	// The boundary in the engine: three tokens against four, same words.
	d := NewDrainEngine(DefaultDrainConfig())
	d.AddMessage(msg("a b c", 0))
	d.AddMessage(msg("a b c d", time.Second))
	if n := len(d.Templates()); n != 2 {
		t.Fatalf("templates = %d, want 2; a three-token and a four-token message are in different buckets", n)
	}
}

// TestTemplateIDMovesWhenTheClusterBroadens is the property the carry-forward
// diff rests on, asserted rather than assumed away. It is the OPPOSITE of what
// a stability assertion would say, and asserting stability here would make the
// test wrong rather than the code.
func TestTemplateIDMovesWhenTheClusterBroadens(t *testing.T) {
	d := NewDrainEngine(DefaultDrainConfig())
	tpl := d.AddMessage(msg("service checkout started ok", 0))
	before := tpl.ID
	if before != TemplateID("service checkout started ok") {
		t.Fatalf("the id before the merge is not the id of its own pattern")
	}

	d.AddMessage(msg("service checkout started fine", time.Second))
	if tpl.ID == before {
		t.Fatalf("the id stayed %q after a merge broadened the pattern to %q", before, tpl.Pattern)
	}
	if want := TemplateID("service checkout started <*>"); tpl.ID != want {
		t.Fatalf("the id after the merge = %q, want the id of the broadened pattern %q", tpl.ID, want)
	}
}

// TestSeverityRaisesButNeverFalls covers the raise rule on the template.
func TestSeverityRaisesButNeverFalls(t *testing.T) {
	d := NewDrainEngine(DefaultDrainConfig())
	tpl := d.AddMessage(Entry{Timestamp: at(0), Severity: SeverityWarn, Message: "disk pressure detected"})
	d.AddMessage(Entry{Timestamp: at(time.Second), Severity: SeverityError, Message: "disk pressure detected"})
	if tpl.Severity != SeverityError {
		t.Fatalf("severity = %q, want %q after an ERROR entry joined a WARN template", tpl.Severity, SeverityError)
	}
	d.AddMessage(Entry{Timestamp: at(2 * time.Second), Severity: SeverityDebug, Message: "disk pressure detected"})
	if tpl.Severity != SeverityError {
		t.Fatalf("severity fell to %q when a DEBUG entry joined; the raise is one-way", tpl.Severity)
	}
}

// TestPreProcessReplacesEachHighCardinalityClass covers every regex, because
// each one decides pattern text and therefore template identity.
func TestPreProcessReplacesEachHighCardinalityClass(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{name: "uuid", in: "id 7c9e6679-7425-40de-944b-e07fc1f90ae7 done", want: "id <*> done"},
		{name: "rfc3339 timestamp", in: "at 2026-09-07T12:00:00Z done", want: "at <*> done"},
		{name: "clock time", in: "at 12:00:00 done", want: "at <*> done"},
		{name: "epoch millis", in: "at 1788802640167 done", want: "at <*> done"},
		{name: "ipv4", in: "from 10.0.12.4 done", want: "from <*> done"},
		// A hex id with no ten-digit run, because the timestamp regex claims a
		// run of ten to thirteen digits and would take it first.
		{name: "long hex", in: "sha a1b2c3d4e5f6a7b8c9 done", want: "sha <*> done"},
		{name: "long number", in: "port 65535 done", want: "port <*> done"},
		{name: "short number is kept", in: "worker 7 done", want: "worker 7 done"},
		{name: "url becomes a named marker", in: "get https://example.com/a/very/long/path/here done", want: "get <url> done"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := PreProcess(tc.in); got != tc.want {
				t.Fatalf("PreProcess(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// The classes below are enumerated from THE PARITY TARGET'S OWN SUITE,
// cmd/knowledge/internal/collector/logs/drain_test.go, rather than from the
// prefill's list. That list named five input classes and this engine has
// eleven; the four it omitted are the cluster cap, the first-and-last-seen
// tracking, the example-variable capture and the two scoring units, and a suite
// shaped by the list had none of them.

// TestSimilarityScoresEachTokenRelation is the scoring function itself, which
// decides every merge. The six cells are the parity suite's own.
func TestSimilarityScoresEachTokenRelation(t *testing.T) {
	cases := []struct {
		name string
		a, b []string
		want float64
	}{
		{name: "identical", a: []string{"GET", "/api", "200"}, b: []string{"GET", "/api", "200"}, want: 1.0},
		{name: "one difference", a: []string{"GET", "/api", "200"}, b: []string{"GET", "/api", "404"}, want: 2.0 / 3.0},
		{name: "all different", a: []string{"GET", "/api", "200"}, b: []string{"POST", "/users", "500"}, want: 0.0},
		{name: "a wildcard on either side matches", a: []string{"GET", Wildcard, "200"}, b: []string{"GET", "/api", "200"}, want: 1.0},
		{name: "different lengths never compare", a: []string{"GET", "/api"}, b: []string{"GET", "/api", "200"}, want: 0.0},
		{name: "two empty slices score zero, not one", a: []string{}, b: []string{}, want: 0.0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := similarity(tc.a, tc.b); got != tc.want {
				t.Fatalf("similarity(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

// TestMergeTokensWidensOnlyWhereTheyDisagree covers the merge itself: a position
// the two agree on survives, a position they differ on becomes a wildcard, and a
// wildcard already in the template is not narrowed back by a concrete token.
func TestMergeTokensWidensOnlyWhereTheyDisagree(t *testing.T) {
	cases := []struct {
		name             string
		template, tokens []string
		want             []string
	}{
		{name: "an existing wildcard is kept", template: []string{"GET", "/api", Wildcard, "200"}, tokens: []string{"GET", "/api", "789", "200"},
			want: []string{"GET", "/api", Wildcard, "200"}},
		{name: "a disagreement becomes a wildcard", template: []string{"GET", "/api", "404"}, tokens: []string{"GET", "/api", "200"},
			want: []string{"GET", "/api", Wildcard}},
		{name: "full agreement changes nothing", template: []string{"GET", "/api"}, tokens: []string{"GET", "/api"}, want: []string{"GET", "/api"}},
		{name: "a wildcard in the MESSAGE keeps the template's token", template: []string{"GET", "/api"}, tokens: []string{"GET", Wildcard},
			want: []string{"GET", "/api"}},
		{name: "different lengths return the template untouched", template: []string{"GET", "/api"}, tokens: []string{"GET", "/api", "200"},
			want: []string{"GET", "/api"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := mergeTokens(tc.template, tc.tokens)
			if len(got) != len(tc.want) {
				t.Fatalf("mergeTokens = %v, want %v", got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("mergeTokens = %v, want %v", got, tc.want)
				}
			}
		})
	}
}

// TestExampleVarsAreCapturedFromSubsequentMessages covers the example capture and
// its cap. The FIRST message creates the template and contributes none, because
// there is nothing yet to differ from.
func TestExampleVarsAreCapturedFromSubsequentMessages(t *testing.T) {
	d := NewDrainEngine(DefaultDrainConfig())
	// Numeric ids so every message walks the same wildcard path in the tree.
	tpl := d.AddMessage(msg("user id1001 logged in successfully", 0))
	if len(tpl.ExampleVars) != 0 {
		t.Fatalf("the first message contributed %v; it creates the template and differs from nothing", tpl.ExampleVars)
	}
	for i, m := range []string{"user id2002 logged in successfully", "user id3003 logged in successfully"} {
		if got := d.AddMessage(msg(m, time.Duration(i+1)*time.Second)); got != tpl {
			t.Fatalf("message %q did not join the first cluster", m)
		}
	}
	if len(tpl.ExampleVars) == 0 {
		t.Fatal("no example variables were captured from the later messages")
	}

	// AND THE CAP HOLDS: past maxExampleVars rows nothing more is retained, so a
	// template of a high-volume shape does not grow without bound.
	for i := range 20 {
		d.AddMessage(msg(fmt.Sprintf("user id%d logged in successfully", 4004+i), time.Duration(i+3)*time.Second))
	}
	if len(tpl.ExampleVars) > maxExampleVars {
		t.Fatalf("example variables = %d rows, want at most %d", len(tpl.ExampleVars), maxExampleVars)
	}
}

// TestFirstSeenAndLastSeenTrackTheExtremesUnderOutOfOrderArrival is the class the
// prefill's list omitted and the parity suite carries.
//
// THE EXPECTATIONS ARE LITERAL TIMES, not the template's own fields, and the
// arrival order is deliberately neither ascending nor descending: a FirstSeen
// that tracked the latest, or a LastSeen frozen at the first message, both
// satisfy an assertion written against whatever the producer stored.
func TestFirstSeenAndLastSeenTrackTheExtremesUnderOutOfOrderArrival(t *testing.T) {
	middle := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	latest := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	earliest := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)

	d := NewDrainEngine(DefaultDrainConfig())
	for _, ts := range []time.Time{middle, latest, earliest} {
		d.AddMessage(Entry{Timestamp: ts, Severity: SeverityInfo, Message: "server started on port 8080"})
	}
	templates := d.Templates()
	if len(templates) != 1 {
		t.Fatalf("templates = %d, want 1", len(templates))
	}
	tpl := templates[0]
	if !tpl.FirstSeen.Equal(earliest) {
		t.Fatalf("FirstSeen = %s, want the EARLIEST entry %s", tpl.FirstSeen, earliest)
	}
	if !tpl.LastSeen.Equal(latest) {
		t.Fatalf("LastSeen = %s, want the LATEST entry %s", tpl.LastSeen, latest)
	}
}

// TestAZeroTimestampMovesNeitherBound covers updateTimeRange's own guard: an
// entry carrying no timestamp must not pull FirstSeen back to the zero time.
func TestAZeroTimestampMovesNeitherBound(t *testing.T) {
	known := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	d := NewDrainEngine(DefaultDrainConfig())
	d.AddMessage(Entry{Timestamp: known, Severity: SeverityInfo, Message: "server started on port 8080"})
	d.AddMessage(Entry{Severity: SeverityInfo, Message: "server started on port 9090"})

	tpl := d.Templates()[0]
	if !tpl.FirstSeen.Equal(known) || !tpl.LastSeen.Equal(known) {
		t.Fatalf("the range moved to %s..%s when a zero-timestamped entry joined; want %s twice",
			tpl.FirstSeen, tpl.LastSeen, known)
	}
}
