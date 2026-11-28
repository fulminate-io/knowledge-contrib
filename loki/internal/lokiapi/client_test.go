// SPDX-License-Identifier: Apache-2.0

package lokiapi

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// client_test.go — address validation, the credential headers, and the retry.

// TestTheAddressIsValidatedBeforeAnyRequestIsBuilt is the obligation the
// knowledge client's own pre-call check leaves to this collector: that check
// enforces only that the argument is a required string, so whatever the string
// says arrives here.
func TestTheAddressIsValidatedBeforeAnyRequestIsBuilt(t *testing.T) {
	cases := []struct {
		name    string
		address string
		want    string
	}{
		{name: "empty", address: "", want: "is empty"},
		{name: "only whitespace", address: "   ", want: "is empty"},
		{name: "a bare host with no scheme", address: "loki.example:3100", want: "scheme"},
		{name: "a relative path", address: "/loki/api/v1", want: "scheme"},
		{name: "the file scheme", address: "file:///etc/passwd", want: "scheme"},
		{name: "a scheme with no host", address: "http://", want: "no host"},
		{name: "an unparseable URL", address: "http://[::1", want: "does not parse"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NormalizeAddress(tc.address); err == nil {
				t.Fatalf("%q was accepted", tc.address)
			} else if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("the error does not say %q: %v", tc.want, err)
			}
			// NewClient refuses it too, which is the path a collect takes.
			if _, err := NewClient(tc.address, Settings{}); err == nil {
				t.Fatalf("NewClient accepted %q", tc.address)
			}
		})
	}
}

