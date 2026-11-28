// SPDX-License-Identifier: Apache-2.0

//go:build policing

package k8slogs

import (
	"os"
	"strings"
	"testing"
)

// readmePath is this module's README, relative to this package. It is a LITERAL
// relative path rather than one a resolver produced, which is what keeps the
// read inside the module root the test cache records.
const readmePath = "../../README.md"

// TestTheREADMEShipsTheGeneratedEntry — the documented entry and the generated
// one are the same bytes.
//
// They agreed when the README was written and nothing held them together, so
// the next change to the field lists or the tool name would have left the
// README quietly wrong — and an operator copying a stale entry gets a collector
// whose graph never enters the index, which reads as a broken collect rather
// than as a bad instruction.
func TestTheREADMEShipsTheGeneratedEntry(t *testing.T) {
	generated, err := ExampleEntry(OSLinux, false, "/home/you/.knowledge/bin/knowledge-collector-k8s-logs")
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile(readmePath)
	if err != nil {
		t.Fatalf("this module's README could not be read: %v", err)
	}
	if !strings.Contains(string(readme), generated) {
		t.Fatalf(`the README's config entry is not the one ExampleEntry generates. Paste this in place of the fenced block:

%s`, generated)
	}
}

// TestTheREADMECarriesTheCloudContextDisclosures pins the README's two
// cloud-context sentences. The capability sentence says the block is declared
// in the operator's own entry rather than queried, so an entry declaring nothing
// receives nothing and the resulting zero is correct rather than a failure. The
// gcp disclosure says the gcp entry declares no node types and so resolves
// nothing: its Reason is not rendered into the entry, so the README is where an
// operator reading the block learns it, and without the pin the block ships
// beside prose that says the opposite. foldCase rows match the lowercased
// README.
func TestTheREADMECarriesTheCloudContextDisclosures(t *testing.T) {
	readme, err := os.ReadFile(readmePath)
	if err != nil {
		t.Fatalf("this module's README could not be read: %v", err)
	}
	for _, tc := range []struct {
		phrase   string
		foldCase bool
		why      string
	}{
		{phrase: "The block is declared, never queried.", why: "the README describes the cloud-context capability " +
			"without saying the block is DECLARED in the operator's entry, so a reader cannot tell why their own " +
			"collect emitted no proxies"},
		{phrase: "no node types", foldCase: true,
			why: "the README must say the gcp entry declares no node types and therefore resolves nothing"},
		{phrase: "gcp", foldCase: true, why: "the README must say the gcp entry declares gcp and therefore resolves nothing"},
	} {
		text := string(readme)
		if tc.foldCase {
			text = strings.ToLower(text)
		}
		if !strings.Contains(text, tc.phrase) {
			t.Errorf("the README does not carry %q: %s", tc.phrase, tc.why)
		}
	}
}
