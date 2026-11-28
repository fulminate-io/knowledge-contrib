// SPDX-License-Identifier: Apache-2.0

package logpipe

import (
	"testing"
	"time"
)

// alias_template_test.go — the TEMPLATE alias deriver, which is a second,
// wholly different deriver from the stream one.
//
// This deriver lowercases every token where the stream deriver preserves case,
// so a module that reused the stream rules here emits a wrong SymbolName and a
// wrong alias on every template node, on a graph that validates. The mixed-case
// rows below pin the lowercasing; the stream table's case row pins the other
// side.

// TestTemplateAliasDerivation holds every case of the template deriver. The
// reason-prefix rows pair the strip with its near misses: the heuristic is
// deliberately narrow, and a prefix wrongly stripped renames a template
// silently. The severity rows cover all six canonical severities, the empty one
// that yields NO '@' at all, and a non-canonical one that yields its own
// lowercased self. The derives-nothing rows are the arm the node builder's
// raw-pattern fallback exists for.
func TestTemplateAliasDerivation(t *testing.T) {
	tpl := func(pattern, severity string) *Template { return &Template{Pattern: pattern, Severity: severity} }
	cases := []struct {
		name string
		in   *Template
		want string
	}{
		{name: "wildcards become word breaks", in: tpl("Node <*> is not ready", SeverityWarn), want: "node-not-ready@warn"},
		{name: "a reason prefix is stripped", in: tpl("NodeNotReady: Node is not ready", SeverityError), want: "node-not-ready@err"},
		{name: "more than five tokens is cut at five", in: tpl("one two three four five six seven", SeverityDebug), want: "one-two-three-four-five@debug"},
		{name: "stopwords are dropped", in: tpl("the disk is out of space and on fire", SeverityInfo), want: "disk-out-space-fire@info"},
		{name: "digits survive as tokens", in: tpl("worker 7 restarted", SeverityInfo), want: "worker-7-restarted@info"},

		{name: "single uppercase all-letter prefix is stripped", in: tpl("NodeNotReady: disk failed", ""), want: "disk-failed"},
		{name: "lowercase prefix is kept", in: tpl("nodeNotReady: disk failed", ""), want: "nodenotready-disk-failed"},
		{name: "a prefix with a digit is kept", in: tpl("Node2Ready: disk failed", ""), want: "node2ready-disk-failed"},
		// Kept, so all five of its tokens survive the cap: node, not, ready,
		// disk, failed. "not" is not in the twelve-word stopword set.
		{name: "a multi-word prefix is kept", in: tpl("Node Not Ready: disk failed", ""), want: "node-not-ready-disk-failed"},
		{name: "a one-character prefix is kept", in: tpl("N: disk failed", ""), want: "n-disk-failed"},
		{name: "a colon with no space is not a prefix", in: tpl("NodeNotReady:disk failed", ""), want: "nodenotready-disk-failed"},

		{name: "severity " + SeverityCritical, in: tpl("disk full", SeverityCritical), want: "disk-full@crit"},
		{name: "severity " + SeverityError, in: tpl("disk full", SeverityError), want: "disk-full@err"},
		{name: "severity " + SeverityWarn, in: tpl("disk full", SeverityWarn), want: "disk-full@warn"},
		{name: "severity " + SeverityInfo, in: tpl("disk full", SeverityInfo), want: "disk-full@info"},
		{name: "severity " + SeverityDebug, in: tpl("disk full", SeverityDebug), want: "disk-full@debug"},
		{name: "severity " + SeverityTrace, in: tpl("disk full", SeverityTrace), want: "disk-full@trace"},
		{name: "empty severity", in: tpl("disk full", ""), want: "disk-full"},
		{name: "non-canonical severity", in: tpl("disk full", "NOTICE_FROM_SOMEWHERE"), want: "disk-full@notice_from_somewhere"},

		{name: "nothing from an empty pattern", in: tpl("", SeverityInfo), want: ""},
		{name: "nothing from a wildcard", in: tpl("<*>", SeverityInfo), want: ""},
		{name: "nothing from two wildcards", in: tpl("<*> <*>", SeverityInfo), want: ""},
		{name: "nothing from stopwords", in: tpl("the of on for to in is and or with", SeverityInfo), want: ""},
		{name: "nothing from punctuation", in: tpl("!!! ???", SeverityInfo), want: ""},
		{name: "nothing from a nil template", in: nil, want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := TemplateAliasFor(tc.in); got != tc.want {
				t.Fatalf("TemplateAliasFor(%+v) = %q, want %q; an empty want is what makes the node builder fall "+
					"back to the raw pattern", tc.in, got, tc.want)
			}
		})
	}
}

// TestTemplateAliasMovesWhenTheClusterMerges is the merge cell no other test
// covers: an INFO entry followed by a CRITICAL entry of the same shape leaves
// ONE template at ONE pattern and ONE id whose alias moved. A module deriving
// the alias once at cluster creation diverges on a SymbolName no id assertion
// can see.
func TestTemplateAliasMovesWhenTheClusterMerges(t *testing.T) {
	base := time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)
	d := NewDrainEngine(DefaultDrainConfig())

	first := d.AddMessage(Entry{Timestamp: base, Severity: SeverityInfo, Message: "disk pressure detected"})
	if first == nil {
		t.Fatal("the first message produced no template")
	}
	beforeID, beforeAlias := first.ID, first.Alias
	if beforeAlias != "disk-pressure-detected@info" {
		t.Fatalf("alias before the merge = %q, want %q", beforeAlias, "disk-pressure-detected@info")
	}

	second := d.AddMessage(Entry{Timestamp: base.Add(time.Second), Severity: SeverityCritical, Message: "disk pressure detected"})
	if second != first {
		t.Fatal("the second message did not merge into the first cluster; this cell needs one template, not two")
	}
	if first.ID != beforeID {
		t.Fatalf("the id moved from %q to %q on a merge that did not change the pattern", beforeID, first.ID)
	}
	if first.Alias == beforeAlias {
		t.Fatalf("the alias stayed %q across a severity raise; it is recomputed on every merge because both its inputs move", beforeAlias)
	}
	if want := "disk-pressure-detected@crit"; first.Alias != want {
		t.Fatalf("alias after the merge = %q, want %q", first.Alias, want)
	}
}
