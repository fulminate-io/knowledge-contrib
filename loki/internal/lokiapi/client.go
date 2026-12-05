// SPDX-License-Identifier: Apache-2.0

package lokiapi

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/tlsprofile"
)

// client.go — the HTTP client, built from the parsed environment, and the one
// request function every call goes through.
//
// NEVER http.DefaultClient: it has no timeout and a Loki that accepts a
// connection and never answers would hang the collect forever. One client is
// built per collect and shared by every page, which is what keeps the
// connection pool useful across a multi-page walk.
//
// EVERY REQUEST TAKES THE CALLER'S CONTEXT. The context arrives as the tool
// handler's, is threaded through the paging loop, and reaches every request, so
// a cancelled collect stops at the next page boundary rather than running to
// completion into a caller that has gone away.

// requestTimeout bounds ONE request, not the collect. A collect's own bound is
// its caller's context: this collector imposes no ceiling of its own on how
// long a walk may take or how much it may return.
const requestTimeout = 30 * time.Second

// Transport-level timeouts. They are set explicitly rather than left at the
// package defaults so a hung TLS handshake or a server that accepts and never
// responds fails at a named boundary.
const (
	dialTimeout           = 10 * time.Second
	tlsHandshakeTimeout   = 10 * time.Second
	responseHeaderTimeout = 30 * time.Second
	idleConnTimeout       = 90 * time.Second
	expectContinueTimeout = 1 * time.Second
)

// Client speaks Loki's HTTP API at one address with one set of credentials.
type Client struct {
	address  string
	settings Settings
	bearer   string
	http     *http.Client
}

// NewClient parses and validates the address, resolves the credentials and
// builds the transport.
//
// THE ADDRESS IS VALIDATED HERE, BEFORE ANY REQUEST IS BUILT. It arrives as a
// parameter from an operator, a scheduler or an agent, and the params decoding
// enforces only that it is a string — so whatever the string says reaches this
// function. A relative reference, a
// file:// scheme or a URL with no host would otherwise become a request against
// something nobody meant.
func NewClient(address string, s Settings) (*Client, error) {
	normalized, err := NormalizeAddress(address)
	if err != nil {
		return nil, err
	}
	bearer, err := resolveBearer(s)
	if err != nil {
		return nil, err
	}
	transport, err := buildTransport(s)
	if err != nil {
		return nil, err
	}
	return &Client{
		address:  normalized,
		settings: s,
		bearer:   bearer,
		http:     &http.Client{Timeout: requestTimeout, Transport: transport},
	}, nil
}

// Address is the normalized endpoint this client talks to.
func (c *Client) Address() string { return c.address }

// NormalizeAddress parses an operator-supplied Loki address and returns it with
// any trailing slash removed, so path concatenation downstream cannot produce a
// double slash.
//
// It refuses an address carrying a user or password, naming LOKI_USERNAME and
// LOKI_PASSWORD and showing the address with its password redacted, and
// anything that is not an absolute http or https URL with a host, each with its
// own message. The message for an address that does not parse carries the parse
// error's cause and not the address.
func NormalizeAddress(address string) (string, error) {
	trimmed := strings.TrimSpace(address)
	if trimmed == "" {
		return "", fmt.Errorf("lokiapi: the Loki address is empty; it names the endpoint this collect reads from")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("lokiapi: the Loki address does not parse as a URL: %w", parseCause(err))
	}
	if u.User != nil {
		return "", fmt.Errorf("lokiapi: the Loki address %q carries a user or password; set them in %s and %s instead",
			u.Redacted(), EnvUsername, EnvPassword)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf(
			"lokiapi: the Loki address %q has scheme %q; it must be an absolute http or https URL, for example http://localhost:3100",
			address, u.Scheme)
	}
	if u.Host == "" {
		return "", fmt.Errorf("lokiapi: the Loki address %q names no host", address)
	}
	return strings.TrimRight(trimmed, "/"), nil
}

// parseCause is the cause url.Parse reported, without the URL text its
// *url.Error repeats.
func parseCause(err error) error {
	if ue, ok := errors.AsType[*url.Error](err); ok {
		return ue.Err
	}
	return err
}

