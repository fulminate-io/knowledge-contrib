// SPDX-License-Identifier: Apache-2.0

//go:build policing

package awswalk

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// pinned_modules_test.go — THE INSTRUMENTS the censuses over the pinned AWS SDK
// sources run: the resolution of a dependency module's directory in the module
// cache, and the cache fence on the two files that decide which versions those
// directories hold.

// moduleDirs holds every module directory moduleDir has resolved in this test
// process, keyed by module path.
var moduleDirs struct {
	sync.Mutex
	byModule map[string]string
}

// moduleDir resolves one dependency module's directory in the pinned module
// cache, running one go list child per module for the life of the test process
// and answering a repeat from moduleDirs.
func moduleDir(t *testing.T, pkg string) string {
	t.Helper()
	mod := moduleOf(pkg)
	moduleDirs.Lock()
	defer moduleDirs.Unlock()
	if dir, ok := moduleDirs.byModule[mod]; ok {
		return dir
	}
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", mod).Output() //nolint:gosec // a literal module path
	if err != nil {
		t.Fatalf("resolve the module directory for %s: %v", pkg, err)
	}
	dir := strings.TrimSpace(string(out))
	if dir == "" {
		t.Fatalf("the module for %s resolved to an empty directory", pkg)
	}
	// A service PACKAGE lives under its module directory; the module for an
	// aws-sdk-go-v2 service is the package path itself.
	if moduleDirs.byModule == nil {
		moduleDirs.byModule = map[string]string{}
	}
	moduleDirs.byModule[mod] = dir
	return dir
}

// moduleOf returns the module path a package belongs to. Every aws-sdk-go-v2
// service is its own module, so the package path IS the module path.
func moduleOf(pkg string) string { return pkg }

// fenceTestCacheOnPinnedModules is the cache fence for the censuses that read
// the pinned SDK sources.
//
// WHAT IT IS FOR. `go test` keys a package's stored result on the files a run
// opened, and it DROPS any opened name that does not resolve inside the tested
// package's own module root. These censuses read the pinned SDK sources out of
// GOMODCACHE, which is a machine-dependent path outside every module — so
// without a fence a census is cacheable against a dependency set it never read,
// and the symptom is a stored PASS after an SDK bump that changed what it reads.
//
// THE IN-MODULE SYMLINK REMEDY THIS REPOSITORY USES ELSEWHERE DOES NOT TRANSFER:
// GOMODCACHE is not in the repository and cannot be linked from it. What CAN be
// fenced is the thing that DECIDES the closure — this module's own go.mod and
// go.sum, which name every dependency and its version. Opening them puts the
// pinned version set into this package's cache key, so any change to the closure
// re-runs the census. A dependency whose CONTENT changed without its version
// changing is outside that guarantee, and the module proxy's checksum database
// is what makes that case not arise.
//
// IT IS CALLED FROM EACH TEST AND NEVER FROM TestMain: the go tool installs the
// opened-file hook inside m.Run, so a fence in TestMain opens its files outside
// the recording window and reaches no cache key at all — while looking, in the
// diff and in a green run, exactly like a fence that works.
func fenceTestCacheOnPinnedModules(t *testing.T) {
	t.Helper()
	opened := 0
	for _, name := range []string{"go.mod", "go.sum"} {
		// The module root is two directories up from internal/awswalk.
		path := filepath.Join("..", "..", name)
		if _, err := os.ReadFile(path); err != nil {
			t.Fatalf("test-cache fence: %s: %v", path, err)
		}
		opened++
	}
	// THE FLOOR IS THE KNOWN POSITIVE. A fence that opened nothing is
	// indistinguishable from no fence and fails exactly as silently.
	if opened != 2 {
		t.Fatalf("test-cache fence: opened %d of the 2 files that decide this module's dependency closure", opened)
	}
}