// TestAValidAddressIsAcceptedAndNormalized is the control for the refusals
// above, and it pins the one normalization: a trailing slash is removed so path
// concatenation cannot produce a double slash.
func TestAValidAddressIsAcceptedAndNormalized(t *testing.T) {
	cases := []struct{ in, want string }{
		{in: "http://localhost:3100", want: "http://localhost:3100"},
		{in: "https://loki.example.com", want: "https://loki.example.com"},
		{in: "http://localhost:3100/", want: "http://localhost:3100"},
		{in: "http://localhost:3100///", want: "http://localhost:3100"},
		{in: "  http://localhost:3100  ", want: "http://localhost:3100"},
		{in: "https://loki.example.com/prefix", want: "https://loki.example.com/prefix"},
		{in: "http://[::1]:3100", want: "http://[::1]:3100"},
	}
	for _, tc := range cases {
		got, err := NormalizeAddress(tc.in)
		if err != nil {
			t.Fatalf("NormalizeAddress(%q): %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("NormalizeAddress(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestTheCredentialHeadersAreWrittenFromTheEnvironment covers each arm, and
// asserts NON-REVERSIBLE properties of the credential rather than its value.
func TestTheCredentialHeadersAreWrittenFromTheEnvironment(t *testing.T) {
	cases := []struct {
		name   string
		env    map[string]string
		assert func(t *testing.T, req map[string]string)
	}{
		{
			name: "basic auth",
			env:  map[string]string{EnvUsername: "u", EnvPassword: "p"},
			assert: func(t *testing.T, req map[string]string) {
				got := req["header:Authorization"]
				if !strings.HasPrefix(got, "Basic ") {
					t.Fatalf("Authorization = %q, want a Basic credential", got)
				}
			},
		},
		{
			name: "a bearer token in the default header",
			env:  map[string]string{EnvBearerToken: "t0ken"},
			assert: func(t *testing.T, req map[string]string) {
				if got := req["header:Authorization"]; got != "Bearer t0ken" {
					t.Fatalf("Authorization = %q, want a Bearer credential", got)
				}
			},
		},
		{
			name: "a bearer token in a named header",
			env:  map[string]string{EnvBearerToken: "t0ken", EnvAuthHeader: "X-Gateway-Auth"},
			assert: func(t *testing.T, req map[string]string) {
				if got := req["header:X-Gateway-Auth"]; got != "Bearer t0ken" {
					t.Fatalf("X-Gateway-Auth = %q, want the bearer credential", got)
				}
				if _, ok := req["header:Authorization"]; ok {
					t.Fatal("the default header was also written")
				}
			},
		},
		{
			name: "basic auth wins over a bearer token when both are set",
			env:  map[string]string{EnvUsername: "u", EnvPassword: "p", EnvBearerToken: "t0ken"},
			assert: func(t *testing.T, req map[string]string) {
				if got := req["header:Authorization"]; !strings.HasPrefix(got, "Basic ") {
					t.Fatalf("Authorization = %q, want the Basic credential to win", got)
				}
			},
		},
		{
			name: "the tenant header",
			env:  map[string]string{EnvOrgID: "tenant-1"},
			assert: func(t *testing.T, req map[string]string) {
				if got := req["header:X-Scope-Orgid"]; got != "tenant-1" {
					t.Fatalf("X-Scope-OrgID = %q, want %q", got, "tenant-1")
				}
			},
		},
		{
			name: "the query tags header",
			env:  map[string]string{EnvQueryTags: "team=platform"},
			assert: func(t *testing.T, req map[string]string) {
				if got := req["header:X-Query-Tags"]; got != "team=platform" {
					t.Fatalf("X-Query-Tags = %q, want %q", got, "team=platform")
				}
			},
		},
		{
			name: "the no-cache header",
			env:  map[string]string{EnvNoCache: "true"},
			assert: func(t *testing.T, req map[string]string) {
				if got := req["header:Cache-Control"]; got != "no-cache" {
					t.Fatalf("Cache-Control = %q, want no-cache", got)
				}
			},
		},
		{
			name: "an unauthenticated collect sends no credential at all",
			env:  nil,
			assert: func(t *testing.T, req map[string]string) {
				for _, header := range []string{"header:Authorization", "header:X-Scope-Orgid", "header:X-Query-Tags", "header:Cache-Control"} {
					if v, ok := req[header]; ok {
						t.Fatalf("%s was sent as %q with nothing configured", header, v)
					}
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeLoki(t, func(map[string]string) (any, int) {
				return successBody(map[string]string{"app": "c"}, windowEndAt.UnixNano(), 1), http.StatusOK
			})
			c, err := NewClient(f.URL, mustSettings(t, tc.env))
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}
			if _, err := c.Walk(context.Background(), Query{}, windowStartAt, windowEndAt); err != nil {
				t.Fatalf("Walk: %v", err)
			}
			if len(f.requests) != 1 {
				t.Fatalf("requests = %d, want 1", len(f.requests))
			}
			tc.assert(t, f.requests[0])
		})
	}

	// COMPRESSION IS ASKED FOR ON THE WIRE AND THE REPLY IS DECODED. The fake
	// answers gzip whenever the request accepts it, the way a Loki behind a
	// compressing gateway does, so a client that asked for gzip and then read the
	// encoded bytes as JSON fails its walk here.
	for _, tc := range []struct {
		name           string
		env            map[string]string
		acceptEncoding string
	}{
		{name: "compression-asked-for", env: map[string]string{EnvHTTPCompression: "true"}, acceptEncoding: "gzip"},
		{name: "compression-not-asked-for", env: nil, acceptEncoding: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var accepted []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				accepted = append(accepted, r.Header.Get("Accept-Encoding"))
				w.Header().Set("Content-Type", "application/json")
				body := successBody(map[string]string{"app": "c"}, windowEndAt.UnixNano(), 1)
				if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
					_ = json.NewEncoder(w).Encode(body)
					return
				}
				w.Header().Set("Content-Encoding", "gzip")
				zw := gzip.NewWriter(w)
				_ = json.NewEncoder(zw).Encode(body)
				_ = zw.Close()
			}))
			t.Cleanup(server.Close)

			c, err := NewClient(server.URL, mustSettings(t, tc.env))
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}
			got, err := c.Walk(context.Background(), Query{}, windowStartAt, windowEndAt)
			if err != nil {
				t.Fatalf("with %v the walk failed reading the reply: %v", tc.env, err)
			}
			if len(got.Entries) != 1 {
				t.Errorf("with %v the walk decoded %d entries, want 1", tc.env, len(got.Entries))
			}
			if len(accepted) != 1 || accepted[0] != tc.acceptEncoding {
				t.Errorf("with %v the request carried Accept-Encoding %q, want one request carrying %q",
					tc.env, accepted, tc.acceptEncoding)
			}
		})
	}
}