// resolveBearer reads the bearer token, from the file when one is named.
//
// A NAMED FILE THAT CANNOT BE READ IS AN ERROR NAMING BOTH THE VARIABLE AND THE
// PATH. Nothing upstream sees such a failure: the collector often runs from a
// scheduler whose operator reads only its stderr, so a mistyped path would
// otherwise become an
// unauthenticated request that Loki refuses for a reason the operator cannot
// connect to their typo.
func resolveBearer(s Settings) (string, error) {
	if s.BearerTokenFile == "" {
		return s.BearerToken, nil
	}
	raw, err := os.ReadFile(s.BearerTokenFile)
	if err != nil {
		return "", fmt.Errorf("lokiapi: reading the bearer token named by %s=%q: %w", EnvBearerTokenFile, s.BearerTokenFile, err)
	}
	token := strings.TrimSpace(string(raw))
	if token == "" {
		return "", fmt.Errorf("lokiapi: the file named by %s=%q is empty; it must hold the bearer token",
			EnvBearerTokenFile, s.BearerTokenFile)
	}
	return token, nil
}

// buildTransport assembles the TLS and proxy configuration. TLS connections
// are dialed by tlsprofile.UserHostDialer with the operator's TLS
// configuration; a proxied request uses that configuration as TLSClientConfig.
//
// THE PROXY DECISION IS MADE ONCE, HERE, and that placement matters: net/http's
// environment proxy function reads its six variables at the FIRST request and
// caches the answer for the life of the process, so a proxy chosen after a
// request has gone out decides nothing.
func buildTransport(s Settings) (*http.Transport, error) {
	tlsConfig, err := buildTLSConfig(s)
	if err != nil {
		return nil, err
	}
	t := &http.Transport{
		DialContext:           (&net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}).DialContext,
		TLSClientConfig:       tlsConfig,
		TLSHandshakeTimeout:   tlsHandshakeTimeout,
		ResponseHeaderTimeout: responseHeaderTimeout,
		IdleConnTimeout:       idleConnTimeout,
		ExpectContinueTimeout: expectContinueTimeout,
		ForceAttemptHTTP2:     true,
		// The transport's own gzip negotiation is on exactly when the operator
		// sets LOKI_HTTP_COMPRESSION: it asks for gzip and decodes the reply.
		DisableCompression: !s.HTTPCompression,
	}
	t.DialTLSContext = tlsprofile.UserHostDialer(t, tlsConfig)
	switch {
	case s.HTTPProxyURL != "":
		proxyURL, err := url.Parse(s.HTTPProxyURL)
		if err != nil {
			return nil, fmt.Errorf("lokiapi: %s does not parse as a URL: %w", EnvHTTPProxyURL, parseCause(err))
		}
		if proxyURL.Host == "" {
			return nil, fmt.Errorf("lokiapi: %s=%q names no host", EnvHTTPProxyURL, proxyURL.Redacted())
		}
		t.Proxy = http.ProxyURL(proxyURL)
	case s.EnvProxy:
		t.Proxy = http.ProxyFromEnvironment
	default:
		// NO PROXY AT ALL, stated rather than left to the default. The
		// transport's zero Proxy is nil, which is already "no proxy", but a
		// reader has to know that an unset LOKI_ENV_PROXY means the six
		// standard proxy variables are IGNORED rather than quietly honored.
		t.Proxy = nil
	}
	return t, nil
}

