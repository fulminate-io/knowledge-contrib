// SPDX-License-Identifier: Apache-2.0

package k8slogs

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"k8s.io/client-go/rest"
)

// empty_sensitive_test.go — THE SERVICE-HOST VARIABLE TELLS PRESENT-AND-EMPTY
// APART FROM ABSENT, measured through this collector's own resolution.
//
// This collector's resolver branches on the PRESENCE of the service-host
// variable, so present-and-empty takes the in-pod arm and produces a different
// refusal from absent — the same arm a real value takes.

// resolveOutcome drives Resolver.Config with a kubeconfig that cannot resolve
// and an in-cluster loader that always fails, so the only thing that can move
// the result is the routing branch under test.
func resolveOutcome(t *testing.T) string {
	t.Helper()
	broken := func() (*rest.Config, error) {
		return nil, fmt.Errorf("open /var/run/secrets: no such file or directory")
	}
	_, err := Resolver{InCluster: broken}.Config("")
	if err == nil {
		t.Fatal("resolution succeeded with both sources failing; this driver cannot observe the branch")
	}
	return err.Error()
}

// TestTheServiceHostNameTellsEmptyApartFromAbsent drives all three states
// rather than two: present-and-empty
// must be byte-identical to a REAL VALUE and DIFFERENT from absent. Two states
// would leave "empty behaves oddly" indistinguishable from "empty is its own
// third thing".
func TestTheServiceHostNameTellsEmptyApartFromAbsent(t *testing.T) {
	// Every arm shares this: a kubeconfig path that does not exist, so the
	// kubeconfig source fails and the branch below is the only live variable.
	missing := filepath.Join(t.TempDir(), "does-not-exist")

	t.Setenv("KUBECONFIG", missing)
	os.Unsetenv(EnvKubernetesServiceHost)
	absent := resolveOutcome(t)

	t.Setenv("KUBECONFIG", missing)
	t.Setenv(EnvKubernetesServiceHost, "")
	empty := resolveOutcome(t)

	t.Setenv("KUBECONFIG", missing)
	t.Setenv(EnvKubernetesServiceHost, "10.96.0.1")
	real := resolveOutcome(t)

	if empty == absent {
		t.Errorf("%s present-and-empty produced the same refusal as absent; the branch is not a presence branch\nboth: %s",
			EnvKubernetesServiceHost, empty)
	}
	if empty != real {
		t.Errorf(`%s present-and-empty is not byte-identical to a real value, so the branch is not a presence branch
empty: %s
real:  %s`, EnvKubernetesServiceHost, empty, real)
	}
	// The two arms named, so a refusal that stopped naming the mount would red
	// here rather than pass on inequality alone.
	if !contains(absent, "no credentials") {
		t.Errorf("the absent arm is not the combined refusal: %s", absent)
	}
	if !contains(empty, "service account") {
		t.Errorf("the present-and-empty arm is not the in-cluster refusal: %s", empty)
	}
}

func contains(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
