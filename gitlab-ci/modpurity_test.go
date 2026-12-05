// SPDX-License-Identifier: Apache-2.0

//go:build policing

package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
)

// modpurity_test.go — THE MODULE'S DEPENDENCY PURITY, asserted against its own
// go.mod.
//
// WHY THIS IS A TEST AND NOT A CORPUS CHECK. The subject is go.mod, which is not
// Go source, so a pattern matched against a parsed syntax tree cannot reach it.
//
// WHY IT IS A TEST AND NOT A COMPILER GUARANTEE. Half the rule enforces itself:
// the toolchain refuses another module's `internal` outright, so no file here can
// import the client's or the server's internals however hard it tries. What does
// NOT enforce itself is a `require` — a module can depend on the client module and
// pull its whole surface in without importing anything private. That is the half
// this asserts.

// ourModulePrefix is the module path every module in this repository shares.
const ourModulePrefix = "github.com/fulminate-io/knowledge"

// theOnlyAdmittedRequire is the ONE module of ours this collector may require:
// the collector service client module.
//
// WRITTEN AS ONE WHOLE LITERAL, not as ourModulePrefix + the rest: the contrib
// publishing script rewrites this module path textually when it stages the
// collectors for release, and a path split across a concatenation is invisible
// to that rewrite.
const theOnlyAdmittedRequire = "github.com/fulminate-io/knowledge-contrib/common/collectorclient"

func loadModFile(t *testing.T) *modfile.File {
	t.Helper()
	raw, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatalf("reading this module's go.mod: %v", err)
	}
	parsed, err := modfile.Parse("go.mod", raw, nil)
	if err != nil {
		t.Fatalf("parsing this module's go.mod: %v", err)
	}
	return parsed
}

// TestThisModulesRequiresAreTheClientModuleAndTheProviderSDK is the assertion
// the whole file exists for, over one parse of go.mod:
//   - the requires under ourModulePrefix are exactly the collector client module;
//   - it is replaced by a sibling directory. A require without the replace fails
//     even the workspace build; a workspace-resolved import with NEITHER builds
//     locally and then cannot be tidied and writes no go.sum, which the cache-key
//     script names by explicit path and hard-errors on;
//   - the provider SDK is a direct require.
func TestThisModulesRequiresAreTheClientModuleAndTheProviderSDK(t *testing.T) {
	parsed := loadModFile(t)

	var ours []string
	for _, req := range parsed.Require {
		if strings.HasPrefix(req.Mod.Path, ourModulePrefix) {
			ours = append(ours, req.Mod.Path)
		}
	}

	// THE KNOWN POSITIVE. Without it, a go.mod this test failed to parse, or one
	// whose requires it read as empty, would pass silently.
	if len(ours) == 0 {
		t.Fatalf("this module requires nothing under %q, not even the collector client module; "+
			"the assertion below would then check nothing", ourModulePrefix)
	}

	for _, path := range ours {
		if path == theOnlyAdmittedRequire {
			continue
		}
		t.Errorf("this module requires %q. The ONLY module of ours a collector may require is the "+
			"collector client module (%q): requiring the client or the server would put this "+
			"collector back inside the binary it exists to be outside of.",
			path, theOnlyAdmittedRequire)
	}
	if !slices.Contains(ours, theOnlyAdmittedRequire) {
		t.Errorf("this module does not require %q", theOnlyAdmittedRequire)
	}

	var replaced bool
	for _, rep := range parsed.Replace {
		if rep.Old.Path != theOnlyAdmittedRequire {
			continue
		}
		replaced = true
		if !strings.HasPrefix(rep.New.Path, "../") {
			t.Errorf("the collector client module's replace points at %q; it must be the sibling "+
				"directory in this repository, not a published version", rep.New.Path)
		}
	}
	if !replaced {
		t.Errorf("this module requires %q with no replace directive. A bare require of an "+
			"unpublished module cannot resolve.", theOnlyAdmittedRequire)
	}

	const sdk = "gitlab.com/gitlab-org/api/client-go"
	var found bool
	for _, req := range parsed.Require {
		if req.Mod.Path == sdk {
			found = true
			if req.Indirect {
				t.Errorf("%q is required indirectly; this module is its consumer", sdk)
			}
		}
	}
	if !found {
		t.Errorf("this module does not require %q; the module that uses the SDK is the one that "+
			"declares it", sdk)
	}
}
