// SPDX-License-Identifier: Apache-2.0

package lokiapi

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// env_test.go — the environment this collector reads, and every refusal it
// owes.
//
// EVERY CASE SUPPLIES ITS OWN ENVIRONMENT rather than mutating the process's.
// os.Setenv is a process-global write that any parallel test observes, and a
// test that set LOKI_TLS_SKIP_VERIFY would change what an unrelated test's
// client dialed.

// TestNamesIsTheWholeSurfaceThisCollectorReads is the declaration census: the
// eighteen Loki names, the six proxy delegates and the two trust roots, and
// nothing else.
func TestNamesIsTheWholeSurfaceThisCollectorReads(t *testing.T) {
	got := Names()
	want := []string{
		"LOKI_USERNAME", "LOKI_PASSWORD", "LOKI_BEARER_TOKEN", "LOKI_BEARER_TOKEN_FILE",
		"LOKI_AUTH_HEADER", "LOKI_ORG_ID",
		"LOKI_CA_CERT_PATH", "LOKI_TLS_SKIP_VERIFY", "LOKI_CLIENT_CERT_PATH", "LOKI_CLIENT_KEY_PATH",
		"LOKI_HTTP_PROXY_URL", "LOKI_ENV_PROXY", "LOKI_HTTP_COMPRESSION", "LOKI_NO_CACHE",
		"LOKI_QUERY_TAGS", "LOKI_CLIENT_RETRIES", "LOKI_CLIENT_MIN_BACKOFF", "LOKI_CLIENT_MAX_BACKOFF",
		"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy",
		"SSL_CERT_FILE", "SSL_CERT_DIR",
	}
	// LOKI_ADDR IS DELIBERATELY ABSENT: the endpoint is a tool parameter, and a
	// collector that also read it from the environment would give an operator
	// two places to set one thing. Checked before the whole-list comparison, so a
	// declared LOKI_ADDR is reported as itself.
	if slices.Contains(got, "LOKI_ADDR") {
		t.Fatal("LOKI_ADDR is in the declared set; the address is a tool parameter")
	}
	if len(got) != len(want) {
		t.Fatalf("Names() has %d entries, want %d:\n got %v\nwant %v", len(got), len(want), got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Names()[%d] = %q, want %q", i, got[i], want[i])
		}
	}

	// The returned slice is a copy: mutating it must not reach the package.
	got[0] = "MUTATED"
	if Names()[0] != "LOKI_USERNAME" {
		t.Fatal("Names() hands out the package's own slice")
	}
}

func TestSettingsDefaultsWithAnEmptyEnvironment(t *testing.T) {
	s, err := LoadSettings(mapLookup(nil))
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if s.AuthHeader != "Authorization" {
		t.Fatalf("AuthHeader = %q, want the default %q", s.AuthHeader, "Authorization")
	}
	if s.ClientRetries != 0 {
		t.Fatalf("ClientRetries = %d, want 0", s.ClientRetries)
	}
	if s.ClientMinBackoff != 500*time.Millisecond || s.ClientMaxBackoff != 5*time.Second {
		t.Fatalf("backoff defaults = %s..%s, want 500ms..5s", s.ClientMinBackoff, s.ClientMaxBackoff)
	}
	if s.TLSSkipVerify || s.EnvProxy || s.HTTPCompression || s.NoCache {
		t.Fatalf("a boolean defaulted to true: %+v", s)
	}
}

