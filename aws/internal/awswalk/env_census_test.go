// SPDX-License-Identifier: Apache-2.0

//go:build policing

package awswalk

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

// env_census_test.go — THE INSTRUMENTS the environment census in
// env_test.go runs, split out for length.
//
// EVERY ONE READS THE PINNED MODULE CACHE, which is why the census's own fence
// opens this module's go.mod and go.sum: those two files decide the dependency
// set these helpers walk, and they are the only part of it a cache key can see.

// awsEnvNameRE matches an AWS_ environment variable name as a Go string literal.
var awsEnvNameRE = regexp.MustCompile(`"(AWS_[A-Z0-9_]+)"`)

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

// closurePackage is one aws-sdk-go-v2 service package of the dependency
// closure and the directory its sources are in.
type closurePackage struct{ path, dir string }

// listClosureServicePackages runs one `go list -deps` over this package's
// dependency closure for the life of the test process.
var listClosureServicePackages = sync.OnceValues(func() ([]closurePackage, error) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}} {{.Dir}}", "./...").Output()
	if err != nil {
		return nil, err
	}
	var pkgs []closurePackage
	for line := range strings.Lines(string(out)) {
		path, dir, _ := strings.Cut(strings.TrimSpace(line), " ")
		if !strings.Contains(path, "/aws-sdk-go-v2/service/") || strings.Contains(path, "/internal/") {
			continue
		}
		if strings.HasSuffix(path, "/types") || strings.HasSuffix(path, "/schemas") ||
			strings.HasSuffix(path, "/document") {
			continue
		}
		pkgs = append(pkgs, closurePackage{path: path, dir: dir})
	}
	slices.SortFunc(pkgs, func(a, b closurePackage) int { return strings.Compare(a.path, b.path) })
	return slices.CompactFunc(pkgs, func(a, b closurePackage) bool { return a.path == b.path }), nil
})

// closureServicePackages enumerates the aws-sdk-go-v2 service packages in this
// module's dependency closure, with their directories, excluding the generated
// types and schema sub-packages that declare no client.
func closureServicePackages(t *testing.T) []closurePackage {
	t.Helper()
	pkgs, err := listClosureServicePackages()
	if err != nil {
		t.Fatalf("enumerate the dependency closure: %v", err)
	}
	return pkgs
}

// closureEndpointReads returns every AWS_ENDPOINT_URL_ name a service package
// of the dependency closure reads in its endpoints.go, mapped to that package.
func closureEndpointReads(t *testing.T) map[string]string {
	t.Helper()
	reads := map[string]string{}
	for _, pkg := range closureServicePackages(t) {
		for _, name := range awsNamesInFile(t, filepath.Join(pkg.dir, "endpoints.go")) {
			if strings.HasPrefix(name, "AWS_ENDPOINT_URL_") {
				reads[name] = pkg.path
			}
		}
	}
	return reads
}

// awsNamesInPackage returns every AWS_ name appearing as a string literal in a
// package's non-test Go sources.
func awsNamesInPackage(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		names = append(names, awsNamesInFile(t, filepath.Join(dir, e.Name()))...)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// awsNamesInFile returns every AWS_ name appearing as a string literal in one
// file. A file that does not exist yields nothing, which is correct for a service
// package with no endpoints.go.
func awsNamesInFile(t *testing.T, path string) []string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var names []string
	for _, m := range awsEnvNameRE.FindAllStringSubmatch(string(body), -1) {
		names = append(names, m[1])
	}
	slices.Sort(names)
	return slices.Compact(names)
}