// buildTLSConfig assembles the certificate authority and client certificate.
//
// EVERY PATH IT OPENS IS A PATH THE OPERATOR NAMED, and a failure to open one
// is an error naming the variable and the path for the same reason
// resolveBearer's is: the alternative is a TLS failure the operator cannot
// trace back to the entry they wrote.
func buildTLSConfig(s Settings) (*tls.Config, error) {
	cfg := tlsprofile.External()
	if s.TLSSkipVerify {
		cfg.InsecureSkipVerify = true //nolint:gosec // G402: set only from the operator's LOKI_TLS_SKIP_VERIFY
	}
	if s.CACertPath != "" {
		pem, err := os.ReadFile(s.CACertPath)
		if err != nil {
			return nil, fmt.Errorf("lokiapi: reading the certificate authority named by %s=%q: %w", EnvCACertPath, s.CACertPath, err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("lokiapi: the file named by %s=%q holds no PEM certificate", EnvCACertPath, s.CACertPath)
		}
		cfg.RootCAs = pool
	}
	if s.ClientCertPath != "" {
		cert, err := tls.LoadX509KeyPair(s.ClientCertPath, s.ClientKeyPath)
		if err != nil {
			return nil, fmt.Errorf("lokiapi: loading the client certificate named by %s=%q and %s=%q: %w",
				EnvClientCertPath, s.ClientCertPath, EnvClientKeyPath, s.ClientKeyPath, err)
		}
		cfg.Certificates = []tls.Certificate{cert}
	}
	return cfg, nil
}

// get issues one GET against a path on the Loki endpoint and returns the body.
//
// It retries only the classes a retry can fix — a transport failure and a 5xx —
// and never a 4xx, which is the server saying the request itself is wrong.
func (c *Client) get(ctx context.Context, path string, params url.Values) ([]byte, error) {
	var lastErr error
	for attempt := 0; ; attempt++ {
		body, retryable, err := c.attempt(ctx, path, params)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retryable || attempt >= c.settings.ClientRetries {
			return nil, lastErr
		}
		if err := sleepBackoff(ctx, c.settings, attempt); err != nil {
			return nil, err
		}
	}
}

// attempt issues one request and reports whether its failure is worth retrying.
func (c *Client) attempt(ctx context.Context, path string, params url.Values) (body []byte, retryable bool, err error) {
	target := c.address + path
	if len(params) > 0 {
		target += "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, false, fmt.Errorf("lokiapi: building a request for %s: %w", path, err)
	}
	c.applyHeaders(req)

	resp, err := c.http.Do(req)
	if err != nil {
		// A cancelled or expired context is the caller's decision, not a
		// transient failure, so it is never retried.
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, false, fmt.Errorf("lokiapi: requesting %s from %s: %w", path, c.address, err)
		}
		return nil, true, fmt.Errorf("lokiapi: requesting %s from %s: %w", path, c.address, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, fmt.Errorf("lokiapi: reading the response to %s from %s: %w", path, c.address, err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode >= 500, fmt.Errorf("lokiapi: %s answered %s with HTTP %d: %s",
			c.address, path, resp.StatusCode, excerpt(raw))
	}
	return raw, false, nil
}

// applyHeaders writes the credentials and the request-behavior headers.
// Basic auth wins over a bearer token when both are configured, matching the
// order the built-in adapter uses, and the pair check in LoadSettings is what
// keeps a half-set credential from reaching here at all.
func (c *Client) applyHeaders(req *http.Request) {
	switch {
	case c.settings.Username != "":
		req.SetBasicAuth(c.settings.Username, c.settings.Password)
	case c.bearer != "":
		req.Header.Set(c.settings.AuthHeader, "Bearer "+c.bearer)
	}
	if c.settings.OrgID != "" {
		req.Header.Set("X-Scope-OrgID", c.settings.OrgID)
	}
	if c.settings.QueryTags != "" {
		req.Header.Set("X-Query-Tags", c.settings.QueryTags)
	}
	if c.settings.NoCache {
		req.Header.Set("Cache-Control", "no-cache")
	}
}

// sleepBackoff waits [backoffWait] before the next attempt, and returns early
// when the context ends so a cancelled collect does not sit in a sleep.
func sleepBackoff(ctx context.Context, s Settings, attempt int) error {
	timer := time.NewTimer(backoffWait(s, attempt))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return fmt.Errorf("lokiapi: waiting to retry: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}

// backoffWait is how long the retry after a failed attempt waits: the minimum
// backoff doubled once per earlier attempt, capped at the maximum.
func backoffWait(s Settings, attempt int) time.Duration {
	wait := s.ClientMinBackoff
	for i := 0; i < attempt && wait < s.ClientMaxBackoff; i++ {
		wait *= 2
	}
	if wait > s.ClientMaxBackoff {
		wait = s.ClientMaxBackoff
	}
	return wait
}

// excerpt bounds an error body so a Loki page of HTML does not become the whole
// error message. It is a MESSAGE-RENDERING bound, not a bound on what this
// collector reads or returns.
func excerpt(body []byte) string {
	const max = 200
	s := strings.TrimSpace(string(body))
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
