// SPDX-License-Identifier: Apache-2.0

package logpipe

import (
	"strings"
	"testing"
	"time"
)

// consolidator_test.go — the pass that changes the template SET, and the
// determinism of the remap it leaves behind.

func goStackEntries() []Entry {
	base := time.Date(2026, 9, 7, 10, 0, 0, 0, time.UTC)
	labels := map[string]string{"container": "api", "container_pod": "api-1", "namespace": "dev"}
	lines := []string{
		"goroutine 17 gp=0xc000102000 m=0 mp=0x1 [running]:",
		"main.crash(0x14000112000, 0x1)",
		"\t/src/app/main.go:42 +0x1c",
		"created by main.serve in goroutine 1",
	}
	entries := make([]Entry, 0, len(lines))
	for i, l := range lines {
		entries = append(entries, Entry{
			Timestamp: base.Add(time.Duration(i) * time.Second),
			Severity:  SeverityError,
			Message:   l,
			Labels:    labels,
		})
	}
	return entries
}

// TestGoStackFragmentsMergeIntoOneTemplate — the pass changes the SET, which
// changes the ids and therefore the CONTAINS edges.
func TestGoStackFragmentsMergeIntoOneTemplate(t *testing.T) {
	entries := goStackEntries()
	clustered := NewDrainEngine(DefaultDrainConfig())
	for _, e := range entries {
		clustered.AddMessage(e)
	}
	before := len(clustered.Templates())
	if before < minFragmentsToMerge {
		t.Fatalf("the fixture clustered into %d templates; it needs at least %d to reach the merge",
			before, minFragmentsToMerge)
	}

	after, _ := ProcessEntries(entries, DefaultDrainConfig())
	if len(after) >= before {
		t.Fatalf("consolidation left %d templates from %d; a goroutine dump is one event, not %d",
			len(after), before, before)
	}
	found := false
	for _, tpl := range after {
		if tpl.Pattern == "Go runtime crash (goroutine dump)" {
			found = true
			if tpl.Severity != SeverityCritical {
				t.Errorf("the merged crash template is %q, want CRITICAL", tpl.Severity)
			}
			if tpl.ID == "" {
				t.Error("the merged template carries NO ID; it becomes a node, so an empty id is an unaddressable node")
			}
			if tpl.ID != TemplateID(tpl.Pattern) {
				t.Errorf("the merged template's id %q is not the hash of its own pattern", tpl.ID)
			}
			if tpl.Alias == "" {
				t.Error("the merged template carries no alias; its pattern and severity are both new")
			}
		}
	}
	if !found {
		t.Fatalf("no merged crash template was produced; patterns present: %v", patternList(after))
	}
}

// TestConsolidatorRemapIsDeterministic is the DELIBERATE DIVERGENCE from the
// built-in pipeline, whose remap picks its replacement from an arbitrary map
// key and therefore produces different template ids on identical input.
//
// Every entry of a consolidated dump fragment must resolve to the merged crash
// template, so its chunk is filed under a template the result carries. The
// fixture leaves several survivors, and one ordinary survivor's range (1 s to
// 2 s) overlaps the fragments' (0 s to 3 s): the fragments at 1 s and 2 s touch
// both survivors equally, and the stated order (earliest FirstSeen, then id) is
// what sends them to the crash template.
func TestConsolidatorRemapIsDeterministic(t *testing.T) {
	base := time.Date(2026, 9, 7, 10, 0, 0, 0, time.UTC)
	labels := map[string]string{"container": "api", "container_pod": "api-1", "namespace": "dev"}
	entries := goStackEntries()
	fragments := len(entries)
	for _, e := range []struct {
		msg string
		sec int
	}{
		{msg: "served the health endpoint quickly", sec: 1},
		{msg: "served the health endpoint quickly", sec: 2},
		{msg: "reloaded the routing table from disk", sec: 10},
		{msg: "opened a pool connection to the store", sec: 11},
	} {
		entries = append(entries, Entry{
			Timestamp: base.Add(time.Duration(e.sec) * time.Second),
			Severity:  SeverityInfo,
			Message:   e.msg,
			Labels:    labels,
		})
	}

	survivors, first := ProcessEntries(entries, DefaultDrainConfig())
	if len(survivors) < 3 {
		t.Fatalf("consolidation left %d templates; the remap needs several candidates before an arbitrary "+
			"pick is distinguishable from a stated one: %v", len(survivors), patternList(survivors))
	}
	crashID := ""
	for _, tpl := range survivors {
		if tpl.Pattern == "Go runtime crash (goroutine dump)" {
			crashID = tpl.ID
		}
	}
	if crashID == "" {
		t.Fatalf("no merged crash template survived; the fixture no longer exercises the remap: %v", patternList(survivors))
	}
	for i := range fragments {
		if first[i] != crashID {
			t.Errorf("entry %d, a dump fragment, resolved to template %q; want the merged crash template %q "+
				"that replaced it", i, first[i], crashID)
		}
	}
	known := TemplatesByID(survivors)
	for i, id := range first {
		if _, ok := known[id]; !ok {
			t.Errorf("entry %d resolved to template %q, which the result does not carry, so its chunk is "+
				"filed under no node", i, id)
		}
	}

	for i := range 50 {
		_, again := ProcessEntries(entries, DefaultDrainConfig())
		for j := range first {
			if again[j] != first[j] {
				t.Fatalf("run %d: entry %d resolved to template %q, the first run resolved it to %q. "+
					"A remap that picks its replacement from Go's map iteration order produces different "+
					"template and chunk ids on identical input, which is a carry-forward hazard",
					i, j, again[j], first[j])
			}
		}
	}
}