func TestSettingsReadEveryDeclaredValue(t *testing.T) {
	env := map[string]string{
		EnvUsername: "u", EnvPassword: "p", EnvAuthHeader: "X-Auth", EnvOrgID: "tenant-1",
		EnvCACertPath: "/ca.pem", EnvTLSSkipVerify: "true",
		EnvClientCertPath: "/c.pem", EnvClientKeyPath: "/k.pem",
		EnvHTTPProxyURL: "http://proxy:3128", EnvEnvProxy: "true",
		EnvHTTPCompression: "true", EnvNoCache: "1", EnvQueryTags: "team=platform",
		EnvClientRetries: "4", EnvClientMinBackoff: "10ms", EnvClientMaxBackoff: "1s",
	}
	s, err := LoadSettings(mapLookup(env))
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	checks := []struct {
		name string
		got  any
		want any
	}{
		{EnvUsername, s.Username, "u"},
		{EnvPassword, s.Password, "p"},
		{EnvAuthHeader, s.AuthHeader, "X-Auth"},
		{EnvOrgID, s.OrgID, "tenant-1"},
		{EnvCACertPath, s.CACertPath, "/ca.pem"},
		{EnvTLSSkipVerify, s.TLSSkipVerify, true},
		{EnvClientCertPath, s.ClientCertPath, "/c.pem"},
		{EnvClientKeyPath, s.ClientKeyPath, "/k.pem"},
		{EnvHTTPProxyURL, s.HTTPProxyURL, "http://proxy:3128"},
		{EnvEnvProxy, s.EnvProxy, true},
		{EnvHTTPCompression, s.HTTPCompression, true},
		{EnvNoCache, s.NoCache, true},
		{EnvQueryTags, s.QueryTags, "team=platform"},
		{EnvClientRetries, s.ClientRetries, 4},
		{EnvClientMinBackoff, s.ClientMinBackoff, 10 * time.Millisecond},
		{EnvClientMaxBackoff, s.ClientMaxBackoff, time.Second},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Fatalf("%s produced %v, want %v", c.name, c.got, c.want)
		}
	}
}

