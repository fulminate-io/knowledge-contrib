// SPDX-License-Identifier: Apache-2.0

//go:build policing

package main

import (
	"os"
	"strings"
	"testing"
)

// TestREADME_ShipsTheInstallPointerTheRegistrationAndTheContextBlock reads this
// module's README once and checks, one subtest per section, what a reader needs
// from it: where the released binaries live, how to register this collector,
// and the declared context block an operator installs. Each subtest looks for
// phrases, not wording, so the prose can be rewritten freely.
//
// The length floor is the known positive: a missing README fails the read, and a
// truncated one fails the floor rather than the phrase checks below.
func TestREADME_ShipsTheInstallPointerTheRegistrationAndTheContextBlock(t *testing.T) {
	body, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("this module's README could not be read: %v", err)
	}
	text := string(body)
	if len(text) < 2000 {
		t.Fatalf("README.md is %d bytes, too short to be this module's documentation; "+
			"the assertions below would pass or fail for the wrong reason", len(text))
	}

	// The "Installing it" section names the knowledge-contrib repository and its
	// install script, the route from this document to a released binary.
	t.Run("InstallingPointer", func(t *testing.T) {
		const heading = "## Installing it"
		_, rest, ok := strings.Cut(text, heading)
		if !ok {
			t.Fatalf("README.md carries no %q section; that section is where a reader is told how to get the binary", heading)
		}
		if end := strings.Index(rest, "\n## "); end >= 0 {
			rest = rest[:end]
		}
		for _, want := range []string{"knowledge-contrib", "install script"} {
			if !strings.Contains(rest, want) {
				t.Errorf(`the %q section does not mention %q, so it does not tell a reader where the released binaries live or how to get one:
%s`, heading, want, rest)
			}
		}
	})

	// Registration is an entry in a collectors.json file plus the command that
	// writes it; each half is checked separately so a failure names which one is
	// missing, and the add line must carry this collector's tool and family.
	t.Run("Registration", func(t *testing.T) {
		if !strings.Contains(text, "collectors.json") {
			t.Errorf("README.md never names `collectors.json`. Registration IS that file — an entry in " +
				"~/.knowledge/collectors.json or <repo>/.knowledge/collectors.json — and a reader who has " +
				"built the binary has nowhere to put it")
		}

		const verb = "knowledge collector add"
		if !strings.Contains(text, verb) {
			t.Errorf("README.md never shows the `%s` invocation. The entry can be hand-written, but the "+
				"command is what an operator reaches for first, and it is the same one `knowledge collector "+
				"list` prints for a legacy family", verb)
		}

		const (
			family = "loki"
			tool   = "collect_loki_logs"
		)
		var found bool
		for line := range strings.SplitSeq(text, "\n") {
			if !strings.Contains(line, verb) {
				continue
			}
			// The trailing space on the tool needle keeps "--tool collect" from
			// matching as a prefix of a neighbour's "--tool collect_aws".
			if strings.Contains(line, "--tool "+tool+" ") && strings.Contains(line, " "+family+" ") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("no `%s` line in README.md carries both this collector's tool (--tool %s) and its family "+
				"name (%s). A copied neighbour's invocation registers the wrong provider under the wrong family",
				verb, tool, family)
		}
	})

	// This module renders no config entry in Go, so the README's worked entry is
	// the only artifact carrying the declared context block, and it must equal the
	// rendered one. The prose names what the block's entries carry no reason for
	// on the wire.
	t.Run("ContextBlock", func(t *testing.T) {
		fragment, err := RenderedContextBlock()
		if err != nil {
			t.Fatalf("rendering the declared context block: %v", err)
		}
		if !strings.Contains(text, fragment) {
			t.Fatalf(`the README's worked entry does not carry this module's declared context block. Paste this into the entry:

%s`, fragment)
		}
		for _, phrase := range []string{"EMITTED_BY", "gcp", "symbol_name"} {
			if !strings.Contains(text, phrase) {
				t.Errorf("the README ships a context block whose entries carry no reason on the wire, so "+
					"it owes the reader %q in prose", phrase)
			}
		}
	})
}
