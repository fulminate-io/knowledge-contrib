// SPDX-License-Identifier: Apache-2.0

//go:build policing

package main

import (
	"os"
	"strings"
	"testing"
)

// readme_entry_pin_test.go — THE README'S WORKED ENTRY IS THE ONE ExampleEntry
// RENDERS, byte for byte.
//
// WHY IT DID NOT EXIST. This module renders its entry in Go and had three README
// gates, and none of them compared the two: two assert the documented block
// decodes as JSON and names the release binary, and the third exercises
// ExampleEntry against the declared environment allowlist. So the generator and
// the documentation were each checked against something, and never against each
// other — the worst of both, because a field added to the generator is silently
// absent from the block an operator actually copies. That is exactly what the
// `context` declaration would have done: generated into ExampleEntry, missing
// from the README, and no test anywhere the wiser.
//
// THE ENV BLOCK IS NO LONGER ABBREVIATED, AND THAT IS THE POINT. The block used
// to list three of the declared names under a sentence saying so. An abbreviated
// example is a working collector only for an operator whose host needs exactly
// those three, and the entry IS the child process's whole environment — so the
// documented block now carries every name this collector declares.
//
// NO ASSERTION LIBRARY IS USED IN THIS MODULE, and that is a constraint rather
// than a style: this collector is PUBLISHED STANDALONE and the workspace's
// standalone census builds and tests it with the workspace off, so a test-only
// dependency here is a dependency its operators acquire. The whole suite uses the
// standard library and so do these rows.
func TestTheREADMEShipsTheGeneratedEntry(t *testing.T) {
	generated, err := ExampleEntryJSON(TargetPOSIX)
	if err != nil {
		t.Fatalf("rendering the example entry: %v", err)
	}

	body, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("this module's README could not be read: %v", err)
	}
	// THE KNOWN POSITIVE, in the same run: the README really was read and really
	// is this module's documentation. Without it a rename would leave this test
	// passing over an empty string.
	if len(body) < 2000 {
		t.Fatalf("README.md is %d bytes, too short to be this module's documentation", len(body))
	}

	if !strings.Contains(string(body), generated) {
		t.Fatalf(`the README's config entry is not the one ExampleEntry generates. Paste this in place of the fenced json block:

%s`, generated)
	}
}
