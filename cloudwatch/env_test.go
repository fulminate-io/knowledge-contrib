// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

// env_test.go — the declared environment as a value.

// TestDeclaredEnvIsTheTargetOSTable pins the set per target operating system,
// as a table rather than a runtime.GOOS branch, which is what makes the Windows
// arm observable on runners that never run Go tests on Windows, and states the
// deliberate exclusion of the trust-store and proxy names as an assertion: on a
// host whose certificate bundle is not at a compiled-in default path, or behind a
// proxy, an operator who has not listed them cannot reach the endpoint, and the
// failure is a transport error rather than a credential one.
func TestDeclaredEnvIsTheTargetOSTable(t *testing.T) {
	t.Run("PerTargetOS", func(t *testing.T) {
		posix := DeclaredEnv(TargetPOSIX)
		windows := DeclaredEnv(TargetWindows)

		if !slices.IsSorted(posix) || !slices.IsSorted(windows) {
			t.Error("the declared list is not sorted; an entry generated from it would reorder between runs")
		}
		if len(posix) != len(windows) {
			t.Errorf("the two targets declare %d and %d names; they differ by the home variable alone",
				len(posix), len(windows))
		}

		// THE COUNT IS PINNED, and it is what makes dropping ANY single name a red
		// rather than a silent narrowing. Twenty-four names the credential chain
		// reads, twenty that tune how requests are made, five per-service endpoint
		// overrides and one home variable. A name removed from any of the four
		// groups moves this number; a name added moves it too, which is the point —
		// a dependency bump that starts reading a new name is a decision, not a
		// drift.
		const declaredNameCount = 24 + 20 + 5 + 1
		if len(posix) != declaredNameCount {
			t.Errorf("the declared list carries %d names, want %d; a name added or dropped is a decision to "+
				"record, and the group counts behind this number are in env.go", len(posix), declaredNameCount)
		}
		if len(credentialChainEnv) != 24 || len(behaviorTuningEnv) != 20 || len(perServiceEndpointEnv) != 5 {
			t.Errorf("the groups hold %d credential-chain, %d tuning and %d endpoint names, want 24, 20 and 5",
				len(credentialChainEnv), len(behaviorTuningEnv), len(perServiceEndpointEnv))
		}

		// THE HOME VARIABLE IS LOAD-BEARING AND IS NOT AN AWS NAME. Without it the
		// shared credentials and config files are unreachable, so no profile, no
		// single-sign-on session and no assumed role resolves, however many AWS
		// names are declared.
		if !slices.Contains(posix, "HOME") {
			t.Error("the POSIX list does not declare HOME")
		}
		if slices.Contains(posix, "USERPROFILE") {
			t.Error("the POSIX list declares USERPROFILE, which is the Windows home variable")
		}
		if !slices.Contains(windows, "USERPROFILE") {
			t.Error("the Windows list does not declare USERPROFILE, which stands in for HOME there")
		}
		if slices.Contains(windows, "HOME") {
			t.Error("the Windows list declares HOME rather than USERPROFILE")
		}

		// The four per-service endpoint overrides belong to modules the CREDENTIAL
		// CHAIN builds clients for, not to the logs API. They exist as no literal
		// in the configuration package — it composes the name at run time — so a
		// search for quoted names could not have produced them.
		for _, name := range []string{
			"AWS_ENDPOINT_URL_CLOUDWATCH_LOGS",
			"AWS_ENDPOINT_URL_STS",
			"AWS_ENDPOINT_URL_SSO",
			"AWS_ENDPOINT_URL_SSO_OIDC",
			"AWS_ENDPOINT_URL_SIGNIN",
		} {
			if !slices.Contains(posix, name) {
				t.Errorf("the declared list does not carry %s", name)
			}
		}
	})

	t.Run("ExcludesThePlatformNames", func(t *testing.T) {
		declared := DeclaredEnv(TargetPOSIX)
		for _, name := range []string{
			"SSL_CERT_FILE", "SSL_CERT_DIR",
			"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy",
		} {
			if slices.Contains(declared, name) {
				t.Errorf("%s is declared; the eight platform names are excluded with their cost stated, "+
					"and adding one is a configuration-entry edit rather than a code change", name)
			}
		}
		// PATH is excluded for the same reason and with the same stated limit: a
		// shared-config profile using a credential process with a bare command name
		// fails loudly at the chain, and an absolute path still works.
		if slices.Contains(declared, "PATH") {
			t.Error("PATH is declared; the credential-process limit is a stated one, not an oversight")
		}
	})
}
