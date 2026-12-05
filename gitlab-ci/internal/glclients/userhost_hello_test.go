// SPDX-License-Identifier: Apache-2.0

package glclients

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/tlsprofile"
)

// x25519Host serves TLS 1.3 on loopback with X25519 as its only group, under a
// self-signed certificate no client trusts. It returns the host's URL and the
// ClientHellos it has read, each as whether it offered X25519. A client on the
// approved profile offers no X25519, so its handshake fails before any
// certificate is sent; tlsprofile.UserHostDialer then retries with X25519.
func x25519Host(t *testing.T) (string, func() []bool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "x25519 host"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var hellos []bool
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{tls.X25519},
		Certificates:     []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
		GetConfigForClient: func(chi *tls.ClientHelloInfo) (*tls.Config, error) {
			mu.Lock()
			hellos = append(hellos, slices.Contains(chi.SupportedCurves, tls.X25519))
			mu.Unlock()
			return nil, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				_ = c.SetDeadline(time.Now().Add(5 * time.Second))
				_ = c.(*tls.Conn).Handshake()
			}()
		}
	}()
	return "https://" + ln.Addr().String(), func() []bool {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(hellos)
	}
}

// applyProfile runs tlsprofile.Apply for the test and restores
// http.DefaultTransport's TLS fields after it.
func applyProfile(t *testing.T) {
	t.Helper()
	dt, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		t.Fatalf("http.DefaultTransport is %T, not *http.Transport", http.DefaultTransport)
	}
	prevConfig, prevDial := dt.TLSClientConfig, dt.DialTLSContext
	t.Cleanup(func() { dt.TLSClientConfig, dt.DialTLSContext = prevConfig, prevDial })
	if err := tlsprofile.Apply(); err != nil {
		t.Fatal(err)
	}
}

// requireUserHostFallback fails unless the first ClientHello hellos read was
// on the approved profile and a later one offered X25519.
func requireUserHostFallback(t *testing.T, hellos func() []bool) {
	t.Helper()
	got := hellos()
	if len(got) < 2 || got[0] || !slices.Contains(got[1:], true) {
		t.Fatalf("ClientHellos offering X25519: %v; want a first one on the approved profile, then the user-host fallback offering X25519", got)
	}
}

func TestASelfHostedGitLabDialsThroughTheUserHostFallback(t *testing.T) {
	applyProfile(t)
	url, hellos := x25519Host(t)
	client, err := newClient("t", url+"/api/v4/")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, _, err := client.Version.GetVersion(gl.WithContext(ctx)); err == nil {
		t.Fatal("the call succeeded against a host whose certificate no client trusts")
	}
	requireUserHostFallback(t, hellos)
}