// TestPythonTracebackMergesOnItsHeaderAlone — the arm that does not need three
// fragments to recognize its header. Each row merges a header, a File frame and
// an exception line into one template whose pattern is the header behind
// "Python exception: ", whose id is the hash of that pattern, and whose count
// is the three fragments' total.
//
// The header is cut at 120 characters, the ONE bound in this module that
// truncates anything, and the merged pattern FEEDS THE TEMPLATE ID: changing
// where the cut falls moves this module's merged-template ids off the shared
// pipeline's, so the exact cut is a value asserted rather than a tuning knob.
// The long row's expectation is spelled from LITERALS rather than from the
// constants, so moving either constant is visible here rather than followed; a
// header inside the bound is carried whole.
func TestPythonTracebackMergesOnItsHeaderAlone(t *testing.T) {
	base := time.Date(2026, 9, 7, 10, 0, 0, 0, time.UTC)
	long := "Traceback (most recent call last): " + strings.Repeat("frame ", 40)
	if len(long) <= pythonHeaderLimit {
		t.Fatalf("the long header is %d characters, which is inside the %d-character bound; "+
			"it must exceed it to reach the truncation", len(long), pythonHeaderLimit)
	}
	short := "Traceback (most recent call last): ValueError"

	for _, tc := range []struct {
		name   string
		header string
		want   string
	}{
		{name: "a bare header", header: "Traceback (most recent call last):",
			want: "Python exception: Traceback (most recent call last):"},
		{name: "a header past the bound", header: long, want: "Python exception: " + long[:117] + "..."},
		{name: "a header inside the bound", header: short, want: "Python exception: " + short},
	} {
		t.Run(tc.name, func(t *testing.T) {
			group := []*Template{
				{ID: "a", Pattern: tc.header, Severity: SeverityError, Count: 1, FirstSeen: base, LastSeen: base},
				{ID: "b", Pattern: "  File \"/app/main.py\", line 10, in handler", Severity: SeverityError, Count: 1,
					FirstSeen: base.Add(time.Second), LastSeen: base.Add(time.Second)},
				{ID: "c", Pattern: "asyncio.TimeoutError: timed out", Severity: SeverityError, Count: 1,
					FirstSeen: base.Add(2 * time.Second), LastSeen: base.Add(2 * time.Second)},
			}
			out := RunConsolidators([]Consolidator{&pythonTracebackConsolidator{}}, group)
			if len(out) != 1 {
				t.Fatalf("a traceback of three fragments left %d templates: %v", len(out), patternList(out))
			}
			if out[0].Pattern != tc.want {
				t.Fatalf("the merged pattern is %q,\nwant %q", out[0].Pattern, tc.want)
			}
			if out[0].ID != TemplateID(tc.want) {
				t.Fatalf("the merged template's id is %q, want the hash of its own pattern", out[0].ID)
			}
			if out[0].Count != 3 {
				t.Fatalf("the merged template counts %d, want the three fragments' total", out[0].Count)
			}
		})
	}
}

// TestEachStackFrameRejectionDiscriminates asserts the four rejections one at a
// time, each on a line that ONLY it rejects: removing one rejection makes its
// row read as a frame, because the line also carries a positive frame shape.
// The long prose row opens like a created-by frame, which matches with no length
// limit, and carries no Go source reference or program-counter offset, so only
// the prose rejection stops it.
func TestEachStackFrameRejectionDiscriminates(t *testing.T) {
	for _, tc := range []struct {
		name string
		line string
	}{
		{name: "a JSON object", line: `{"msg":"served /b","file":"main.go:42","offset":"+0x1c"}`},
		{name: "a JSON array", line: `["main.go:42 +0x1c"]`},
		{name: "a timestamped line", line: "2026-09-07 10:00:00 handler.go:10 +0x1c ready"},
		{name: "a logfmt line", line: "time=2026-09-07 msg=\"/src/app/main.go:42 +0x1c\""},
		{name: "a ts= line", line: "ts=2026-09-07 msg=\"/src/app/main.go:42 +0x1c\""},
		{name: "long prose with no Go marker", line: "created by the release pipeline, " +
			strings.Repeat("the deployment finished successfully ", 12)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if matchesGoStackPattern(tc.line) {
				t.Fatalf("%q was read as a Go stack frame; a line carrying Go-looking text is not a frame, "+
					"and consolidating it merges ordinary log lines into a crash", tc.line)
			}
		})
	}

	// The known positives, so a blanket rejection would be caught: each of these
	// IS a frame.
	for _, line := range []string{
		"goroutine 17 gp=0xc000102000 m=0 [running]:",
		"\t/src/app/main.go:42 +0x1c",
		"created by main.serve in goroutine 1",
		"rax 0x0",
		"main.crash(0x14000112000, 0x1)",
	} {
		if !matchesGoStackPattern(line) {
			t.Errorf("%q was not read as a Go stack frame; it is one", line)
		}
	}
}

func patternList(templates []*Template) []string {
	out := make([]string, 0, len(templates))
	for _, t := range templates {
		out = append(out, t.Pattern)
	}
	return out
}
