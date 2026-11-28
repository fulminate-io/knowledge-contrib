// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/installentry"
)

// family_census_test.go — the family this module declares is its own: the worked
// entry is keyed by it and claims no `cicd` key. The census over every file of
// the module is family_census_policing_test.go's.

// TestTheDeclaredFamilyIsThisCollectorsOwn is the positive half: the module does
// name a family, and it is the one the README's worked entry is keyed by.
func TestTheDeclaredFamilyIsThisCollectorsOwn(t *testing.T) {
	if installentry.FamilyName != "bitbucket-pipelines" {
		t.Errorf("the declared family is %q", installentry.FamilyName)
	}
	if _, keyed := installentry.Worked().Collectors[installentry.FamilyName]; !keyed {
		t.Error("the worked entry is not keyed by the declared family")
	}
	if _, claimed := installentry.Worked().Collectors["cicd"]; claimed {
		t.Error("the worked entry claims the built-in graph type name")
	}
	if n := len(installentry.Worked().Collectors); n != 1 {
		t.Errorf("the worked entry declares %d collectors, want 1", n)
	}
}
