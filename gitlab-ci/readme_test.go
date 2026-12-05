// SPDX-License-Identifier: Apache-2.0

//go:build policing

package main

import (
	"os"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/gitlab-ci/internal/enventry"
)

// readme_test.go — THE DOCUMENTATION GATE, asserted against what the reader
// acts on.

func readme(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("reading README.md: %v", err)
	}
	// THE LENGTH FLOOR IS THE KNOWN POSITIVE. A missing README fails the read; a
	// TRUNCATED one would satisfy every "does not contain" assertion below and
	// fail none of them, so the floor is what distinguishes "the file is not
	// there" from "the file does not say it".
	if len(raw) < 2000 {
		t.Fatalf("README.md is %d bytes, too short to be this module's documentation; the "+
			"assertions below would pass or fail for the wrong reason", len(raw))
	}
	return string(raw)
}

// readmeRow is one claim the README makes, read as substrings of the document.
type readmeRow struct {
	name    string
	present []string
	absent  []string
	why     string
}

// TestTheReadmeCarriesWhatItsReadersActOn holds every claim the README makes
// that a person acts on. IT PINS MEANING RATHER THAN WORDING.
func TestTheReadmeCarriesWhatItsReadersActOn(t *testing.T) {
	doc := readme(t)
	rows := []readmeRow{{
		name:    "both_token_names",
		present: enventry.TokenNames(),
		why:     "a person has to know which variable to set",
	}, {
		name:   "no_real_value",
		absent: []string{"/Users/", "/home/", "-----BEGIN", "glpat-", "gldt-"},
		why:    "a worked example that shipped a real path or token is wrong for every reader at best",
	}, {
		name:    "the_family_is_not_the_bare_provider_name",
		present: []string{"not `gitlab`"},
		why: "the shorter name is held by a compiled-in collector, and a reader who changed the " +
			"graph type would get a post-collect step written for another provider",
	}}

	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			for _, want := range row.present {
				if !strings.Contains(doc, want) {
					t.Errorf("the README does not carry %q: %s", want, row.why)
				}
			}
			for _, wrong := range row.absent {
				if strings.Contains(doc, wrong) {
					t.Errorf("the README carries %q: %s", wrong, row.why)
				}
			}
		})
	}
}
