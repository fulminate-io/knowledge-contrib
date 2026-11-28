// SPDX-License-Identifier: Apache-2.0

//go:build policing

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/installentry"
)

// family_census_policing_test.go — THIS MODULE NEVER CLAIMS THE BUILT-IN GRAPH TYPE NAME.
//
// `cicd` is a BUILT-IN graph type: the client's own validator refuses to
// register it, and the refusal is emitted before any wire call is dispatched. So
// a collector cannot claim the name however it is spelled — and this module
// names nothing else and attempts nothing else.
//
// WHY A CENSUS AND NOT ONE ASSERTION ON THE FAMILY CONSTANT. The constant is one
// site; the failure this guards against is a `cicd` literal appearing somewhere
// ELSE later — a second family constant, a default, a config-entry key in a
// worked example, a fallback in an install helper. A shape census over every
// file catches the site that has not been written yet.
//
// THE ONE EXEMPTION IS DECLARED RATHER THAN PATTERN-MATCHED, and it is real: the
// node `source` field carries the tag `cicd` deliberately, because that field
// names the DOMAIN a node came from rather than the module that produced it. A
// consumer reading CI/CD resources across providers filters on it.

// exemptCICDLiterals are the sites where the literal `cicd` is CORRECT, by file
// and by the reason it is there. A new entry needs its own reason.
var exemptCICDLiterals = map[string]string{
	filepath.Join("internal", "bbgraph", "vocab.go"): "SourceTag: the node `source` field names " +
		"the DOMAIN the node came from rather than the collector family, and every CI/CD " +
		"provider's nodes carry it",
	filepath.Join("internal", "walk", "walk_test.go"): "the assertion that the provider metadata " +
		"is NOT the family name while the source tag IS the domain tag",
	"family_census_test.go": "the declared-family row, which asserts the worked entry carries " +
		"no such key",
	"family_census_policing_test.go": "this census's own subject, including the planted control it " +
		"is driven over",
}

// TestTheBuiltInFamilyNameAppearsOnlyInItsLiveExemptions is the census. It walks the module once:
// a `cicd` literal outside the declared exemptions is a hit, and an exempt file
// that carries no such literal is a stale exemption, which would hide a NEW one
// added to that file later.
func TestTheBuiltInFamilyNameAppearsOnlyInItsLiveExemptions(t *testing.T) {
	files := moduleGoFiles(t)
	if len(files) == 0 {
		t.Fatal("the census found no Go files; it is not reading the module")
	}
	assertTheCensusDetectsTheLiteral(t)

	var hits []string
	exemptHits := make(map[string]int, len(exemptCICDLiterals))
	for _, path := range files {
		relative := relativeToModule(t, path)
		lines := literalLines(t, path, "cicd")
		if _, exempt := exemptCICDLiterals[relative]; exempt {
			exemptHits[relative] += len(lines)
			continue
		}
		for _, line := range lines {
			hits = append(hits, relative+":"+strconv.Itoa(line))
		}
	}
	if len(hits) > 0 {
		t.Errorf(`%d site(s) carry the literal %q outside the declared exemptions:
  %s
That name is a built-in graph type and the client refuses to register it; this collector's family is %q.`,
			len(hits), "cicd", strings.Join(hits, "\n  "), installentry.FamilyName)
	}
	for relative, reason := range exemptCICDLiterals {
		if exemptHits[relative] == 0 {
			t.Errorf("%s is exempted (%s) but carries no such literal; a stale exemption hides "+
				"the next one added to that file", relative, reason)
		}
	}
}

// assertTheCensusDetectsTheLiteral is the KNOWN POSITIVE: the matcher is driven
// over a planted source that carries the literal, in this same run, so a census
// that read nothing cannot report a clean module.
func assertTheCensusDetectsTheLiteral(t *testing.T) {
	t.Helper()
	const planted = `package p
const family = "cicd"
`
	parsed, err := parser.ParseFile(token.NewFileSet(), "planted.go", planted, 0)
	if err != nil {
		t.Fatalf("parsing the planted control: %v", err)
	}
	var found int
	ast.Inspect(parsed, func(n ast.Node) bool {
		if isLiteral(n, "cicd") {
			found++
		}
		return true
	})
	if found != 1 {
		t.Fatalf("the planted control produced %d hits, want 1; the census is not detecting the "+
			"literal and its zero below would mean nothing", found)
	}
}

// literalLines is every line of a file carrying this exact string literal.
func literalLines(t *testing.T, path, want string) []int {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	var lines []int
	ast.Inspect(file, func(n ast.Node) bool {
		if isLiteral(n, want) {
			lines = append(lines, fset.Position(n.Pos()).Line)
		}
		return true
	})
	return lines
}

// isLiteral reports whether a node is exactly this string literal. It reads the
// UNQUOTED value, so a literal spelled with escapes is caught too.
func isLiteral(n ast.Node, want string) bool {
	lit, ok := n.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	value, err := strconv.Unquote(lit.Value)
	return err == nil && value == want
}
