// SPDX-License-Identifier: Apache-2.0

//go:build policing

package main

import (
	"os"
	"strings"
	"testing"
)

// TestREADME_TellsAnOperatorHowToInstallAndRegister reads README.md once and
// checks, one subtest per statement, what an operator relies on it for: the
// config file and this collector's own `knowledge collector add` invocation
// (nothing registers this collector now except an entry in a collectors.json
// file), the installing section's pointer at the published artifacts, and the
// prose that explains the context block (each declaration's `reason` is a Go
// field the entry never renders, so the README is the only place an operator
// reads why the entries are there and why two families are absent).
func TestREADME_TellsAnOperatorHowToInstallAndRegister(t *testing.T) {
	body, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	text := string(body)
	// THE LENGTH FLOOR IS THE KNOWN POSITIVE: a truncated README satisfies the
	// read and fails the content checks for the wrong reason.
	if len(text) < 1000 {
		t.Fatalf("README.md is %d bytes, too short to be this module's documentation; "+
			"the assertions below would pass or fail for the wrong reason", len(text))
	}

	t.Run("ConfigFileAndAddInvocation", func(t *testing.T) {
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
		// The invocation has to be THIS collector's: the family name and the
		// tool name are what a reader types, and a copied neighbour's pair writes
		// an entry that dials a provider which does not answer to it. The
		// trailing space on the tool needle keeps "--tool collect" from matching
		// as a prefix of a neighbour's "--tool collect_aws".
		const (
			family = "cloudwatch"
			tool   = "collect"
		)
		var found bool
		for line := range strings.SplitSeq(text, "\n") {
			if strings.Contains(line, verb) && strings.Contains(line, "--tool "+tool+" ") &&
				strings.Contains(line, " "+family+" ") {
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

	t.Run("InstallingSection", func(t *testing.T) {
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

	t.Run("ContextBlockProse", func(t *testing.T) {
		for _, phrase := range []string{"EMITTED_BY", "resource_type", "azure", "gcp"} {
			if !strings.Contains(text, phrase) {
				t.Errorf("the README ships a context block whose entries carry no reason on the wire, so it "+
					"owes the reader %q in prose", phrase)
			}
		}
	})
}
