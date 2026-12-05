// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// minimal_kubeconfig_test.go — A KUBECONFIG THAT RESOLVES, so the program test
// reaches a built client through this collector's own credential resolution.
//
// IT NEEDS NO CLUSTER AND MAKES NO CALL. Building a rest.Config from a kubeconfig
// is a local operation; nothing dials the host, which is why the server below is
// a `.invalid` name that cannot resolve in DNS.

// minimalKubeconfigServer is the host the fixture names. `.invalid` is reserved
// by RFC 2606 and never resolves, so a test that started dialing would fail
// loudly rather than reach a real cluster.
const minimalKubeconfigServer = "https://kubeconfig.example.invalid:6443"

// minimalKubeconfigContext is the context name the fixture selects.
const minimalKubeconfigContext = "fixture-context"

// minimalKubeconfig is one cluster, one context and one empty user — the
// smallest document `clientcmd.LoadFromFile` accepts that
// `NewDefaultClientConfig` will build a client from.
const minimalKubeconfig = `apiVersion: v1
kind: Config
clusters:
  - name: fixture-cluster
    cluster:
      server: ` + minimalKubeconfigServer + `
      insecure-skip-tls-verify: true
contexts:
  - name: ` + minimalKubeconfigContext + `
    context:
      cluster: fixture-cluster
      user: fixture-user
users:
  - name: fixture-user
    user: {}
current-context: ` + minimalKubeconfigContext + `
`

// writeMinimalKubeconfigUnderHome writes the fixture at home/.kube/config, the
// path this collector derives from HOME, and returns that path so a caller can
// also name it through KUBECONFIG.
func writeMinimalKubeconfigUnderHome(t *testing.T, home string) string {
	t.Helper()
	dir := filepath.Join(home, ".kube")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("creating %s: %v", dir, err)
	}
	path := filepath.Join(dir, "config")
	if err := os.WriteFile(path, []byte(minimalKubeconfig), 0o600); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
	return path
}
