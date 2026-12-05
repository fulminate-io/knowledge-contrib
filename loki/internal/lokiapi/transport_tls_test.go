// SPDX-License-Identifier: Apache-2.0

package lokiapi

import (
	"crypto/tls"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/tlsprofile"
)

// tlsServer starts an HTTPS test server on cfg and returns it with the path of
// a PEM file holding its certificate.
func tlsServer(t *testing.T, cfg *tls.Config) (*httptest.Server, string) {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	srv.TLS = cfg
	srv.StartTLS()
	t.Cleanup(srv.Close)
	caPath := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	return srv, caPath
}

func TestLokiTransportFallsBackForAUserNamedHost(t *testing.T) {
	var helloMu sync.Mutex
	var hellos [][]tls.CurveID
	x25519, caX := tlsServer(t, &tls.Config{MinVersion: tls.VersionTLS13, CurvePreferences: []tls.CurveID{tls.X25519},
		GetConfigForClient: func(chi *tls.ClientHelloInfo) (*tls.Config, error) {
			helloMu.Lock()
			hellos = append(hellos, slices.Clone(chi.SupportedCurves))
			helloMu.Unlock()
			return nil, nil
		}})
	tls12, ca12 := tlsServer(t, &tls.Config{MaxVersion: tls.VersionTLS12}) //nolint:gosec // G402: this server accepts TLS 1.2 at most
	transport := func(caPath string) *http.Transport {
		tr, err := buildTransport(mustSettings(t, map[string]string{EnvCACertPath: caPath}))
		if err != nil {
			t.Fatal(err)
		}
		return tr
	}

	t.Run("a TLS 1.3 host with X25519 only is reached on the second attempt", func(t *testing.T) {
		resp, err := (&http.Client{Transport: transport(caX)}).Get(x25519.URL)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		st := resp.TLS
		if st.Version != tls.VersionTLS13 || st.CurveID != tls.X25519 || st.CipherSuite != tls.TLS_AES_256_GCM_SHA384 {
			t.Fatalf("negotiated %s %s %s, want TLS 1.3 X25519 TLS_AES_256_GCM_SHA384",
				tls.VersionName(st.Version), st.CurveID, tls.CipherSuiteName(st.CipherSuite))
		}
		helloMu.Lock()
		defer helloMu.Unlock()
		if len(hellos) != 2 || slices.ContainsFunc(hellos[0], userHostFallbackOnly) || !slices.Contains(hellos[1], tls.X25519) {
			t.Fatalf("ClientHello groups %v; want the approved groups first, then a second hello adding X25519", hellos)
		}
	})
	t.Run("a TLS 1.2 host is refused, naming why", func(t *testing.T) {
		resp, err := (&http.Client{Transport: transport(ca12)}).Get(tls12.URL)
		if err == nil {
			resp.Body.Close()
			t.Fatalf("reached a TLS 1.2 host on %s", tls.VersionName(resp.TLS.Version))
		}
		if !strings.Contains(err.Error(), "offers no TLS 1.3; TLS 1.2 is not allowed") {
			t.Fatalf("error %q does not say the host offers no TLS 1.3", err)
		}
	})
	t.Run("the same host reached as a host we name is refused", func(t *testing.T) {
		base := transport(caX).TLSClientConfig
		tr := &http.Transport{ForceAttemptHTTP2: true}
		tr.DialTLSContext = tlsprofile.HostDialer(tr, base)
		resp, err := (&http.Client{Transport: tr}).Get(x25519.URL)
		if err == nil {
			resp.Body.Close()
			t.Fatalf("reached an X25519-only host we name on %s", resp.TLS.CurveID)
		}
	})
}

// userHostFallbackOnly reports whether c is a group only UserHostDialer's
// second attempt offers.
func userHostFallbackOnly(c tls.CurveID) bool {
	return c == tls.X25519 || c == tls.CurveP256 || c == tls.CurveP521
}
