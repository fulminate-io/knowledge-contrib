// SPDX-License-Identifier: Apache-2.0

//go:build go1.27

package tlsprofile_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/tlsprofile"
)

func TestUserHostDialerOffersTheApprovedGroupsFirst(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "user host"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	var mu sync.Mutex
	var hellos [][]tls.CurveID
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{tls.X25519},
		Certificates:     []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
		GetConfigForClient: func(chi *tls.ClientHelloInfo) (*tls.Config, error) {
			mu.Lock()
			hellos = append(hellos, slices.Clone(chi.SupportedCurves))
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
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := tlsprofile.UserHostDialer(&http.Transport{}, &tls.Config{RootCAs: pool})(ctx, "tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()

	if got := conn.(*tls.Conn).ConnectionState().CurveID; got != tls.X25519 {
		t.Errorf("negotiated %s, want X25519", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(hellos) != 2 {
		t.Fatalf("saw %d ClientHellos %v, want 2", len(hellos), hellos)
	}
	for _, c := range []tls.CurveID{tls.X25519, tls.CurveP256, tls.CurveP521} {
		if slices.Contains(hellos[0], c) {
			t.Errorf("the first ClientHello offers %s: %v", c, hellos[0])
		}
		if !slices.Contains(hellos[1], c) {
			t.Errorf("the second ClientHello does not add %s: %v", c, hellos[1])
		}
	}
	if line := logs.String(); !strings.Contains(line, "user-named host is outside the approved profile") || !strings.Contains(line, "group=X25519") {
		t.Errorf("logged %q, want the fallback warning naming group X25519", line)
	}
}
