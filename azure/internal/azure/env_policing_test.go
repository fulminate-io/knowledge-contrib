// SPDX-License-Identifier: Apache-2.0

//go:build policing

package azure

import (
	"os"
	"strings"
	"testing"
)

// TestReadmeCarriesTheGeneratedEntry pins the shipped documentation to the
// generator, which is what stops the two drifting: a name added to the table
// and not to the README fails here, and so does the reverse.
func TestReadmeCarriesTheGeneratedEntry(t *testing.T) {
	fenceTestCacheOnReadme(t)

	readme, err := os.ReadFile(readmeRelPath)
	if err != nil {
		t.Fatalf("reading README.md: %v", err)
	}
	entry, err := exampleEntry(OSLinux, exampleCommand)
	if err != nil {
		t.Fatalf("exampleEntry: %v", err)
	}
	if !strings.Contains(string(readme), strings.TrimRight(entry, "\n")) {
		t.Errorf("README.md does not carry the generated linux entry verbatim; expected to find:\n%s", entry)
	}
	// The Windows-only names belong in the README too, or an operator on
	// Windows reads a table that silently omits what their host needs.
	for _, name := range []string{"SYSTEMROOT", "ProgramData"} {
		if !strings.Contains(string(readme), name) {
			t.Errorf("README.md does not mention the windows-only variable %s", name)
		}
	}
	// And every excluded name is accounted for in prose, with its cost.
	for _, v := range ExcludedEnvironmentNames() {
		if !strings.Contains(string(readme), v.Name) {
			t.Errorf("README.md does not state the disposition of the excluded variable %s", v.Name)
		}
	}
}

// exampleCommand is the command the README's worked entry names.
const exampleCommand = "/home/you/.knowledge/bin/knowledge-collector-azure"