// TestARetryableFailureIsRetriedAndA4xxIsNot. A retry can fix a transport
// failure or a 5xx; a 4xx is the server saying the request itself is wrong, and
// repeating it wastes an operator's collect.
func TestARetryableFailureIsRetriedAndA4xxIsNot(t *testing.T) {
	t.Run("a 5xx is retried and then succeeds", func(t *testing.T) {
		attempts := 0
		f := newFakeLoki(t, func(map[string]string) (any, int) {
			attempts++
			if attempts < 3 {
				return "temporarily unavailable", http.StatusServiceUnavailable
			}
			return successBody(map[string]string{"app": "c"}, windowEndAt.UnixNano(), 1), http.StatusOK
		})
		c, err := NewClient(f.URL, mustSettings(t, map[string]string{
			EnvClientRetries: "3", EnvClientMinBackoff: "1ms", EnvClientMaxBackoff: "5ms",
		}))
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		got, err := c.Walk(context.Background(), Query{}, windowStartAt, windowEndAt)
		if err != nil {
			t.Fatalf("Walk: %v", err)
		}
		if attempts != 3 {
			t.Fatalf("attempts = %d, want 3", attempts)
		}
		if len(got.Entries) != 1 {
			t.Fatalf("entries = %d, want 1", len(got.Entries))
		}
	})

	t.Run("a 4xx is not retried", func(t *testing.T) {
		attempts := 0
		f := newFakeLoki(t, func(map[string]string) (any, int) {
			attempts++
			return "no such tenant", http.StatusNotFound
		})
		c, err := NewClient(f.URL, mustSettings(t, map[string]string{
			EnvClientRetries: "3", EnvClientMinBackoff: "1ms", EnvClientMaxBackoff: "5ms",
		}))
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		if _, err := c.Walk(context.Background(), Query{}, windowStartAt, windowEndAt); err == nil {
			t.Fatal("a 404 returned no error")
		}
		if attempts != 1 {
			t.Fatalf("attempts = %d, want 1; a 4xx is the server refusing the request, not a transient failure", attempts)
		}
	})

	t.Run("with retries at zero a 5xx fails on the first attempt", func(t *testing.T) {
		attempts := 0
		f := newFakeLoki(t, func(map[string]string) (any, int) {
			attempts++
			return "boom", http.StatusInternalServerError
		})
		c, err := NewClient(f.URL, mustSettings(t, nil))
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		if _, err := c.Walk(context.Background(), Query{}, windowStartAt, windowEndAt); err == nil {
			t.Fatal("no error")
		}
		if attempts != 1 {
			t.Fatalf("attempts = %d, want 1 with the default of no retries", attempts)
		}
	})
}

// TestTheRetryBackoffGrowsAndIsCapped reads the wait before each retry off the
// function that computes it: it doubles from the minimum and stops at the
// maximum. The maximum is not a doubling of the minimum, so the attempt whose
// doubling overshoots it is the row that sees the cap.
func TestTheRetryBackoffGrowsAndIsCapped(t *testing.T) {
	s := Settings{ClientMinBackoff: 10 * time.Millisecond, ClientMaxBackoff: 30 * time.Millisecond}
	for _, tc := range []struct {
		attempt int
		want    time.Duration
	}{
		{attempt: 0, want: 10 * time.Millisecond},
		{attempt: 1, want: 20 * time.Millisecond},
		{attempt: 2, want: 30 * time.Millisecond},
		{attempt: 9, want: 30 * time.Millisecond},
	} {
		if got := backoffWait(s, tc.attempt); got != tc.want {
			t.Errorf("the wait after attempt %d is %s, want %s", tc.attempt, got, tc.want)
		}
	}
}

// TestTheBackoffReturnsEarlyOnACancelledContext. Without this a cancelled
// collect would sit in a sleep it can no longer be useful after.
func TestTheBackoffReturnsEarlyOnACancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	err := sleepBackoff(ctx, Settings{ClientMinBackoff: 5 * time.Second, ClientMaxBackoff: 5 * time.Second}, 0)
	if err == nil {
		t.Fatal("the backoff returned no error under a cancelled context")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("the backoff slept %s under a cancelled context", elapsed)
	}
}

// TestAMalformedProxyURLIsRefused covers the transport arm's own bad input.
func TestAMalformedProxyURLIsRefused(t *testing.T) {
	for _, value := range []string{"://nonsense", "not-a-url"} {
		_, err := NewClient("http://loki.example:3100", mustSettings(t, map[string]string{EnvHTTPProxyURL: value}))
		if err == nil {
			t.Fatalf("%s=%q was accepted", EnvHTTPProxyURL, value)
		}
		if !strings.Contains(err.Error(), EnvHTTPProxyURL) {
			t.Fatalf("the error does not name the variable: %v", err)
		}
	}
}

