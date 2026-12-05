// SPDX-License-Identifier: Apache-2.0

//go:build policing

package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/collect"
	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/ghgraph"
	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/walk"
)

// readme_test.go — THE DOCUMENTATION GATE, asserted against what the reader
// reads: the README's kind table, its relationships and its parameter table,
// each compared against the values the walk actually applies.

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

// TestTheReadmeNamesEveryDeclaredKindAndRelationship closes the prose half of the
// vocabulary, which nothing compared to anything.
//
// THE EXPECTATION IS DERIVED FROM THE VOCABULARY RATHER THAN WRITTEN OUT. A list
// of kinds and edge types retyped here would go stale on the same change the
// README does, and on the same day; reading the declared vocabulary means a class
// added to the collector and not to the document is a red, which is the direction
// that matters. Nothing in this row pins HOW MANY there are: a count in prose is
// a second copy of the list that can disagree with it silently, and the two count
// words this module's README used to carry were both wrong the moment a class was
// added.
//
// WHAT IT CANNOT PROVE is that the sentence about a class is TRUE. That is a
// reader's job and a reviewer's; what it proves is that the document has not
// simply stopped mentioning something the collector produces.
func TestTheReadmeNamesEveryDeclaredKindAndRelationship(t *testing.T) {
	doc := readme(t)

	// THE KIND HALF MATCHES THE TABLE ROW, NOT THE WORD. Every kind but one is an
	// ordinary English word this document uses many times over — `repository`
	// twenty-three times, `environment` twenty-two — so a substring search was
	// satisfied by prose that says nothing about the vocabulary. Measured on this
	// tree: deleting the whole `user` table row AND the section describing the
	// people left the row green, because the word survived elsewhere.
	//
	// The row is the carrier because it is what a reader consults: a kind in the
	// first cell of a table row is the document DESCRIBING that kind, and a kind
	// mentioned in a sentence is not.
	for _, kind := range ghgraph.ResourceTypes() {
		row := regexp.MustCompile(`(?m)^\| ` + regexp.QuoteMeta(kind) + ` \|`)
		if !row.MatchString(doc) {
			t.Errorf("the README's kind table carries no row for %q, which this collector emits "+
				"and a consumer queries on. A mention in a sentence is not the table an operator "+
				"reads to find out what the graph contains.", kind)
		}
	}
	for _, edgeType := range ghgraph.EdgeTypes() {
		if !strings.Contains(doc, edgeType) {
			t.Errorf("the README never names the relationship %q, which this collector emits",
				edgeType)
		}
	}

	// THE KNOWN POSITIVE for the matcher: a relationship this collector declares
	// and does NOT emit is named too, as an absence the document states on
	// purpose. Without it a matcher that found every string in any document would
	// pass this row unchanged.
	if !strings.Contains(doc, ghgraph.EdgeRunsIn) {
		t.Errorf("the README never names %q, whose deliberate absence is a documented property "+
			"of this collector", ghgraph.EdgeRunsIn)
	}
	// AND NO COUNT WORD STANDS IN FOR THE LIST. These are the two the document
	// carried, each a second copy of a list it sits beside.
	for _, stale := range []string{"eleven resource kinds", "Six relationship types"} {
		if strings.Contains(doc, stale) {
			t.Errorf("the README carries %q. A count of a list the collector decides is a copy of "+
				"that list which nothing keeps true; name the classes instead", stale)
		}
	}
}

// TestTheReadmeCapTableCarriesTheRealDefaults closes the prose half of the same
// property the collect package pins as literals.
//
// THE TABLE IS OPERATOR-FACING AND NOTHING COMPARED IT TO ANYTHING. A reader
// plans a collect from those two numbers, and they were free to disagree with
// the code: measured on this tree, changing both defaults left every package
// green and the table silently false. So the document is read and the numbers in
// it are compared against the constants the walk actually applies — which is the
// one direction that has to hold, since the collect package separately pins
// those constants to the parity literals.
func TestTheReadmeCapTableCarriesTheRealDefaults(t *testing.T) {
	doc := readme(t)
	for _, row := range []struct {
		parameter string
		value     int
	}{
		{parameter: "max_runs", value: collect.DefaultMaxRuns},
		{parameter: "max_deployments", value: collect.DefaultMaxDeployments},
	} {
		// The row as the table writes it: the parameter in backticks, then the
		// default, then the ceiling.
		want := fmt.Sprintf("| `%s` | %d | %d |", row.parameter, row.value, walk.CapCeiling)
		if !strings.Contains(doc, want) {
			t.Errorf("the README's parameter table carries no row %q. An operator plans a collect "+
				"from that table, so a default it states and the walk does not apply is a number "+
				"a reader acts on and the collector ignores", want)
		}
	}

	// THE KNOWN POSITIVE for the matcher: a row this collector does NOT document
	// must be absent, so an assertion that passed against any document would not
	// pass here.
	if strings.Contains(doc, "| `max_runners` |") {
		t.Error("the README documents a parameter this collector does not take")
	}
}
