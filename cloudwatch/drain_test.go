// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"
	"time"
)

// drain_test.go — the clustering rules, the id that moves with the pattern, and
// the four aggregates.

func at(sec int) time.Time { return time.Date(2026, 3, 1, 12, 0, sec, 0, time.UTC) }

// TestTemplateSeverityIsTheMaximumOverTheCluster covers both orders, so an
// implementation taking the first entry's severity and one taking the last's
// each fail one cell.
func TestTemplateSeverityIsTheMaximumOverTheCluster(t *testing.T) {
	for _, tc := range []struct {
		name       string
		severities []string
		want       string
	}{
		{name: "the most severe arrives FIRST", severities: []string{SeverityError, SeverityInfo, SeverityInfo}, want: SeverityError},
		{name: "the most severe arrives LAST", severities: []string{SeverityInfo, SeverityInfo, SeverityError}, want: SeverityError},
		{name: "a uniform cluster keeps its level", severities: []string{SeverityWarn, SeverityWarn}, want: SeverityWarn},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := NewDrainEngine(DefaultDrainConfig())
			var tpl *LogTemplate
			for i, sev := range tc.severities {
				tpl = d.AddMessage(LogEntry{Timestamp: at(i), Severity: sev, Message: "worker task finished ok"})
			}
			if tpl.Severity != tc.want {
				t.Errorf("template severity %q, want %q", tpl.Severity, tc.want)
			}
		})
	}
}

// TestSeverityRankTreatsAnUnknownValueAsLowestPins the aggregate scale, which
// differs from the ordering scale used for filtering: here an unknown value
// ranks BELOW trace, so the first real severity raises it.
func TestSeverityRankTreatsAnUnknownValueAsLowest(t *testing.T) {
	if severityRank("NOT_A_LEVEL") >= severityRank(SeverityTrace) {
		t.Error("an unknown severity ranks at or above TRACE; a template seeded from one would never be raised")
	}
	d := NewDrainEngine(DefaultDrainConfig())
	d.AddMessage(LogEntry{Timestamp: at(1), Severity: "NOT_A_LEVEL", Message: "worker task finished ok"})
	tpl := d.AddMessage(LogEntry{Timestamp: at(2), Severity: SeverityTrace, Message: "worker task finished ok"})
	if tpl.Severity != SeverityTrace {
		t.Errorf("template severity %q, want the raised %q", tpl.Severity, SeverityTrace)
	}
}

// TestDifferentTokenBucketsNeverShareATemplate pins the consequence of the
// first-level branching.
func TestDifferentTokenBucketsNeverShareATemplate(t *testing.T) {
	d := NewDrainEngine(DefaultDrainConfig())
	short := d.AddMessage(LogEntry{Timestamp: at(1), Message: "alpha beta gamma"})
	medium := d.AddMessage(LogEntry{Timestamp: at(2), Message: "alpha beta gamma delta"})
	if short == medium {
		t.Error("a three-token and a four-token message joined one template; they are in different buckets")
	}
}

// TestAnEmptyMessageJoinsNoCluster covers the arm chunk assembly depends on.
func TestAnEmptyMessageJoinsNoCluster(t *testing.T) {
	d := NewDrainEngine(DefaultDrainConfig())
	if tpl := d.AddMessage(LogEntry{Timestamp: at(1), Message: "   "}); tpl != nil {
		t.Errorf("a whitespace-only message produced template %q", tpl.ID)
	}
}
