// SPDX-License-Identifier: Apache-2.0

package awswalk

import (
	"slices"
	"testing"
)

// env_test.go — the environment list's own shape: sorted, free of duplicates, and
// carrying the non-AWS names for their target OS. The census against the pinned
// SDK's read set is env_policing_test.go's.

// TestEnv_TheNonAWSNamesAreListedForTheirTargetOS covers the names no closure
// census reaches. HOME on unix and USERPROFILE on windows, each only there: the
// SDK resolves both shared files through os.UserHomeDir, so without it no
// profile, SSO session or shared-file assumed role is reachable, and an unknown
// target OS is treated as unix. The six proxy names, upper and lower case,
// because net/http.ProxyFromEnvironment reads both spellings and the SDK's
// default HTTP client installs that proxy function. The trust-root pair,
// because the listed AWS_CA_BUNDLE overrides the SDK's own bundle without
// reaching crypto/x509's system pool.
func TestEnv_TheNonAWSNamesAreListedForTheirTargetOS(t *testing.T) {
	unix := EnvAllowlist("linux")
	if !slices.Contains(unix, "HOME") {
		t.Error("HOME is absent from the unix list; without it the SDK reaches no shared config or credentials file")
	}
	if slices.Contains(unix, "USERPROFILE") {
		t.Error("USERPROFILE is on the unix list, where nothing reads it")
	}
	windows := EnvAllowlist("windows")
	if !slices.Contains(windows, "USERPROFILE") {
		t.Error("USERPROFILE is absent from the windows list; os.UserHomeDir reads it there")
	}
	if slices.Contains(windows, "HOME") {
		t.Error("HOME is on the windows list, where os.UserHomeDir does not read it")
	}
	if !slices.Contains(EnvAllowlist("freebsd"), "HOME") {
		t.Error("an unknown target OS must be treated as unix-like")
	}

	listed := map[string]bool{}
	for _, n := range unix {
		listed[n] = true
	}
	for _, name := range []string{
		"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy",
	} {
		if !listed[name] {
			t.Errorf("%s is absent; an operator who has not listed it gets a collector that cannot dial an "+
				"endpoint the AWS CLI on the same host reaches, surfacing as a transport error rather than as "+
				"an explanation", name)
		}
	}
	for _, name := range []string{"SSL_CERT_FILE", "SSL_CERT_DIR"} {
		if !listed[name] {
			t.Errorf("%s is absent, leaving a half-covered trust story: AWS_CA_BUNDLE is listed and does not "+
				"reach the standard library's system pool", name)
		}
	}
}

// TestEnv_TheListIsSortedAndFreeOfDuplicates pins the property the install
// documentation depends on: it is generated from this list, so an unstable order
// would produce a spurious diff on every regeneration.
func TestEnv_TheListIsSortedAndFreeOfDuplicates(t *testing.T) {
	got := EnvAllowlist("linux")
	if !slices.IsSorted(got) {
		t.Error("the environment list is not sorted; the install documentation is generated from it")
	}
	seen := map[string]bool{}
	for _, n := range got {
		if seen[n] {
			t.Errorf("%s appears twice", n)
		}
		seen[n] = true
	}
}
