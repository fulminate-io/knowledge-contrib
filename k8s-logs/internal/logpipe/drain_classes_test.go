// SPDX-License-Identifier: Apache-2.0

package logpipe

import (
	"strings"
	"testing"
	"time"
)

// drain_classes_test.go — THE INPUT CLASSES THE PARITY TARGET'S OWN SUITE
// COVERS, enumerated from it rather than invented, so a class it observes and
// this module does not is a visible gap rather than an absence nobody counted.
//
// The eleven classes in cmd/knowledge/internal/collector/logs/drain_test.go:
//
//	basic clustering      lines of one shape become one template
//	different patterns    lines of different shapes become different templates
//	preprocessing         high-cardinality tokens are wildcarded first
//	similarity            the scoring function, including its two zero cases
//	merge tokens          broadening a template where it disagrees
//	empty message         a message with no tokens joins no template
//	MAX CLUSTERS          the overflow path past the cluster cap
//	template id           the id's shape and its input
//	first and last seen   a cluster's time bounds widen in both directions
//	example vars          variable values are captured from later matches
//	severity tracking     a cluster rises to its most severe member
//
// Preprocessing, empty message and severity tracking are covered in
// drain_test.go. Basic clustering is covered by TestEmittedTemplateValues and
// TestDrainFirstAndLastSeenWidenInBothDirections, different patterns by the
// cap-filling shapes of TestDrainOverflowAttributesRatherThanDropping, and the
// template id by TestEmittedTemplateValues and TestParityFixtureDerivedValues.
// The rest are below.
//
// THE OVERFLOW CLASS IS WHY THIS FILE EXISTS. Past the cluster cap, which
// template an entry is ATTRIBUTED to — and therefore which template its chunk
// is filed under — is decided entirely by handleOverflow and
// findBestGlobalMatch. Both sat at zero coverage, and a panic planted in the
// overflow path left the whole suite green. No entry is dropped there, so it is
// not a cap under the no-caps ruling; it is a correctness path that decides
// where data lands.

