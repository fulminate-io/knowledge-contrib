// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// describe_sensitive_test.go — the EMPTY-SENSITIVE MARK: the per-name boolean a
// collector sets when it tells a name PRESENT AND EMPTY apart from ABSENT, and
// the third line-oriented answer the installer's table generator reads.
//
// WHY THE MARK EXISTS AT ALL. A worked entry that renders `${NAME:-}` hands the
// child that name present and empty, because the reference resolves to the
// empty string in the process that serves the collect. For a collector that
// treats empty as absent, that is inert; for one that refuses the name, branches
// on its presence, or hands it to a dependency that does either, it is a broken
// collect. Only the collector knows which it is, so the collector says so here
// and the installer's documentation gate reads the answer rather than carrying a
// list of its own.
//
// WHY IT IS ITS OWN ANSWER RATHER THAN A FOURTH COLUMN ON THE CLASS TABLE. The
// class table's printed rows are read by a consumer that greps a WHOLE LINE with
// a trailing anchor, so any appended field — populated or empty — stops matching
// and every collector declaring that row takes the wrong branch. The mark
// therefore travels on its own switch, its own generated function and its own
// print arm, and the class table stays byte-identical.

// TestEmptySensitiveNames answers each environment with its marked names,
// sorted. Every row also cross-checks the class table: each marked not-carried
// name is in the answer and in no EnvTable row, because the class table drops
// that class by construction and an implementation that folded the mark into it
// would lose the name; and EnvTable is not empty, so an implementation that
// returned nothing for everything satisfies no row.
//
// The fixture row's want is read from the fixture rather than transcribed, and
// it carries at least two marked names on two classes, one of them not-carried.
// The sorted row pins the same determinism EnvTable has: the answer is baked
// into a generated shell function whose drift gate diffs it. The unmarked row is
// the arm most shipped collectors take: an empty answer is the correct answer.
func TestEmptySensitiveNames(t *testing.T) {
	fixture := fixtureDeclaration().Environment
	var fixtureMarked []string
	markedNotCarried := 0
	for _, e := range fixture {
		if e.EmptySensitive {
			fixtureMarked = append(fixtureMarked, e.Name)
			if e.Class == EnvClassNotCarried {
				markedNotCarried++
			}
		}
	}
	if len(fixtureMarked) < 2 {
		t.Fatalf("the fixture marks %d names; its row needs at least two, on two classes, to mean anything", len(fixtureMarked))
	}
	if markedNotCarried == 0 {
		t.Fatal("the fixture marks no not-carried name, so the class this answer exists for is untested")
	}
	slices.Sort(fixtureMarked)
	unmarked := slices.Clone(fixture)
	for i := range unmarked {
		unmarked[i].EmptySensitive = false
	}

	for _, tc := range []struct {
		name        string
		environment []EnvDeclaration
		want        []string
	}{
		{name: "fixture", environment: fixture, want: fixtureMarked},
		{name: "sorted", environment: []EnvDeclaration{
			{Name: "ZED", Class: EnvClassSelector, EmptySensitive: true},
			{Name: "ALPHA", Class: EnvClassSecret, EmptySensitive: true},
			{Name: "MIDDLE", Class: EnvClassNotCarried, EmptySensitive: true},
			{Name: "UNMARKED", Class: EnvClassPath},
		}, want: []string{"ALPHA", "MIDDLE", "ZED"}},
		{name: "nothing-marked", environment: unmarked, want: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			decl := fixtureDeclaration()
			decl.Environment = tc.environment
			got := decl.EmptySensitiveNames()
			if len(got) != len(tc.want) || (len(tc.want) > 0 && !cmp.Equal(got, tc.want)) {
				t.Errorf("EmptySensitiveNames returned %q, want %q", got, tc.want)
			}
			table := decl.EnvTable()
			if len(table) == 0 {
				t.Error("the same declaration rendered no class rows either; this row would have passed vacuously")
			}
			for _, e := range tc.environment {
				if !e.EmptySensitive || e.Class != EnvClassNotCarried {
					continue
				}
				if !slices.Contains(got, e.Name) {
					t.Errorf("EmptySensitiveNames dropped the marked not-carried name %q", e.Name)
				}
				for _, row := range table {
					if strings.Contains(row, e.Name) {
						t.Errorf("EnvTable rendered %q for a not-carried name; the mark must not have widened the class table", row)
					}
				}
			}
		})
	}
}