// TestTheProxyDecisionIsMadeOnceAtConstruction pins WHERE the choice is made,
// which is what keeps it meaningful: net/http's environment proxy function
// reads its six variables at the first request and caches the answer for the
// life of the process, so a proxy chosen later decides nothing.
func TestTheProxyDecisionIsMadeOnceAtConstruction(t *testing.T) {
	cases := []struct {
		name        string
		env         map[string]string
		wantProxy   bool
		wantFromEnv bool
	}{
		{name: "no proxy configured", env: nil, wantProxy: false, wantFromEnv: false},
		{name: "an explicit proxy URL", env: map[string]string{EnvHTTPProxyURL: "http://proxy:3128"}, wantProxy: true, wantFromEnv: false},
		{name: "the environment proxy", env: map[string]string{EnvEnvProxy: "true"}, wantProxy: true, wantFromEnv: true},
		{name: "an explicit URL wins over the environment flag",
			env: map[string]string{EnvHTTPProxyURL: "http://proxy:3128", EnvEnvProxy: "true"}, wantProxy: true, wantFromEnv: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			transport, err := buildTransport(mustSettings(t, tc.env))
			if err != nil {
				t.Fatalf("buildTransport: %v", err)
			}
			if (transport.Proxy != nil) != tc.wantProxy {
				t.Fatalf("a proxy function was %spresent, want the opposite", map[bool]string{true: "", false: "not "}[transport.Proxy != nil])
			}
			if !tc.wantProxy {
				return
			}
			// An explicit URL returns that URL for every request; the
			// environment function is the standard library's own and returns
			// whatever the process environment says, which here is nothing.
			req, _ := http.NewRequest(http.MethodGet, "http://loki.example:3100/x", nil)
			got, err := transport.Proxy(req)
			if err != nil {
				t.Fatalf("the proxy function errored: %v", err)
			}
			if tc.wantFromEnv {
				return // its answer depends on the process environment, which this test does not set.
			}
			if got == nil || got.Host != "proxy:3128" {
				t.Fatalf("the proxy function returned %v, want the configured proxy", got)
			}
		})
	}
}

// TestTheTransportCarriesTheOperatorsFlags pins each flag onto the transport,
// so "the header was sent" and "the transport was configured" are separate
// observations. The TLS rows are the one assertion this suite makes about the
// TLS configuration: that the operator's own explicit choice is what sets it,
// over a TLS 1.2 floor. Whether a handshake then succeeds is the standard
// library's, and asserting it would need a private certificate authority to
// dial.
func TestTheTransportCarriesTheOperatorsFlags(t *testing.T) {
	for _, tc := range []struct {
		name  string
		env   map[string]string
		field func(*http.Transport) any
		want  any
	}{
		{name: "compression is left to the transport only when asked for", env: nil,
			field: func(tr *http.Transport) any { return tr.DisableCompression }, want: true},
		{name: "the compression flag enables it", env: map[string]string{EnvHTTPCompression: "true"},
			field: func(tr *http.Transport) any { return tr.DisableCompression }, want: false},
		{name: "certificates are verified with the flag unset", env: nil,
			field: func(tr *http.Transport) any { return tr.TLSClientConfig.InsecureSkipVerify }, want: false},
		{name: "the operator's explicit skip-verify reaches the transport", env: map[string]string{EnvTLSSkipVerify: "true"},
			field: func(tr *http.Transport) any { return tr.TLSClientConfig.InsecureSkipVerify }, want: true},
		{name: "the minimum TLS version is 1.2", env: nil,
			field: func(tr *http.Transport) any { return tr.TLSClientConfig.MinVersion }, want: uint16(0x0303)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr, err := buildTransport(mustSettings(t, tc.env))
			if err != nil {
				t.Fatalf("buildTransport: %v", err)
			}
			if got := tc.field(tr); got != tc.want {
				t.Fatalf("with %v the transport carries %v, want %v", tc.env, got, tc.want)
			}
		})
	}
}

// TestTheClientHasAnExplicitTimeout. http.DefaultClient has none and would hang
// on a Loki that accepts a connection and never answers.
func TestTheClientHasAnExplicitTimeout(t *testing.T) {
	c, err := NewClient("http://loki.example:3100", mustSettings(t, nil))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if c.http == http.DefaultClient {
		t.Fatal("the client is http.DefaultClient")
	}
	if c.http.Timeout == 0 {
		t.Fatal("the client has no timeout")
	}
	if c.http.Transport == nil {
		t.Fatal("the client uses the default transport rather than the one built from the environment")
	}
}