// TestLoadSettingsRefusesBadInputNamingIt is the bad-input arm of LoadSettings.
// Each refused case would otherwise be a silent coercion or a request the
// operator did not ask for: a boolean read as false, a count read as zero, a
// duration read as none, a nil-auth request where an authenticated one was
// configured (R4's fail-loud clause), two bearer-token spellings of which
// either could be meant, or a maximum backoff below its minimum. Every refusal
// carries each of wantIn: the variable and the value, the missing half of a
// credential pair, or both conflicting names. The complete pairs load, so
// "refused" is distinguishable from "these names are never accepted".
func TestLoadSettingsRefusesBadInputNamingIt(t *testing.T) {
	cases := []struct {
		name   string
		env    map[string]string
		wantIn []string // nil: the environment must load
	}{
		{name: "a boolean that is not one", env: map[string]string{EnvTLSSkipVerify: "yes"}, wantIn: []string{EnvTLSSkipVerify, "yes"}},
		{name: "the proxy flag set to on", env: map[string]string{EnvEnvProxy: "on"}, wantIn: []string{EnvEnvProxy, "on"}},
		{name: "the compression flag set to gzip", env: map[string]string{EnvHTTPCompression: "gzip"}, wantIn: []string{EnvHTTPCompression, "gzip"}},
		// The empty value is named as the quoted empty string, which is what
		// tells an operator the line is present and blank.
		{name: "a boolean set to the empty string", env: map[string]string{EnvNoCache: ""}, wantIn: []string{EnvNoCache + `=""`}},
		{name: "a retry count that is a word", env: map[string]string{EnvClientRetries: "three"}, wantIn: []string{EnvClientRetries, "three"}},
		{name: "a negative retry count", env: map[string]string{EnvClientRetries: "-1"}, wantIn: []string{EnvClientRetries, "-1"}},
		{name: "a backoff with no unit", env: map[string]string{EnvClientMinBackoff: "500"}, wantIn: []string{EnvClientMinBackoff, "500"}},
		{name: "a negative backoff", env: map[string]string{EnvClientMaxBackoff: "-1s"}, wantIn: []string{EnvClientMaxBackoff, "-1s"}},
		{name: "a username with no password", env: map[string]string{EnvUsername: "u"}, wantIn: []string{EnvPassword}},
		{name: "a password with no username", env: map[string]string{EnvPassword: "p"}, wantIn: []string{EnvUsername}},
		{name: "a client certificate with no key", env: map[string]string{EnvClientCertPath: "/c.pem"}, wantIn: []string{EnvClientKeyPath}},
		{name: "a client key with no certificate", env: map[string]string{EnvClientKeyPath: "/k.pem"}, wantIn: []string{EnvClientCertPath}},
		{name: "both bearer-token spellings", env: map[string]string{EnvBearerToken: "t", EnvBearerTokenFile: "/t"},
			wantIn: []string{EnvBearerToken, EnvBearerTokenFile}},
		{name: "a maximum backoff below the minimum", env: map[string]string{EnvClientMinBackoff: "5s", EnvClientMaxBackoff: "1s"},
			wantIn: []string{EnvClientMinBackoff, EnvClientMaxBackoff}},
		{name: "a complete username and password", env: map[string]string{EnvUsername: "u", EnvPassword: "p"}},
		{name: "a complete client certificate and key", env: map[string]string{EnvClientCertPath: "/c.pem", EnvClientKeyPath: "/k.pem"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadSettings(mapLookup(tc.env))
			if tc.wantIn == nil {
				if err != nil {
					t.Fatalf("%v was refused: %v", tc.env, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("%v was accepted", tc.env)
			}
			for _, want := range tc.wantIn {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("the error does not name %s: %v", want, err)
				}
			}
		})
	}
}

// TestLoadSettingsRefusesANilLookup is the API bad-input arm.
func TestLoadSettingsRefusesANilLookup(t *testing.T) {
	if _, err := LoadSettings(nil); err == nil {
		t.Fatal("a nil lookup was accepted")
	}
}

// TestTwoEmptyNamesAreReportedByTheEarlierOne covers the guard that keeps the
// FIRST refusal rather than the last.
//
// WHY THE ORDER IS WORTH A CELL. Every string name is read in one pass and any
// of them can be empty, so with two wrong an operator gets one message and it
// decides where they look. Naming the earliest in the declared order makes the
// message stable: fixing the one it names and re-running walks the entry from
// the top, while naming whichever field happened to be assigned last would
// send them to an arbitrary line and change its answer if the struct's fields
// were ever reordered.
func TestTwoEmptyNamesAreReportedByTheEarlierOne(t *testing.T) {
	// LOKI_USERNAME is the first name LoadSettings reads and LOKI_QUERY_TAGS is
	// the last, so the pair is the widest span the declared order has.
	_, err := LoadSettings(mapLookup(map[string]string{EnvUsername: "", EnvQueryTags: ""}))
	if err == nil {
		t.Fatal("two empty names were accepted")
	}
	if !strings.Contains(err.Error(), EnvUsername) {
		t.Fatalf("the error does not name the EARLIER variable %s: %v", EnvUsername, err)
	}
	if strings.Contains(err.Error(), EnvQueryTags) {
		t.Fatalf("the error names the LATER variable %s as well; the first refusal is the one reported: %v",
			EnvQueryTags, err)
	}

	// THE SAME PAIR THE OTHER WAY ROUND still reports the earlier one, which is
	// what says the choice is the declared order rather than the map's
	// iteration or the order the test happened to write them in.
	_, err = LoadSettings(mapLookup(map[string]string{EnvQueryTags: "", EnvUsername: ""}))
	if err == nil {
		t.Fatal("two empty names were accepted")
	}
	if !strings.Contains(err.Error(), EnvUsername) {
		t.Fatalf("the error does not name the EARLIER variable %s: %v", EnvUsername, err)
	}

	// AND AN ADJACENT PAIR, so the cell is not satisfied by an implementation
	// that always reports whichever name sorts first or reads the credential
	// block before everything else.
	_, err = LoadSettings(mapLookup(map[string]string{EnvCACertPath: "", EnvClientCertPath: ""}))
	if err == nil {
		t.Fatal("two empty names were accepted")
	}
	if !strings.Contains(err.Error(), EnvCACertPath) {
		t.Fatalf("the error does not name the earlier of the two TLS paths (%s): %v", EnvCACertPath, err)
	}
	if strings.Contains(err.Error(), EnvClientCertPath) {
		t.Fatalf("the error names the later variable %s as well: %v", EnvClientCertPath, err)
	}
}
