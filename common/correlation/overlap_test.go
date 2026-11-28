// SPDX-License-Identifier: Apache-2.0

package correlation

import (
	"testing"
	"time"
)

// overlap_test.go — THE INPUT CLASSES THE SPECIFICATION NAMES, one arm each,
// every expectation computed from the fixture rather than read back from the
// code under test.

// TestFindCorrelations_FewerThanTwoErrorTemplates covers the two empty classes:
// no templates at all, and one error template. Both return no results and no
// error — a well-formed empty input is an empty result, not a refusal.
func TestFindCorrelations_FewerThanTwoErrorTemplates(t *testing.T) {
	base := time.Date(2026, 4, 13, 14, 0, 0, 0, time.UTC)
	api := streamFor("api")
	only := templateAt("a", SeverityError, base, time.Minute)

	for _, tc := range []struct {
		name string
		in   Input
	}{
		{name: "no templates at all", in: Input{}},
		{name: "one error template", in: Input{
			Templates: []*Template{only},
			Chunks:    []*Chunk{chunkFor(api, only)},
			Streams:   []*Stream{api},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			results, err := FindCorrelations(tc.in)
			if err != nil {
				t.Fatalf("FindCorrelations: %v", err)
			}
			if len(results) != 0 {
				t.Errorf("expected no results, got %d", len(results))
			}
			// NIL, NOT AN EMPTY SLICE. The two early floors are what produce it,
			// and this is the only thing that observes them: without both, the
			// pairing loop returns a zero-length allocated slice instead, which
			// the parity target never does.
			if results != nil {
				t.Errorf("an input with nothing to correlate returns nil, got %#v", results)
			}
		})
	}
}

