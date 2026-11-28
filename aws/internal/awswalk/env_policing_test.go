// SPDX-License-Identifier: Apache-2.0

//go:build policing

package awswalk

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// env_policing_test.go — THE ENVIRONMENT CENSUS, run against the SDK's ACTUAL read set
// rather than against a transcribed list.
//
// WHY A CENSUS AND NOT A GOLDEN LIST. The names in env.go are what an operator
// copies into a config entry's `env` block, and that block is the collector's
// WHOLE environment: a name the SDK reads and the block omits is simply absent
// from the child, and the symptom is an operator who set AWS_PROFILE and got no
// credentials with nothing to act on. A golden list drifts the moment the SDK is
// bumped and nothing notices.
//
// THE CENSUS IS OVER THE MODULE'S PINNED DEPENDENCY CLOSURE, not its import list,
// and that is the half a naive census loses: `config` pulls in sts, sso, ssooidc
// and signin to resolve the credential chain, and each reads its own
// AWS_ENDPOINT_URL_<SERVICE> name. An operator pointing STS at a private endpoint
// is authenticating through exactly the client an import-list census never sees.
//
// IT DIFFS IN BOTH DIRECTIONS. Closure-minus-listed finds what the entry would
// fail to supply; listed-minus-closure finds what is listed for no reader. Either
// is a defect and either fails.

// fenceTestCacheOnPinnedModules is the cache fence for the census below.
//
// WHAT IT IS FOR. `go test` keys a package's stored result on the files a run
// opened, and it DROPS any opened name that does not resolve inside the tested
// package's own module root. This census reads the pinned SDK sources out of
// GOMODCACHE, which is a machine-dependent path outside every module — so
// without a fence the census is cacheable against a dependency set it never read,
// and the symptom is a stored PASS after an SDK bump that added a name.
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

// TestEnv_TheListedAWSNamesAreExactlyTheNamesTheClosureReads diffs the listed
// AWS_ names against what the pinned dependency closure reads, in both
// directions. Every AWS_ name the pinned config package reads must be listed, or
// an operator's setting is silently ignored. Every listed AWS_ name must be read
// by the config package or, for an AWS_ENDPOINT_URL_ name, by a service
// package's endpoints.go in the closure, or the list asks an operator to
// configure a line for no effect.
func TestEnv_TheListedAWSNamesAreExactlyTheNamesTheClosureReads(t *testing.T) {
	fenceTestCacheOnPinnedModules(t)

	dir := moduleDir(t, "github.com/aws/aws-sdk-go-v2/config")
	read := awsNamesInPackage(t, dir)
	if len(read) < 20 {
		t.Fatalf("the census found only %d AWS_ names in the pinned config package at %s; that is far below "+
			"what the credential chain reads, so the census is broken rather than the list", len(read), dir)
	}

	listed := map[string]bool{}
	for _, n := range EnvAllowlist("linux") {
		listed[n] = true
	}
	var missing []string
	for _, n := range read {
		if !listed[n] {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		t.Errorf(`the pinned aws-sdk-go-v2/config package reads %d name(s) this collector's environment list does not carry: %v.
An operator whose entry omits one has a collector that silently ignores a setting they made.`, len(missing), missing)
	}

	reads := map[string]bool{}
	for _, n := range read {
		reads[n] = true
	}
	for name := range closureEndpointReads(t) {
		reads[name] = true
	}
	var orphans []string
	for _, name := range EnvAllowlist("linux") {
		if !strings.HasPrefix(name, "AWS_") {
			continue // HOME and the stdlib names have their own test below.
		}
		if !reads[name] {
			orphans = append(orphans, name)
		}
	}
	if len(orphans) > 0 {
		t.Errorf("this collector's environment list carries %d AWS_ name(s) nothing in its dependency closure "+
			"reads: %v", len(orphans), orphans)
	}
}

// TestEnv_EveryServiceInTheClosureHasItsEndpointName is the TRANSITIVE half, and
// it is the one an import-list census loses.
//
// It enumerates the service packages in this module's `go list -deps` closure and
// reads each one's own endpoints.go for the AWS_ENDPOINT_URL_<SERVICE> literal it
// composes at runtime. A service reached only through the credential chain —
// sts, sso, ssooidc, signin — is in that closure and in no import of this module.
func TestEnv_EveryServiceInTheClosureHasItsEndpointName(t *testing.T) {
	fenceTestCacheOnPinnedModules(t)

	services := closureServicePackages(t)
	if len(services) < 30 {
		t.Fatalf("the closure census found only %d service packages; this module builds clients for thirty and "+
			"the credential chain adds four more, so the census is broken rather than the list", len(services))
	}

	listed := map[string]bool{}
	for _, n := range serviceEndpointEnvNames {
		listed[n] = true
	}
	var missing []string
	for name, pkg := range closureEndpointReads(t) {
		if !listed[name] {
			missing = append(missing, name+" (from "+pkg+")")
		}
	}
	slices.Sort(missing)
	if len(missing) > 0 {
		t.Errorf(`%d service endpoint override name(s) are read by a package in this module's closure and are not listed: %v.
A missing one leaves an operator's private-endpoint override SILENTLY unset on exactly the client the credential chain authenticates through.`, len(missing), missing)
	}

	// THE TRANSITIVE ARM, ASSERTED BY NAME rather than left to the count: these
	// four are reached only through `config`, and a census built from this
	// module's import list would carry none of them.
	for _, transitive := range []string{
		"AWS_ENDPOINT_URL_STS", "AWS_ENDPOINT_URL_SSO",
		"AWS_ENDPOINT_URL_SSO_OIDC", "AWS_ENDPOINT_URL_SIGNIN",
	} {
		if !listed[transitive] {
			t.Errorf("%s is absent; it is read by a client this module never imports directly and reaches only "+
				"through the credential chain", transitive)
		}
	}
}
