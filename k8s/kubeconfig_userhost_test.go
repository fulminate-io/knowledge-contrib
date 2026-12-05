// SPDX-License-Identifier: Apache-2.0

package main

import (
	"crypto/tls"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"k8s.io/client-go/kubernetes"
)

// userClusterKubeconfig serves the Kubernetes version endpoint over TLS 1.3
// with X25519 as its only group, writes a kubeconfig naming it as context
// "ctx" with a static token, and returns the kubeconfig's path and the groups
// of each ClientHello the server read.
func userClusterKubeconfig(t *testing.T) (string, func() [][]tls.CurveID) {
	t.Helper()
	var mu sync.Mutex
	var hellos [][]tls.CurveID
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"major":"1","minor":"30","gitVersion":"v1.30.0"}`)
	}))
	srv.TLS = &tls.Config{
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{tls.X25519},
		GetConfigForClient: func(chi *tls.ClientHelloInfo) (*tls.Config, error) {
			mu.Lock()
			hellos = append(hellos, slices.Clone(chi.SupportedCurves))
			mu.Unlock()
			return nil, nil
		},
	}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	caPath := filepath.Join(dir, "ca.crt")
	if err := os.WriteFile(caPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	kubeconfig := "apiVersion: v1\nkind: Config\nclusters:\n- name: c\n  cluster:\n    server: " + srv.URL +
		"\n    certificate-authority: " + caPath +
		"\nusers:\n- name: u\n  user:\n    token: t\ncontexts:\n- name: ctx\n  context:\n    cluster: c\n    user: u\ncurrent-context: ctx\n"
	path := filepath.Join(dir, "config")
	if err := os.WriteFile(path, []byte(kubeconfig), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, func() [][]tls.CurveID {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(hellos)
	}
}

// requireUserHostHellos fails unless the first ClientHello offered no X25519
// and a later one did: the user-host dialer's two attempts.
func requireUserHostHellos(t *testing.T, hellos func() [][]tls.CurveID) {
	t.Helper()
	got := hellos()
	if len(got) < 2 || slices.Contains(got[0], tls.X25519) || !slices.Contains(got[1], tls.X25519) {
		t.Fatalf("ClientHello groups %v; want the approved groups first, then a second hello adding X25519", got)
	}
}

func TestKubeconfigCredentialReachesAUserNamedClusterThroughTheUserHostDialer(t *testing.T) {
	path, hellos := userClusterKubeconfig(t)
	cred, err := resolveCredential("", credentialSources{lookupEnv: fakeEnv(map[string]string{"KUBECONFIG": path})})
	if err != nil {
		t.Fatal(err)
	}
	cs, err := kubernetes.NewForConfig(cred.Config)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cs.Discovery().ServerVersion(); err != nil {
		t.Fatal(err)
	}
	requireUserHostHellos(t, hellos)
}
