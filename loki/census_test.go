// SPDX-License-Identifier: Apache-2.0

//go:build policing

package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// census_test.go — THE SOURCE CENSUSES, each carrying its own known positive.
//
// WHY THESE ARE TESTS AND NOT CORPUS CHECKS. A corpus check reports the sites
// where a SHAPE IS PRESENT; it has no vocabulary for "this named file must
// still contain X", for a per-file allowlist carrying the reason each entry is
// admissible, or for a module-scoped contract. What a check CAN express here —
// a bare import path as a literal — matches the path wherever the literal
// appears rather than binding an import spec, so it would flag a mention in a
// comment and miss an aliased import. The census below binds the import spec
// through go/parser, which is what the assertion actually needs.
//
// A CENSUS THAT READ NOTHING PASSES EXACTLY AS LOUDLY AS ONE THAT READ
// EVERYTHING AND FOUND NOTHING WRONG, which is why each carries a known
// positive naming a file it is certain about.

// moduleRoot is the directory holding this module's go.mod. The walk starts
// here rather than at the repository root: the assertion is about THIS MODULE'S
// sources, and a walk that wandered into a sibling would report another
// module's imports as this one's.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("locating the working directory: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("no go.mod at or above %s", dir)
		}
		dir = parent
	}
}

// nonTestGoFiles returns every non-test Go file of this module, repo-relative to
// the module root.
//
// THE SCOPE IS NON-TEST FILES, and that is the rule rather than an oversight: a
// TEST that drives a container runtime or reads another module's checked-in
// files is the harness's business, while a COLLECTOR that shells out is the
// violation both censuses below are about.
func nonTestGoFiles(t *testing.T) map[string][]byte {
	t.Helper()
	root := moduleRoot(t)
	out := map[string][]byte{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		//nolint:gosec // G122: the path is the walker's own entry under this module's root.
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		out[rel] = body
		return nil
	})
	if err != nil {
		t.Fatalf("walking the module: %v", err)
	}
	return out
}

// importsOf parses one file and returns its import paths, unquoted. An ALIASED
// import carries the same path, which is why the paths are read from the parsed
// spec rather than matched as text.
func importsOf(t *testing.T, name string, body []byte) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), name, body, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("parsing %s: %v", name, err)
	}
	out := make([]string, 0, len(file.Imports))
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatalf("%s: unquoting the import %s: %v", name, spec.Path.Value, err)
		}
		out = append(out, path)
	}
	return out
}

// TestNoNonTestFileImportsTheKnowledgeClientOrServer is R1's own assertion, and
// it has NO OTHER CARRIER: nothing in the build fails on such an import, because
// the Go workspace resolves it happily.
//
// The assertion names the two `cmd/` prefixes rather than the whole
// github.com/fulminate-io/knowledge prefix, so the collector client module —
// which this module does require and does import — falsifies neither clause. That is
// deliberate and no exception is written for it: a census listing an exception
// nobody needs invites the next reader to widen it again.
func TestNoNonTestFileImportsTheKnowledgeClientOrServer(t *testing.T) {
	const (
		client = "github.com/fulminate-io/knowledge/cmd/knowledge/"
		server = "github.com/fulminate-io/knowledge/cmd/knowledge/server/"
	)
	files := nonTestGoFiles(t)
	for name, body := range files {
		for _, path := range importsOf(t, name, body) {
			if strings.HasPrefix(path, client) || strings.HasPrefix(path, server) {
				t.Errorf("%s imports %q; this module is a separate binary and imports nothing of the knowledge client or server",
					name, path)
			}
		}
	}

	// KNOWN POSITIVE: the census read a file it is certain about, and that file
	// really is this module's. A mistyped root, a rename or a walk that started
	// in the wrong directory would otherwise leave this passing over nothing.
	assertCensusSawItsSubject(t, files)
}

