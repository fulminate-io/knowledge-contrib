// SPDX-License-Identifier: Apache-2.0

//go:build go1.27

// Package tlsprofile builds the TLS configurations this binary uses. Every
// configuration it returns is TLS 1.3 only, negotiates TLS_AES_256_GCM_SHA384
// only, and offers a fixed list of key-exchange groups; a VerifyConnection
// check fails any handshake that negotiated something else. Every one has
// session tickets turned off: as a server it issues no ticket and resumes no
// session, and as a client it offers and stores none.
//
// Importing the package also sets crypto/tls's TLS 1.3 cipher-suite lists to
// TLS_AES_256_GCM_SHA384 alone for the whole process, which is the only way to
// choose a TLS 1.3 suite in crypto/tls: Config.CipherSuites covers TLS 1.0 to
// 1.2 only.
package tlsprofile

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"slices"
	"strings"
	_ "unsafe" // for go:linkname
)

//go:linkname defaultCipherSuitesTLS13 crypto/tls.defaultCipherSuitesTLS13
var defaultCipherSuitesTLS13 []uint16

//go:linkname defaultCipherSuitesTLS13NoAES crypto/tls.defaultCipherSuitesTLS13NoAES
var defaultCipherSuitesTLS13NoAES []uint16

// init sets the two TLS 1.3 suite lists crypto/tls offers from as a client and
// picks from as a server to TLS_AES_256_GCM_SHA384 alone.
func init() {
	defaultCipherSuitesTLS13 = []uint16{tls.TLS_AES_256_GCM_SHA384}
	defaultCipherSuitesTLS13NoAES = []uint16{tls.TLS_AES_256_GCM_SHA384}
}

var (
	// internalGroups is the one group used where both ends are ours.
	internalGroups = []tls.CurveID{tls.SecP384r1MLKEM1024}

	// externalGroups is the list offered to an end that is not ours.
	externalGroups = []tls.CurveID{tls.MLKEM1024, tls.SecP384r1MLKEM1024, tls.CurveP384}

	// x25519Hosts are the hosts ForHost also offers X25519 to, matched exactly
	// after lowercasing.
	x25519Hosts = []string{"api.github.com", "github.com", "codeload.github.com", "bitbucket.org"}

	// userHostFallbackGroups is the list of UserHostDialer's second attempt:
	// externalGroups with CurveP521, X25519 and CurveP256 added.
	userHostFallbackGroups = []tls.CurveID{
		tls.MLKEM1024, tls.SecP384r1MLKEM1024, tls.CurveP384,
		tls.CurveP521, tls.X25519, tls.CurveP256,
	}
)

// profile returns a TLS 1.3 configuration offering groups, with session
// tickets turned off, whose VerifyConnection fails a handshake that negotiated
// anything Check refuses for groups.
func profile(groups []tls.CurveID) *tls.Config {
	allowed := slices.Clone(groups)
	return &tls.Config{
		MinVersion:             tls.VersionTLS13,
		CurvePreferences:       slices.Clone(groups),
		SessionTicketsDisabled: true,
		VerifyConnection:       func(cs tls.ConnectionState) error { return Check(cs, allowed) },
	}
}

// Internal returns the configuration for a connection whose both ends are
// ours: SecP384r1MLKEM1024 only. It sets no ServerName, RootCAs or
// certificate.
func Internal() *tls.Config { return profile(internalGroups) }

// External returns the configuration for a connection to an end that is not
// ours: MLKEM1024, SecP384r1MLKEM1024 and CurveP384. It sets no ServerName,
// RootCAs or certificate.
func External() *tls.Config { return profile(externalGroups) }

// ForHost returns External() with X25519 added to the offered and accepted
// groups when host is one of x25519Hosts, and External() for every other host.
func ForHost(host string) *tls.Config {
	if slices.Contains(x25519Hosts, strings.ToLower(host)) {
		return profile(append(slices.Clone(externalGroups), tls.X25519))
	}
	return External()
}

// Server returns Internal() carrying the key pair read from certFile and
// keyFile, or the load error naming both paths.
func Server(certFile, keyFile string) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("tlsprofile: load key pair %s and %s: %w", certFile, keyFile, err)
	}
	cfg := Internal()
	cfg.Certificates = []tls.Certificate{cert}
	return cfg, nil
}

// Check returns nil when cs is TLS 1.3 with TLS_AES_256_GCM_SHA384 over one of
// allowed, and otherwise an error naming the version, group and suite cs
// negotiated.
func Check(cs tls.ConnectionState, allowed []tls.CurveID) error {
	if cs.Version == tls.VersionTLS13 && cs.CipherSuite == tls.TLS_AES_256_GCM_SHA384 && slices.Contains(allowed, cs.CurveID) {
		return nil
	}
	return fmt.Errorf("tlsprofile: negotiated %s %s %s, outside the approved profile",
		tls.VersionName(cs.Version), cs.CurveID, tls.CipherSuiteName(cs.CipherSuite))
}

// Apply puts the profile on http.DefaultTransport: TLSClientConfig becomes
// External(), which proxied requests use, and DialTLSContext becomes
// HostDialer(http.DefaultTransport, nil), which every other HTTPS request uses.
// It returns an error when http.DefaultTransport is not an *http.Transport.
func Apply() error {
	t, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return fmt.Errorf("tlsprofile: http.DefaultTransport is %T, not *http.Transport", http.DefaultTransport)
	}
	t.TLSClientConfig = External()
	t.DialTLSContext = HostDialer(t, nil)
	return nil
}
