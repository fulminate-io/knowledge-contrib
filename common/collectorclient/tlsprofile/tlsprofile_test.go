// SPDX-License-Identifier: Apache-2.0

//go:build go1.27

package tlsprofile_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"testing"
	"time"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/tlsprofile"
)

// testCert returns a self-signed P-384 certificate for names and 127.0.0.1,
// and a pool trusting it.
func testCert(t testing.TB, names ...string) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "tlsprofile test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames:              names,
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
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
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, pool
}

// side is one end's result of a handshake.
type side struct {
	state tls.ConnectionState
	err   error
}

// handshake runs one TLS handshake over loopback between server and client
// and returns what each end saw.
func handshake(t testing.TB, server, client *tls.Config) (cli, srv side) {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", server)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	done := make(chan side, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			done <- side{err: err}
			return
		}
		defer c.Close()
		tc := c.(*tls.Conn)
		_ = tc.SetDeadline(time.Now().Add(10 * time.Second))
		err = tc.Handshake()
		done <- side{state: tc.ConnectionState(), err: err}
	}()
	d := &net.Dialer{Timeout: 10 * time.Second}
	c, err := tls.DialWithDialer(d, "tcp", ln.Addr().String(), client)
	if err == nil {
		cli.state = c.ConnectionState()
		c.Close()
	}
	cli.err = err
	return cli, <-done
}

// clientOf returns client with ServerName localhost and RootCAs pool.
func clientOf(client *tls.Config, pool *x509.CertPool) *tls.Config {
	client.ServerName = "localhost"
	client.RootCAs = pool
	return client
}

// serverOf returns server carrying cert.
func serverOf(server *tls.Config, cert tls.Certificate) *tls.Config {
	server.Certificates = []tls.Certificate{cert}
	return server
}

func requireNegotiated(t *testing.T, end string, s side, group tls.CurveID) {
	t.Helper()
	if s.err != nil {
		t.Fatalf("%s: handshake failed: %v", end, s.err)
	}
	st := s.state
	if st.Version != tls.VersionTLS13 || st.CurveID != group || st.CipherSuite != tls.TLS_AES_256_GCM_SHA384 {
		t.Fatalf("%s negotiated %s %s %s, want TLS 1.3 %s TLS_AES_256_GCM_SHA384",
			end, tls.VersionName(st.Version), st.CurveID, tls.CipherSuiteName(st.CipherSuite), group)
	}
}

func TestProfilePairsNegotiateOnlyTheApprovedProfile(t *testing.T) {
	cert, pool := testCert(t, "localhost")

	accepted := []struct {
		name           string
		server, client *tls.Config
		group          tls.CurveID
	}{
		{"internal server, internal client", tlsprofile.Internal(), tlsprofile.Internal(), tls.SecP384r1MLKEM1024},
		{"internal server, external client", tlsprofile.Internal(), tlsprofile.External(), tls.SecP384r1MLKEM1024},
		{"external server, client P-384 only", tlsprofile.External(), &tls.Config{CurvePreferences: []tls.CurveID{tls.CurveP384}}, tls.CurveP384},
		{"external server, client ML-KEM-1024 only", tlsprofile.External(), &tls.Config{CurvePreferences: []tls.CurveID{tls.MLKEM1024}}, tls.MLKEM1024},
	}
	for _, row := range accepted {
		t.Run(row.name, func(t *testing.T) {
			cli, srv := handshake(t, serverOf(row.server, cert), clientOf(row.client, pool))
			requireNegotiated(t, "client", cli, row.group)
			requireNegotiated(t, "server", srv, row.group)
		})
	}

	refused := []struct {
		name   string
		client *tls.Config
	}{
		{"client X25519MLKEM768 only", &tls.Config{CurvePreferences: []tls.CurveID{tls.X25519MLKEM768}}},
		{"client X25519 only", &tls.Config{CurvePreferences: []tls.CurveID{tls.X25519}}},
		{"client P-384 only", &tls.Config{CurvePreferences: []tls.CurveID{tls.CurveP384}}},
		{"client at most TLS 1.2", &tls.Config{MaxVersion: tls.VersionTLS12}}, //nolint:gosec // G402: this client offers TLS 1.2 at most
	}
	for _, row := range refused {
		t.Run("internal server refuses "+row.name, func(t *testing.T) {
			cli, srv := handshake(t, serverOf(tlsprofile.Internal(), cert), clientOf(row.client, pool))
			if cli.err == nil || srv.err == nil {
				t.Fatalf("handshake completed: client err %v (negotiated %s %s %s), server err %v",
					cli.err, tls.VersionName(cli.state.Version), cli.state.CurveID,
					tls.CipherSuiteName(cli.state.CipherSuite), srv.err)
			}
		})
	}
}
