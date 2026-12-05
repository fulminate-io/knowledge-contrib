// SPDX-License-Identifier: Apache-2.0

//go:build go1.27

package tlsprofile

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

// loopbackHandshake runs one TLS handshake between client and server over a
// loopback TCP connection and returns each end's error.
func loopbackHandshake(t *testing.T, client, server *tls.Config) (clientErr, serverErr error) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	done := make(chan error, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			done <- err
			return
		}
		defer func() { _ = c.Close() }()
		s := tls.Server(c, server)
		_ = s.SetDeadline(time.Now().Add(10 * time.Second))
		done <- s.Handshake()
	}()
	raw, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	c := tls.Client(raw, client)
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	clientErr = c.Handshake()
	_ = raw.Close()
	return clientErr, <-done
}

func TestCheckFailsAHandshakeTheSuiteOverwriteNoLongerLimits(t *testing.T) {
	prev, prevNoAES := defaultCipherSuitesTLS13, defaultCipherSuitesTLS13NoAES
	t.Cleanup(func() { defaultCipherSuitesTLS13, defaultCipherSuitesTLS13NoAES = prev, prevNoAES })
	defaultCipherSuitesTLS13 = []uint16{tls.TLS_AES_128_GCM_SHA256, tls.TLS_AES_256_GCM_SHA384, tls.TLS_CHACHA20_POLY1305_SHA256}
	defaultCipherSuitesTLS13NoAES = []uint16{tls.TLS_CHACHA20_POLY1305_SHA256, tls.TLS_AES_128_GCM_SHA256, tls.TLS_AES_256_GCM_SHA384}

	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "guard"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		DNSNames: []string{"guard.test"},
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
	cert := tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
	// plain is a peer with no VerifyConnection, on the internal group.
	plain := func() *tls.Config {
		return &tls.Config{MinVersion: tls.VersionTLS13, CurvePreferences: []tls.CurveID{tls.SecP384r1MLKEM1024}}
	}
	rows := []struct {
		name           string
		client, server *tls.Config
		end            func(clientErr, serverErr error) error
	}{
		{"a client on the profile refuses", Internal(), plain(), func(c, _ error) error { return c }},
		{"a server on the profile refuses", plain(), Internal(), func(_, s error) error { return s }},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			row.client.ServerName, row.client.RootCAs = "guard.test", pool
			row.server.Certificates = []tls.Certificate{cert}
			err := row.end(loopbackHandshake(t, row.client, row.server))
			if err == nil || !strings.Contains(err.Error(), "TLS_AES_128_GCM_SHA256") {
				t.Fatalf("handshake error %v; want the profile's check refusing TLS_AES_128_GCM_SHA256", err)
			}
		})
	}
}
