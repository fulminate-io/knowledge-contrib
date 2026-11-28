// SPDX-License-Identifier: Apache-2.0

package logpipe

import (
	"testing"
	"time"
)

// drain_test.go — the alias, severity, empty-message and preprocessing rows of
// the drain engine.

func at(sec int) time.Time { return time.Unix(int64(sec), 0).UTC() }

func entry(msg string, sec int) Entry {
	return Entry{Timestamp: at(sec), Severity: DeriveSeverity(msg), Message: msg, Labels: map[string]string{"a": "1"}}
}

// TestTemplateAliasStripsACapitalisedPrefix pins the behavior that surprises a
// reader: the alias is not the message.
func TestTemplateAliasStripsACapitalisedPrefix(t *testing.T) {
	for _, tc := range []struct {
		name     string
		pattern  string
		severity string
		want     string
	}{
		{name: "capitalised prefix is stripped", pattern: "ERROR: connection refused to " + Wildcard, severity: SeverityError, want: "connection-refused@err"},
		{name: "a reason prefix is stripped too", pattern: "NodeNotReady: Node is not ready", severity: SeverityError, want: "node-not-ready@err"},
		{name: "a lowercase prefix survives", pattern: "http: TLS handshake error", severity: SeverityError, want: "http-tls-handshake-error@err"},
		{name: "no prefix at all", pattern: "Node " + Wildcard + " is not ready", severity: SeverityWarn, want: "node-not-ready@warn"},
		{name: "an empty severity drops the suffix", pattern: "Node is not ready", severity: "", want: "node-not-ready"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := TemplateAliasFor(&Template{Pattern: tc.pattern, Severity: tc.severity})
			if got != tc.want {
				t.Fatalf("alias of %q at %q is %q, want %q", tc.pattern, tc.severity, got, tc.want)
			}
		})
	}
}

// TestSeverityRisesToTheMostSevereMember and its unset arm, which is the one
// SeverityIndex cannot express.
func TestSeverityRisesToTheMostSevereMember(t *testing.T) {
	d := NewDrainEngine(DefaultDrainConfig())
	tpl := d.AddMessage(Entry{Timestamp: at(1), Severity: SeverityInfo, Message: "request handled in 12 ms"})
	d.AddMessage(Entry{Timestamp: at(2), Severity: SeverityError, Message: "request handled in 99 ms"})
	if tpl.Severity != SeverityError {
		t.Fatalf("template severity is %q after an ERROR entry joined an INFO cluster; want ERROR", tpl.Severity)
	}

	unset := NewDrainEngine(DefaultDrainConfig())
	u := unset.AddMessage(Entry{Timestamp: at(1), Severity: "", Message: "cache miss for 1111 keys"})
	unset.AddMessage(Entry{Timestamp: at(2), Severity: SeverityTrace, Message: "cache miss for 2222 keys"})
	if u.Severity != SeverityTrace {
		t.Fatalf("a TRACE entry did not raise a template whose severity was unset (got %q); "+
			"an unset level must rank strictly below TRACE or the template keeps an empty level for the whole run", u.Severity)
	}
}

// TestEmptyMessageProducesNoTemplate — the entry class that must be skipped
// rather than attached to an arbitrary cluster.
func TestEmptyMessageProducesNoTemplate(t *testing.T) {
	d := NewDrainEngine(DefaultDrainConfig())
	for _, msg := range []string{"", "   ", "\t\t"} {
		if tpl := d.AddMessage(entry(msg, 1)); tpl != nil {
			t.Fatalf("message %q produced template %q; a message with no tokens belongs to no template", msg, tpl.ID)
		}
	}
	if got := len(d.Templates()); got != 0 {
		t.Fatalf("%d templates were created from messages with no tokens", got)
	}
}

// TestPreProcessReplacesHighCardinalityTokens is what makes clustering
// converge; without it every line with an id is its own template.
func TestPreProcessReplacesHighCardinalityTokens(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{name: "uuid", in: "req 550e8400-e29b-41d4-a716-446655440000 done", want: "req " + Wildcard + " done"},
		{name: "ipv4", in: "dial 10.1.2.3 failed", want: "dial " + Wildcard + " failed"},
		{name: "long number", in: "processed 123456 rows", want: "processed " + Wildcard + " rows"},
		{name: "short number survives", in: "processed 12 rows", want: "processed 12 rows"},
		{name: "rfc3339 timestamp", in: "at 2026-09-07T10:00:00Z ok", want: "at " + Wildcard + " ok"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := PreProcess(tc.in); got != tc.want {
				t.Fatalf("PreProcess(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