// TestDrainSimilarity — the scoring function, including the two inputs that
// score zero for structural reasons rather than for disagreement.
func TestDrainSimilarity(t *testing.T) {
	for _, tc := range []struct {
		name string
		a, b []string
		want float64
	}{
		{name: "identical", a: []string{"GET", "/api", "200"}, b: []string{"GET", "/api", "200"}, want: 1.0},
		{name: "one position differs", a: []string{"GET", "/api", "200"}, b: []string{"GET", "/api", "404"}, want: 2.0 / 3.0},
		{name: "every position differs", a: []string{"GET", "/api", "200"}, b: []string{"POST", "/users", "500"}, want: 0.0},
		{name: "a wildcard counts as agreement", a: []string{"GET", Wildcard, "200"}, b: []string{"GET", "/api", "200"}, want: 1.0},
		{name: "different lengths score zero", a: []string{"GET", "/api"}, b: []string{"GET", "/api", "200"}, want: 0.0},
		{name: "two empties score zero", a: []string{}, b: []string{}, want: 0.0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := similarity(tc.a, tc.b); got != tc.want {
				t.Fatalf("similarity(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

// TestDrainMergeTokens — broadening, and the length guard that cannot arise
// from the matching path but must not truncate a pattern if a future caller
// reaches it.
func TestDrainMergeTokens(t *testing.T) {
	got := mergeTokens([]string{"GET", "/api/users", Wildcard, "200"}, []string{"GET", "/api/users", "789", "200"})
	want := []string{"GET", "/api/users", Wildcard, "200"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("mergeTokens = %v, want %v", got, want)
	}

	got = mergeTokens([]string{"GET", "/api", "200"}, []string{"GET", "/api", "404"})
	want = []string{"GET", "/api", Wildcard}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("a disagreeing position did not broaden: %v, want %v", got, want)
	}

	template := []string{"GET", "/api"}
	if got := mergeTokens(template, []string{"GET", "/api", "200"}); len(got) != len(template) {
		t.Fatalf("a length mismatch changed the template to %v; it must be left alone rather than truncated", got)
	}
}

// TestDrainFirstAndLastSeenWidenInBothDirections — an entry EARLIER than the
// cluster's first must move FirstSeen back, which a one-directional update
// would not do.
func TestDrainFirstAndLastSeenWidenInBothDirections(t *testing.T) {
	middle := time.Date(2026, 9, 7, 10, 0, 0, 0, time.UTC)
	latest := middle.Add(2 * time.Hour)
	earliest := middle.Add(-2 * time.Hour)

	d := NewDrainEngine(DefaultDrainConfig())
	for _, ts := range []time.Time{middle, latest, earliest} {
		d.AddMessage(Entry{Timestamp: ts, Severity: SeverityInfo, Message: "server started on port alpha"})
	}
	templates := d.Templates()
	if len(templates) != 1 {
		t.Fatalf("%d templates, want 1", len(templates))
	}
	if !templates[0].FirstSeen.Equal(earliest) {
		t.Fatalf("FirstSeen is %s, want the earliest entry's %s", templates[0].FirstSeen, earliest)
	}
	if !templates[0].LastSeen.Equal(latest) {
		t.Fatalf("LastSeen is %s, want the latest entry's %s", templates[0].LastSeen, latest)
	}

	// A ZERO timestamp must not drag FirstSeen to the epoch for the whole
	// cluster, which is the failure the guard in updateTimeRange prevents.
	d.AddMessage(Entry{Severity: SeverityInfo, Message: "server started on port beta"})
	if !templates[0].FirstSeen.Equal(earliest) {
		t.Fatalf("an entry with no timestamp moved FirstSeen to %s", templates[0].FirstSeen)
	}
}

// TestDrainExampleVarsAreCapturedFromLaterMatches — the first entry creates the
// template, later ones contribute the values at its wildcard positions, and the
// template keeps at most maxExampleVars rows. The second message broadens the
// pattern and each later one adds a row, so six messages offer four rows and
// the cap holds the template at three.
func TestDrainExampleVarsAreCapturedFromLaterMatches(t *testing.T) {
	d := NewDrainEngine(DefaultDrainConfig())
	var tpl *Template
	// The varying token carries DIGITS so the parse tree treats it as variable
	// and routes every message to one leaf. A word that differs in a branching
	// position sends them to separate leaves and separate templates.
	for _, user := range []string{"id1001", "id2002", "id3003", "id4004", "id5005", "id6006"} {
		tpl = d.AddMessage(Entry{Timestamp: at(1), Severity: SeverityInfo,
			Message: "user " + user + " logged in successfully"})
	}
	if len(tpl.ExampleVars) == 0 {
		t.Fatalf("no example values were captured from the later matches of %q", tpl.Pattern)
	}
	if len(tpl.ExampleVars) != maxExampleVars {
		t.Fatalf("%d example rows from four later matches, want exactly the %d this template keeps",
			len(tpl.ExampleVars), maxExampleVars)
	}
	if !strings.Contains(tpl.Pattern, Wildcard) {
		t.Fatalf("the pattern %q did not broaden, so there was no wildcard position to capture from", tpl.Pattern)
	}
}

// TestDrainOverflowAttributesRatherThanDropping is the class the whole file was
// added for.
//
// Past the cluster cap an entry no longer creates a template. It merges into
// its best global match, and falls back to the newest cluster when nothing
// scores above the threshold. Both arms are driven here, because the fallback
// is what runs for a message that resembles nothing already clustered — which
// is exactly the message most likely to arrive at a saturated engine.
func TestDrainOverflowAttributesRatherThanDropping(t *testing.T) {
	cfg := DefaultDrainConfig()
	cfg.MaxClusters = 5

	d := NewDrainEngine(cfg)
	// Fill the engine with distinct shapes, one per cluster.
	shapes := []string{
		"alpha service reported a healthy status",
		"beta cache evicted an entry from the pool",
		"gamma writer flushed a segment to disk",
		"delta reader opened a snapshot for scanning",
		"epsilon planner rebuilt its routing table",
	}
	for _, msg := range shapes {
		d.AddMessage(Entry{Timestamp: at(1), Severity: SeverityInfo, Message: msg})
	}
	if got := len(d.Templates()); got != cfg.MaxClusters {
		t.Fatalf("%d templates after %d distinct shapes at a cap of %d", got, len(shapes), cfg.MaxClusters)
	}

	t.Run("a similar message merges into its best match", func(t *testing.T) {
		// THE THIRD TOKEN DIFFERS, so the message routes to a leaf holding no
		// cluster and findMatchingCluster returns nil; it agrees with the alpha
		// shape in five of six positions, so findBestGlobalMatch picks that shape.
		before := len(d.Templates())
		got := d.AddMessage(Entry{Timestamp: at(2), Severity: SeverityInfo,
			Message: "alpha service observed a healthy status"})
		if got == nil {
			t.Fatal("an overflowing entry was DROPPED; past the cap an entry is attributed, never discarded")
		}
		if len(d.Templates()) != before {
			t.Fatalf("the template count moved to %d past the cap of %d", len(d.Templates()), cfg.MaxClusters)
		}
		if !strings.Contains(got.Pattern, "alpha") {
			t.Fatalf("the overflowing entry was attributed to %q, not to the shape it resembles", got.Pattern)
		}
	})

	t.Run("a message resembling nothing takes the fallback", func(t *testing.T) {
		// A DIFFERENT TOKEN COUNT, so it routes to a leaf holding no clusters
		// and findMatchingCluster returns nil; and it resembles no existing
		// cluster, so findBestGlobalMatch returns nil too. That is the fallback
		// arm, and it is the one a saturated engine takes most often.
		before := len(d.Templates())
		got := d.AddMessage(Entry{Timestamp: at(3), Severity: SeverityError, Message: "zeta"})
		if got == nil {
			t.Fatal("an entry resembling nothing was DROPPED at the cap rather than attributed")
		}
		if len(d.Templates()) != before {
			t.Fatalf("the fallback created a template: the count moved to %d", len(d.Templates()))
		}
		if got.Count < 2 {
			t.Fatalf("the fallback template counts %d entries; the overflowing entry was not added to it", got.Count)
		}
	})
}

// TestDrainOverflowKeepsEveryEntryAttributed is the whole-pipeline half: no
// entry is lost at the cap, so every one still reaches a chunk. Each message's
// first token is a different word with no digit, so each routes to its own leaf:
// the first four fill the cap and the other sixteen take the overflow path.
func TestDrainOverflowKeepsEveryEntryAttributed(t *testing.T) {
	cfg := DefaultDrainConfig()
	cfg.MaxClusters = 4

	words := []string{
		"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel", "india", "juliet",
		"kilo", "lima", "mike", "november", "oscar", "papa", "quebec", "romeo", "sierra", "tango",
	}
	entries := make([]Entry, 0, len(words))
	for i, word := range words {
		entries = append(entries, Entry{
			Timestamp: at(i),
			Severity:  SeverityInfo,
			Message:   word + " reported an event of its own kind",
			Labels:    map[string]string{"container": "api", "container_pod": "api-1"},
		})
	}

	templates, entryTemplateIDs := ProcessEntries(entries, cfg)
	if len(templates) != cfg.MaxClusters {
		t.Fatalf("%d templates at a cap of %d; the fixture must fill the cap to reach the overflow path, and "+
			"must not pass it", len(templates), cfg.MaxClusters)
	}
	known := TemplatesByID(templates)
	for i, id := range entryTemplateIDs {
		if id == "" {
			t.Fatalf("entry %d was attributed to no template at all", i)
		}
		if _, ok := known[id]; !ok {
			t.Fatalf("entry %d is attributed to template %q, which the result does not carry", i, id)
		}
	}
}
