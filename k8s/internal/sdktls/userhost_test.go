// SPDX-License-Identifier: Apache-2.0

//go:build go1.27

package sdktls_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"

	"github.com/fulminate-io/knowledge-contrib/k8s/internal/sdktls"
)

// apiServer is a TLS server on cfg answering GET /version as a Kubernetes API
// server does; it records the TLS state and Accept-Encoding header of each
// request.
type apiServer struct {
	*httptest.Server
	states   chan tls.ConnectionState
	encoding chan string
	caPath   string
}

func newAPIServer(t *testing.T, cfg *tls.Config) *apiServer {
	t.Helper()
	s := &apiServer{states: make(chan tls.ConnectionState, 8), encoding: make(chan string, 8)}
	s.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.states <- *r.TLS
		s.encoding <- r.Header.Get("Accept-Encoding")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"major":"1","minor":"30","gitVersion":"v1.30.0"}`)
	}))
	s.TLS = cfg
	s.StartTLS()
	t.Cleanup(s.Close)
	s.caPath = filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(s.caPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	return s
}

// selfSigned returns a self-signed P-384 certificate for usage, valid for the
// DNS names given, and its certificate and key in PEM.
func selfSigned(t *testing.T, usage x509.ExtKeyUsage, names ...string) (tls.Certificate, *x509.Certificate, []byte, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "sdktls test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		DNSNames: names, ExtKeyUsage: []x509.ExtKeyUsage{usage},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, cert,
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
}

func TestUserHostKubeCarriesTheKubeconfigToAUserNamedCluster(t *testing.T) {
	t.Run("an exec plugin's client certificate is presented", func(t *testing.T) {
		_, clientCert, clientPEM, clientKeyPEM := selfSigned(t, x509.ExtKeyUsageClientAuth)
		pool := x509.NewCertPool()
		pool.AddCert(clientCert)
		server := newAPIServer(t, &tls.Config{ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool})
		status, err := json.Marshal(map[string]string{"clientCertificateData": string(clientPEM), "clientKeyData": string(clientKeyPEM)})
		if err != nil {
			t.Fatal(err)
		}
		plugin := filepath.Join(t.TempDir(), "plugin.sh")
		body := "#!/bin/sh\nprintf '%s' '{\"apiVersion\":\"client.authentication.k8s.io/v1\",\"kind\":\"ExecCredential\",\"status\":" + string(status) + "}'\n"
		if err := os.WriteFile(plugin, []byte(body), 0o700); err != nil { //nolint:gosec // G306: client-go runs this exec plugin, so its owner must be able to execute it
			t.Fatal(err)
		}
		rc := &rest.Config{
			Host:   server.URL,
			CAFile: server.caPath,
			ExecProvider: &clientcmdapi.ExecConfig{
				Command: plugin, APIVersion: "client.authentication.k8s.io/v1",
				InteractiveMode: clientcmdapi.NeverExecInteractiveMode,
			},
		}
		cs, err := kubernetes.NewForConfig(sdktls.UserHostKube(rc))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := cs.Discovery().ServerVersion(); err != nil {
			t.Fatal(err)
		}
		if st := <-server.states; len(st.PeerCertificates) == 0 || !st.PeerCertificates[0].Equal(clientCert) {
			t.Fatal("the server saw no client certificate, or another one")
		}
	})
	t.Run("the kubeconfig's tls-server-name is sent and the certificate is verified against it", func(t *testing.T) {
		serverCert, _, _, _ := selfSigned(t, x509.ExtKeyUsageServerAuth, "kubernetes.internal")
		names := make(chan string, 8)
		server := newAPIServer(t, &tls.Config{Certificates: []tls.Certificate{serverCert},
			GetConfigForClient: func(chi *tls.ClientHelloInfo) (*tls.Config, error) {
				names <- chi.ServerName
				return nil, nil
			}})
		rc := &rest.Config{Host: server.URL, CAFile: server.caPath, ServerName: "kubernetes.internal"}
		cs, err := kubernetes.NewForConfig(sdktls.UserHostKube(rc))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := cs.Discovery().ServerVersion(); err != nil {
			t.Fatal(err)
		}
		if got := <-names; got != "kubernetes.internal" {
			t.Fatalf("ClientHello server name %q, want the kubeconfig's tls-server-name kubernetes.internal", got)
		}
	})
	t.Run("the kubeconfig's disable-compression is kept", func(t *testing.T) {
		server := newAPIServer(t, &tls.Config{})
		rc := &rest.Config{Host: server.URL, DisableCompression: true, CAFile: server.caPath}
		cs, err := kubernetes.NewForConfig(sdktls.UserHostKube(rc))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := cs.Discovery().ServerVersion(); err != nil {
			t.Fatal(err)
		}
		if got := <-server.encoding; got != "" {
			t.Fatalf("Accept-Encoding %q; want none, as client-go sends under disable-compression", got)
		}
	})
}
