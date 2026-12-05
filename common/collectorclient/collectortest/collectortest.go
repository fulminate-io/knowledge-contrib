// SPDX-License-Identifier: Apache-2.0

// Package collectortest is the test support collector modules share: the
// goroutine-leak gate, the test-cache fence over a linked tree, and Service, a
// recording CollectorService a collector program is run against. It is linked
// into no collector binary.
package collectortest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/goleak"
)

// VerifyNoGoroutineLeaks is the goleak gate a collector package installs from
// its own TestMain:
//
//	func TestMain(m *testing.M) { collectortest.VerifyNoGoroutineLeaks(m) }
//
// The options are passed to goleak.VerifyTestMain unchanged; the allowlist is
// empty unless the caller passes entries.
func VerifyNoGoroutineLeaks(m *testing.M, opts ...goleak.Option) {
	goleak.VerifyTestMain(m, opts...)
}

// FenceTestCacheOnLinkedTree opens every .go, .json, go.mod and go.sum file
// under the testdata symlink link, skipping nested testdata and .git
// directories, and returns how many it opened, failing the test when it opened
// fewer than minFiles.
//
// go test keys a package's cached result on the files the run opened inside
// the tested module; opening the linked files through a name under the
// module's own testdata puts them in that key. Call it from each test, never
// from TestMain, through a local wrapper named fenceTestCache...
func FenceTestCacheOnLinkedTree(t *testing.T, link string, minFiles int) int {
	t.Helper()
	opened := 0
	if err := walkLinkedTree(link, &opened); err != nil {
		t.Fatalf("test-cache fence: %v", err)
	}
	if opened < minFiles {
		t.Fatalf("test-cache fence: %s served %d files, fewer than the %d this fence requires", link, opened, minFiles)
	}
	return opened
}

// walkLinkedTree opens every fenced file under dir, recursing with os.ReadDir,
// which follows a symlinked dir, and adds the count to opened.
func walkLinkedTree(dir string, opened *int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read %s: %w", dir, err)
	}
	for _, entry := range entries {
		name := entry.Name()
		path := filepath.Join(dir, name)
		if entry.IsDir() {
			if name == "testdata" || name == ".git" {
				continue
			}
			if err := walkLinkedTree(path, opened); err != nil {
				return err
			}
			continue
		}
		if !isFencedName(name) {
			continue
		}
		f, err := os.Open(path) //nolint:gosec // a path built from the caller's own testdata link
		if err != nil {
			return fmt.Errorf("open %s: %w", path, err)
		}
		_ = f.Close()
		*opened++
	}
	return nil
}

// isFencedName reports whether name is a .go, .json, go.mod or go.sum file.
func isFencedName(name string) bool {
	return strings.HasSuffix(name, ".go") || strings.HasSuffix(name, ".json") || name == "go.mod" || name == "go.sum"
}