// TestNoNonTestFileSpawnsAProcess is the coarse spawn carrier. A collector that
// shelled out to docker, or to logcli, would be the violation; a TEST that
// drives a container runtime to stand a venue up is outside this census by the
// non-test scope rule stated above.
//
// A PROCESS CANNOT BE SPAWNED FROM GO WITHOUT IMPORTING ONE OF THE PACKAGES
// THAT CAN SPAWN IT, which is why the census is over imports rather than over
// call shapes: a call shape moves one construct over and a pattern misses it.
// The syscall half is NOT a ban on the import. syscall carries the signal
// numbers a long-lived process needs alongside its exec primitives, so banning
// the package would ban handling SIGTERM, and a collector that cannot be asked
// to stop is a worse outcome than the one this census exists to prevent. The
// allowlist below names each file admitted and WHY, and the primitive check
// underneath is what the ban is really about.
func TestNoNonTestFileSpawnsAProcess(t *testing.T) {
	// syscallAllowlist admits a file to import syscall, with the reason. An
	// entry is a per-file permission, not a standing one: a file that no longer
	// needs it fails the staleness assertion below rather than keeping it.
	syscallAllowlist := map[string]string{}
	// spawnPrimitives are the selectors that actually start a process. They are
	// checked by NAME on the parsed tree, so an aliased import does not hide one.
	spawnPrimitives := map[string]bool{
		"Exec": true, "ForkExec": true, "StartProcess": true, "CreateProcess": true,
	}

	files := nonTestGoFiles(t)
	used := map[string]bool{}
	for name, body := range files {
		importsSyscall := false
		for _, path := range importsOf(t, name, body) {
			switch {
			case path == "os/exec":
				t.Errorf("%s imports %q, which runs a subprocess; this collector speaks HTTP to Loki and spawns nothing",
					name, path)
			case path == "syscall":
				importsSyscall = true
			}
		}
		if importsSyscall {
			if _, ok := syscallAllowlist[name]; !ok {
				t.Errorf("%s imports syscall and is not in the allowlist; add it with the reason, or drop the import", name)
			}
			used[name] = true
		}
		if err := checkNoSpawnPrimitive(name, body, spawnPrimitives); err != nil {
			t.Error(err)
		}
	}

	// THE STALE-ENTRY DIRECTION, which is what keeps the allowlist a census
	// rather than a standing permission: an entry for a file that no longer
	// imports syscall is removed rather than left to cover a future one.
	for name := range syscallAllowlist {
		if !used[name] {
			t.Errorf("the allowlist admits %s to import syscall, but it does not import it; remove the entry", name)
		}
	}

	assertCensusSawItsSubject(t, files)
}

// checkNoSpawnPrimitive walks a file's syntax tree for a call to one of the
// process-starting selectors, whatever package it is qualified by, and returns
// every such call as one error for the Test to fail on.
func checkNoSpawnPrimitive(name string, body []byte, primitives map[string]bool) error {
	file, err := parser.ParseFile(token.NewFileSet(), name, body, 0)
	if err != nil {
		return fmt.Errorf("parsing %s: %w", name, err)
	}
	var errs []error
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || !primitives[sel.Sel.Name] {
			return true
		}
		pkg, _ := sel.X.(*ast.Ident)
		qualifier := "?"
		if pkg != nil {
			qualifier = pkg.Name
		}
		errs = append(errs, fmt.Errorf("%s calls %s.%s, which starts a process; this collector spawns nothing",
			name, qualifier, sel.Sel.Name))
		return false
	})
	return errors.Join(errs...)
}

// assertCensusSawItsSubject is both censuses' known positive.
func assertCensusSawItsSubject(t *testing.T, files map[string][]byte) {
	t.Helper()
	const certain = "internal/lokiapi/client.go"
	body, ok := files[certain]
	if !ok {
		names := make([]string, 0, len(files))
		for name := range files {
			names = append(names, name)
		}
		t.Fatalf("the census did not read %s, so it did not read this module; it read %v", certain, names)
	}
	// And that file really is the one meant: it declares the HTTP client this
	// module talks to Loki with. A file renamed to that path would otherwise
	// satisfy the check above.
	if !strings.Contains(string(body), "func NewClient(") {
		t.Fatalf("%s does not declare NewClient; the census is reading the wrong file", certain)
	}
	if len(files) < 8 {
		t.Fatalf("the census read %d non-test Go files, too few to be this module", len(files))
	}
}

// TestMainRunsTheRealCollectorThroughTheCollectorClient ties the shipped binary
// to the collector client module's entry point and to the real collector value.
func TestMainRunsTheRealCollectorThroughTheCollectorClient(t *testing.T) {
	body, err := os.ReadFile(filepath.Join(moduleRoot(t), "main.go"))
	if err != nil {
		t.Fatalf("reading main.go: %v", err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), "main.go", body, 0)
	if err != nil {
		t.Fatalf("parsing main.go: %v", err)
	}

	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Main" {
			return true
		}
		pkg, ok := sel.X.(*ast.Ident)
		if !ok || pkg.Name != "collectorclient" {
			return true
		}
		found = true
		return false
	})
	if !found {
		t.Fatal("main.go does not call collectorclient.Main; the shipped binary is not the collector program")
	}
	if !strings.Contains(string(body), "collect.Collector{}") {
		t.Fatal("main.go does not run the real collector")
	}
}
