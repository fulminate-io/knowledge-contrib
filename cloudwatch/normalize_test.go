// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	cwtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
)

// normalize_test.go — the three labels, the four message shapes, and the
// refusal that replaces the built-in adapter's wall-clock default.

// event builds a recorded CloudWatch event at ts on stream, its message "x".
func event(ts int64, stream string) cwtypes.FilteredLogEvent {
	e := cwtypes.FilteredLogEvent{
		EventId:   aws.String("e-1"),
		Timestamp: aws.Int64(ts),
		Message:   aws.String("x"),
	}
	if stream != "" {
		e.LogStreamName = aws.String(stream)
	}
	return e
}

// TestServiceIsTheLastPathSegmentAndIsSharedByEveryStream pins the surprising
// half: the service label is derived from the GROUP, so two streams in one
// group carry the same one and it never distinguishes them.
func TestServiceIsTheLastPathSegmentAndIsSharedByEveryStream(t *testing.T) {
	for _, tc := range []struct{ group, want string }{
		{group: "/ecs/prod/api-server", want: "api-server"},
		{group: "/aws/lambda/my_function", want: "my_function"},
		{group: "flat-name", want: "flat-name"},
		{group: "/trailing/", want: ""},
	} {
		if got := extractService(tc.group); got != tc.want {
			t.Errorf("extractService(%q) = %q, want %q", tc.group, got, tc.want)
		}
	}

	a, err := normalizeEntry(event(1, "stream-a"), "/ecs/prod/api-server")
	if err != nil {
		t.Fatalf("normalizeEntry: %v", err)
	}
	b, err := normalizeEntry(event(2, "stream-b"), "/ecs/prod/api-server")
	if err != nil {
		t.Fatalf("normalizeEntry: %v", err)
	}
	if a.Labels["service"] != b.Labels["service"] {
		t.Error("two streams of one log group carry different service labels")
	}
}

// TestEventWithNoTimestampIsRefused is the deliberate divergence from the
// built-in adapter's wall-clock default. Without it the chunk id would MOVE
// between two collects of the same events and no run could tell why. The
// converter refuses the event naming its group, stream and id, and a walk over
// it returns the error and no nodes.
func TestEventWithNoTimestampIsRefused(t *testing.T) {
	e := cwtypes.FilteredLogEvent{
		EventId:       aws.String("e-42"),
		Message:       aws.String("x"),
		LogStreamName: aws.String("s1"),
	}
	_, err := normalizeEntry(e, "/g")
	if err == nil {
		t.Fatal("an event with no timestamp was accepted; the built-in adapter's wall-clock default is what this refuses")
	}
	for _, want := range []string{"/g", "s1", "e-42", "timestamp"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not name %q: %v", want, err)
		}
	}

	groups := []recordedGroup{{
		LogGroup: "/g",
		Pages:    []recordedPage{{Events: []recordedEvent{{EventID: "e-9", Message: "x", LogStreamName: "s"}}}},
	}}
	result, err := collectorWithFake(newFakeClientFor(t, groups)).Walk(context.Background(), "id", Params{LogGroups: []string{"/g"}}, collectorclient.ForeignContext{})
	if err == nil {
		t.Fatal("an event with no timestamp was walked")
	}
	if len(result.Nodes) != 0 {
		t.Errorf("the refused walk returned %d nodes", len(result.Nodes))
	}
}

// TestParseLogMessageCoversTheFourShapes covers the message shapes the
// specification names, each with its severity, and the leading-token rows: a
// short first word that is not a severity is neither stripped nor read as one
// (ParseSeverity maps anything unknown to INFO, so recognition has to be exact),
// a real INFO prefix is stripped, and a severity token longer than
// builtinSeverityPrefixMaxLen (EMERGENCY, nine characters) is not a prefix while
// ERROR (five) is.
func TestParseLogMessageCoversTheFourShapes(t *testing.T) {
	for _, tc := range []struct {
		name        string
		line        string
		wantMessage string
		wantSever   string
	}{
		{name: "json body", line: `{"level":"error","message":"upstream refused"}`, wantMessage: "upstream refused", wantSever: SeverityError},
		{name: "logger-prefixed json", line: `[app.http] {"level":"warn","message":"slow response"}`, wantMessage: "slow response", wantSever: SeverityWarn},
		{name: "severity-prefixed text", line: "ERROR connection refused", wantMessage: "connection refused", wantSever: SeverityError},
		{name: "bracketed severity prefix", line: "[WARN] disk nearly full", wantMessage: "disk nearly full", wantSever: SeverityWarn},
		{
			name:        "nested container wrapper",
			line:        `{"log":"{\"level\":\"critical\",\"msg\":\"segfault\"}","stream":"stderr"}`,
			wantMessage: "segfault", wantSever: SeverityCritical,
		},
		{name: "plain text with an embedded level", line: "level=debug starting worker", wantMessage: "level=debug starting worker", wantSever: SeverityDebug},
		{name: "plain text with no level at all", line: "just some text", wantMessage: "just some text", wantSever: SeverityInfo},
		{name: "an empty line", line: "", wantMessage: "", wantSever: SeverityInfo},
		{name: "a first word that is not a severity", line: "hello there world", wantMessage: "hello there world", wantSever: SeverityInfo},
		{name: "a real INFO prefix", line: "INFO started", wantMessage: "started", wantSever: SeverityInfo},
		{name: "a severity token one past the prefix limit", line: "EMERGENCY disk failure", wantMessage: "EMERGENCY disk failure", wantSever: SeverityInfo},
		{name: "a severity token within the prefix limit", line: "ERROR disk failure", wantMessage: "disk failure", wantSever: SeverityError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg, sev := parseLogMessage(tc.line)
			if msg != tc.wantMessage {
				t.Errorf("message = %q, want %q", msg, tc.wantMessage)
			}
			if sev != tc.wantSever {
				t.Errorf("severity = %q, want %q", sev, tc.wantSever)
			}
		})
	}
}

// TestReclassifyOnlyOverwritesTheDefault pins which entries the body-derived
// severity may change. Overwriting a carried non-default level would downgrade
// every wrapped error line.
func TestReclassifyOnlyOverwritesTheDefault(t *testing.T) {
	entries := []LogEntry{
		{Severity: SeverityInfo, Message: "level=error upstream refused"},
		{Severity: "", Message: "level=warn slow"},
		{Severity: SeverityCritical, Message: "level=debug noisy"},
	}
	got := reclassifySeverity(entries)
	if got[0].Severity != SeverityError {
		t.Errorf("an INFO entry with an embedded ERROR stayed %q", got[0].Severity)
	}
	if got[1].Severity != SeverityWarn {
		t.Errorf("an entry with no severity stayed %q", got[1].Severity)
	}
	if got[2].Severity != SeverityCritical {
		t.Errorf("a CRITICAL entry was downgraded to %q by its body", got[2].Severity)
	}
}

// TestNormalizedTimestampIsTheEventsInUTC pins that the entry's instant is the
// event's, converted rather than replaced.
func TestNormalizedTimestampIsTheEventsInUTC(t *testing.T) {
	entry, err := normalizeEntry(event(1772366774000, "s"), "/g")
	if err != nil {
		t.Fatalf("normalizeEntry: %v", err)
	}
	want := time.UnixMilli(1772366774000).UTC()
	if !entry.Timestamp.Equal(want) {
		t.Errorf("timestamp %s, want %s", entry.Timestamp, want)
	}
	if entry.Timestamp.Location() != time.UTC {
		t.Errorf("timestamp is in %s, want UTC", entry.Timestamp.Location())
	}
}
