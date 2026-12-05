// SPDX-License-Identifier: Apache-2.0

//go:build go1.27

package tlsprofile

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
)

// HostDialer returns a function for t.DialTLSContext that makes one TLS
// connection to addr on ForHost(host): the TCP connection through t's
// DialContext and the handshake bounded by t's TLSHandshakeTimeout, as net/http
// does when DialTLSContext is unset. The configuration is forAttempt's, from
// ForHost(host) and base. It never makes a second attempt.
func HostDialer(t *http.Transport, base *tls.Config) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("tlsprofile: dial %s: %w", addr, err)
		}
		conn, _, err := dial(ctx, t, network, addr, forAttempt(ForHost(host), base, host))
		if err != nil {
			return nil, err
		}
		return conn, nil
	}
}

// UserHostDialer returns a function for t.DialTLSContext, dialing as
// HostDialer does, for a host a user names. It makes up to two attempts, each
// a fresh TCP connection and handshake: External(), then the same with
// userHostFallbackGroups. The second is made only when the first failed in a
// way a different group list can change (see unchangeable); a connection it
// completes is logged as a warning naming the host, group and suite. When the
// second fails that way too, the error says what the host lacked and wraps
// the handshake error.
func UserHostDialer(t *http.Transport, base *tls.Config) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("tlsprofile: dial %s: %w", addr, err)
		}
		conn, inHandshake, err := dial(ctx, t, network, addr, forAttempt(External(), base, host))
		if err == nil {
			return conn, nil
		}
		if unchangeable(ctx, inHandshake, err) {
			return nil, err
		}
		conn, inHandshake, err = dial(ctx, t, network, addr, forAttempt(profile(userHostFallbackGroups), base, host))
		if err != nil {
			if unchangeable(ctx, inHandshake, err) {
				return nil, err
			}
			if strings.Contains(err.Error(), "protocol version") {
				return nil, fmt.Errorf("tlsprofile: %s offers no TLS 1.3; TLS 1.2 is not allowed: %w", host, err)
			}
			return nil, fmt.Errorf("tlsprofile: %s completed no TLS 1.3 handshake with TLS_AES_256_GCM_SHA384: "+
				"it has no AES-256 suite at TLS 1.3 or none of the offered groups: %w", host, err)
		}
		cs := conn.ConnectionState()
		slog.Warn("tls: user-named host is outside the approved profile",
			"host", host, "group", cs.CurveID.String(), "suite", tls.CipherSuiteName(cs.CipherSuite))
		return conn, nil
	}
}

// unchangeable reports whether a failed attempt ended in a way no group list
// changes: no TCP connection was made, ctx ended, the handshake ran past its
// deadline, or the peer's certificate was refused.
func unchangeable(ctx context.Context, inHandshake bool, err error) bool {
	var certErr *tls.CertificateVerificationError
	return !inHandshake || ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || errors.As(err, &certErr)
}

// forAttempt returns the configuration of one attempt to host: prof itself
// when base is nil, and otherwise a clone of base, with its certificate
// settings and server name, carrying prof's version floor, groups,
// session-ticket setting and VerifyConnection in place of base's and no
// MaxVersion. ServerName is base's when base names one and host otherwise;
// NextProtos is h2 and http/1.1.
func forAttempt(prof, base *tls.Config, host string) *tls.Config {
	cfg := prof
	if base != nil {
		cfg = base.Clone()
		cfg.MinVersion, cfg.MaxVersion = prof.MinVersion, 0
		cfg.CurvePreferences = prof.CurvePreferences
		cfg.SessionTicketsDisabled = prof.SessionTicketsDisabled
		cfg.VerifyConnection = prof.VerifyConnection
	}
	if cfg.ServerName == "" {
		cfg.ServerName = host
	}
	cfg.NextProtos = []string{"h2", "http/1.1"}
	return cfg
}

// dial makes one TCP connection to addr through t.DialContext, or a zero
// net.Dialer when t has none, and one TLS handshake on it with cfg, bounded by
// t.TLSHandshakeTimeout when that is set. inHandshake reports that the TCP
// connection was made and the handshake failed; the connection is then closed.
func dial(ctx context.Context, t *http.Transport, network, addr string, cfg *tls.Config) (conn *tls.Conn, inHandshake bool, err error) {
	var raw net.Conn
	if t.DialContext != nil {
		raw, err = t.DialContext(ctx, network, addr)
	} else {
		var d net.Dialer
		raw, err = d.DialContext(ctx, network, addr)
	}
	if err != nil {
		return nil, false, err
	}
	hctx := ctx
	if t.TLSHandshakeTimeout > 0 {
		var cancel context.CancelFunc
		hctx, cancel = context.WithTimeout(ctx, t.TLSHandshakeTimeout)
		defer cancel()
	}
	conn = tls.Client(raw, cfg)
	if err := conn.HandshakeContext(hctx); err != nil {
		_ = raw.Close()
		return nil, true, err
	}
	return conn, false, nil
}