// TestFindCorrelations_OneAttributableTemplate is the second floor: two error
// templates exist, but only one is attributable to a service, so there are fewer
// than two attributed templates and no pair can be built.
func TestFindCorrelations_OneAttributableTemplate(t *testing.T) {
	base := time.Date(2026, 4, 13, 14, 0, 0, 0, time.UTC)
	api := streamFor("api")
	unlabeled := &Stream{ID: "stream-none", Labels: map[string]string{"pod": "x-1"}}
	a := templateAt("a", SeverityError, base, time.Minute)
	b := templateAt("b", SeverityError, base, time.Minute)

	results, err := FindCorrelations(Input{
		Templates: []*Template{a, b},
		Chunks:    []*Chunk{chunkFor(api, a), chunkFor(unlabeled, b)},
		Streams:   []*Stream{api, unlabeled},
	})
	if err != nil {
		t.Fatalf("FindCorrelations: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("a template no stream attributes to a service cannot pair, got %+v", results)
	}
	// NIL, NOT AN EMPTY SLICE: the pairing loop past this floor allocates a
	// zero-length slice, so only the floor returns nil here.
	if results != nil {
		t.Errorf("fewer than two attributed templates return nil, got %#v", results)
	}
}

// TestTemporalOverlap holds one row per arm of temporalOverlap. Every wanted
// score is computed from the fixture, not read back: the window is sixty
// seconds, so each set range pads by thirty seconds on each side, and the score
// is the shared span over the wider padded range. The first three rows and the
// disjoint one keep the parity target's arm names.
func TestTemporalOverlap(t *testing.T) {
	base := time.Date(2026, 4, 13, 14, 0, 0, 0, time.UTC)
	fiveMinutes := templateAt("a", SeverityError, base, 5*time.Minute)
	point := templateAt("a", SeverityError, base, 0)
	pointLater := templateAt("b", SeverityError, base.Add(20*time.Second), 0)

	for _, row := range []struct {
		name      string
		a, b      *Template
		window    time.Duration
		wantOK    bool
		wantScore float64
	}{{
		// [-30s, 5m30s] and [1m30s, 7m30s] share 4m of a wider 6m.
		name:      "Overlapping",
		a:         fiveMinutes,
		b:         templateAt("b", SeverityError, base.Add(2*time.Minute), 5*time.Minute),
		window:    testWindow,
		wantOK:    true,
		wantScore: 4.0 / 6.0,
	}, {
		// b is an hour later — half-window padding cannot close the gap.
		name:   "Disjoint",
		a:      templateAt("a", SeverityError, base, time.Second),
		b:      templateAt("b", SeverityError, base.Add(time.Hour), time.Second),
		window: testWindow,
	}, {
		// Two point events 20s apart pad to [-30s, 30s] and [-10s, 50s]; the
		// shared span is 40s and the wider range is 60s.
		name:      "PointEventsWithinWindow",
		a:         point,
		b:         pointLater,
		window:    testWindow,
		wantOK:    true,
		wantScore: 40.0 / 60.0,
	}, {
		// An unset window is the default rather than a zero-width one, which would
		// make every pair disjoint.
		name:      "zero_window_takes_the_default",
		a:         point,
		b:         pointLater,
		window:    0,
		wantOK:    true,
		wantScore: 40.0 / 60.0,
	}, {
		name:      "negative_window_takes_the_default",
		a:         point,
		b:         pointLater,
		window:    -time.Hour,
		wantOK:    true,
		wantScore: 40.0 / 60.0,
	}, {
		// Two ranges of zero width that intersect are the same instant: 1, not a
		// division by a zero wider range.
		name:      "degenerate_ranges_score_one",
		a:         &Template{ID: "a", Severity: SeverityError},
		b:         &Template{ID: "b", Severity: SeverityError},
		window:    testWindow,
		wantOK:    true,
		wantScore: 1,
	}, {
		// The detector's own nil refusal makes these unreachable from outside;
		// temporalOverlap is also the module's own helper.
		name:   "nil_second_template",
		a:      fiveMinutes,
		window: testWindow,
	}, {
		name:   "nil_first_template",
		b:      fiveMinutes,
		window: testWindow,
	}} {
		t.Run(row.name, func(t *testing.T) {
			score, ok := temporalOverlap(row.a, row.b, row.window)
			if ok != row.wantOK {
				t.Fatalf("temporalOverlap reported overlap %v, want %v (score %f)", ok, row.wantOK, score)
			}
			if !ok {
				return
			}
			if diff := score - row.wantScore; diff > 1e-9 || diff < -1e-9 {
				t.Errorf("score = %f, want %f", score, row.wantScore)
			}
		})
	}
}

// TestExpandRange_ZeroBoundPassesThroughUnpadded is the unknown-bound class: an
// unset timestamp is not a bound to widen, so it is left where it is.
func TestExpandRange_ZeroBoundPassesThroughUnpadded(t *testing.T) {
	base := time.Date(2026, 4, 13, 14, 0, 0, 0, time.UTC)

	first, last := expandRange(base, base.Add(time.Minute), time.Minute)
	if !first.Equal(base.Add(-30*time.Second)) || !last.Equal(base.Add(90*time.Second)) {
		t.Errorf("a whole range pads by half the window on each side: got %v..%v", first, last)
	}
	for _, tc := range []struct{ first, last time.Time }{
		{time.Time{}, base},
		{base, time.Time{}},
		{time.Time{}, time.Time{}},
	} {
		gotFirst, gotLast := expandRange(tc.first, tc.last, time.Minute)
		if !gotFirst.Equal(tc.first) || !gotLast.Equal(tc.last) {
			t.Errorf("expandRange(%v, %v) padded an unknown bound: got %v..%v",
				tc.first, tc.last, gotFirst, gotLast)
		}
	}
}

// TestClampUnit bounds the score to a proportion. THE CLAMP IS NOT REACHABLE
// THROUGH temporalOverlap ON WELL-FORMED RANGES — the shared span of two
// intersecting ranges never exceeds the wider of them — so it is exercised at its
// own level, which is the honest place for a guard that exists against a future
// scorer rather than against today's arithmetic.
func TestClampUnit(t *testing.T) {
	for _, tc := range []struct{ in, want float64 }{
		{in: -1, want: 0}, {in: 0, want: 0}, {in: 0.5, want: 0.5}, {in: 1, want: 1}, {in: 1.5, want: 1},
	} {
		if got := clampUnit(tc.in); got != tc.want {
			t.Errorf("clampUnit(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

// TestSeverityAtLeast pins the rank vocabulary the ERROR filter reads. An
// unknown name ranks below TRACE, so it never satisfies a minimum: an unmapped
// level is not evidence of an error.
func TestSeverityAtLeast(t *testing.T) {
	ordered := []string{SeverityTrace, SeverityDebug, SeverityInfo, SeverityWarn, SeverityError, SeverityCritical}
	for i, low := range ordered {
		for j, high := range ordered {
			if got, want := SeverityAtLeast(high, low), j >= i; got != want {
				t.Errorf("SeverityAtLeast(%q, %q) = %v, want %v", high, low, got, want)
			}
		}
	}
	if SeverityAtLeast("NOT-A-LEVEL", SeverityError) {
		t.Error("an unknown severity must not satisfy the ERROR minimum")
	}
	if SeverityAtLeast("", SeverityError) {
		t.Error("an empty severity must not satisfy the ERROR minimum")
	}
	if !SeverityAtLeast("NOT-A-LEVEL", SeverityTrace) {
		t.Error("an unknown severity ranks zero, which is at or above TRACE")
	}
}
