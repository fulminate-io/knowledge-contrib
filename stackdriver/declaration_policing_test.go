// SPDX-License-Identifier: Apache-2.0

//go:build policing

package main

import (
	"os"
	"strings"
	"testing"
)

// TestTheREADMEShipsTheDeclaredContextBlock is the pin. This module renders no
// config entry in Go, so its README block is the only artifact carrying the entry
// an operator installs — and a hand-written block with no generator to drift from
// is a block nothing can tell is wrong.
func TestTheREADMEShipsTheDeclaredContextBlock(t *testing.T) {
	fragment, err := RenderedContextBlock()
	if err != nil {
		t.Fatalf("rendering the declared context block: %v", err)
	}

	body, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("this module's README could not be read: %v", err)
	}
	if len(body) < 2000 {
		t.Fatalf("README.md is %d bytes, too short to be this module's documentation", len(body))
	}
	if !strings.Contains(string(body), fragment) {
		t.Fatalf(`the README's worked entry does not carry this module's declared context block. Paste this into the entry:

%s`, fragment)
	}

	// AND THE PROSE, because the `reason` on each declaration is a Go field the
	// entry never renders: the client's decoder has no field for it and refuses an
	// unknown key by name, failing the whole config file.
	for _, phrase := range []string{"EMITTED_BY", "gcp", "symbol_name"} {
		if !strings.Contains(string(body), phrase) {
			t.Errorf("the README ships a context block whose entries carry no reason on the wire, so "+
				"it owes the reader %q in prose", phrase)
		}
	}
}
