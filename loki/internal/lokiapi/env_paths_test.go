// SPDX-License-Identifier: Apache-2.0

package lokiapi

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// env_paths_test.go — the four PATH-VALUED names, and the distinction between a
// file that cannot be READ and one whose CONTENT is wrong.
//
// The two causes send an operator to different places, and two of these names
// have a downstream guard whose message also names the variable and the path —
// so an assertion that checked only for those two passes with the read error
// swallowed, and the operator is told their file "is empty" when it could not be
// opened at all.

// TestEachPathValuedNameErrorsNamingTheVariableAndThePath covers the
// unreadable-path arm over EVERY path-valued name this collector reads, and the
// two content arms between "unreadable" and "read": a token file that holds
// nothing, which would otherwise become an empty Authorization header, and a
// certificate authority file holding no PEM. Nothing upstream sees such a
// failure: the collector runs as a spawned child whose working directory is a
// temporary one and whose environment is exactly its config entry, so a
// mistyped path would otherwise become a transport failure the operator cannot
// trace back to what they wrote.
//
// EACH CASE ASSERTS THE ERROR'S OWN TEXT, not merely that the variable and the
// path appear in it. The two content guards' messages also name both, so a test
// that asserted only "names the variable and the path" passes with the read
// error swallowed, and the operator is then told their file "is empty" when it
// was in fact unreadable. The read rows and the content rows are separate cells
// with distinct expected text for exactly that reason.
func TestEachPathValuedNameErrorsNamingTheVariableAndThePath(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "does-not-exist.pem")
	// A DIRECTORY is the unreadable path this test uses: os.ReadFile refuses it
	// on every platform this module builds for, and unlike a chmod-000 file it
	// behaves the same whatever user the suite runs as.
	unreadable := filepath.Join(dir, "a-directory")
	if err := os.Mkdir(unreadable, 0o750); err != nil {
		t.Fatalf("creating the unreadable path: %v", err)
	}

	cases := []struct {
		name     string
		variable string
		path     string // the path the variable names; empty means a file holding content
		content  string
		extraEnv map[string]string
		wantText string
	}{
		{name: "a bearer-token file that does not exist", variable: EnvBearerTokenFile, path: missing,
			wantText: "reading the bearer token named by"},
		{name: "a bearer-token path that cannot be read", variable: EnvBearerTokenFile, path: unreadable,
			wantText: "reading the bearer token named by"},
		{name: "a certificate authority that does not exist", variable: EnvCACertPath, path: missing,
			wantText: "reading the certificate authority named by"},
		{name: "a certificate authority path that cannot be read", variable: EnvCACertPath, path: unreadable,
			wantText: "reading the certificate authority named by"},
		{name: "a client certificate that does not exist", variable: EnvClientCertPath, path: missing,
			extraEnv: map[string]string{EnvClientKeyPath: missing}, wantText: "loading the client certificate named by"},
		{name: "a bearer-token file that holds nothing", variable: EnvBearerTokenFile, content: "   \n",
			wantText: "is empty"},
		{name: "a certificate authority file holding no PEM", variable: EnvCACertPath, content: "this is not a certificate",
			wantText: "holds no PEM certificate"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := tc.path
			if path == "" {
				path = filepath.Join(t.TempDir(), "file")
				if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
					t.Fatalf("writing %s: %v", path, err)
				}
			}
			env := map[string]string{tc.variable: path}
			maps.Copy(env, tc.extraEnv)
			_, err := NewClient("http://loki.example:3100", mustSettings(t, env))
			if problem := checkNamesBoth(err, tc.variable, path); problem != nil {
				t.Fatal(problem)
			}
			if !strings.Contains(err.Error(), tc.wantText) {
				t.Fatalf("the error says %q, which does not distinguish a READ failure from a CONTENT failure; want it to contain %q",
					err.Error(), tc.wantText)
			}
		})
	}

	// The client-key half names its own variable in the same message.
	_, err := NewClient("http://loki.example:3100",
		mustSettings(t, map[string]string{EnvClientCertPath: missing, EnvClientKeyPath: missing}))
	if err == nil || !strings.Contains(err.Error(), EnvClientKeyPath) {
		t.Fatalf("the client-certificate error does not name %s: %v", EnvClientKeyPath, err)
	}
}

// TestAReadablePathSucceedsThroughTheSamePath is the control for every case
// above: without it, "errors" would not be distinguishable from "this name is
// always an error".
func TestAReadablePathSucceedsThroughTheSamePath(t *testing.T) {
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "token")
	if err := os.WriteFile(tokenPath, []byte("  s3cr3t\n"), 0o600); err != nil {
		t.Fatalf("writing the token: %v", err)
	}
	s := mustSettings(t, map[string]string{EnvBearerTokenFile: tokenPath})
	c, err := NewClient("http://loki.example:3100", s)
	if err != nil {
		t.Fatalf("NewClient over a readable token file: %v", err)
	}
	// The assertion about the credential is a NON-REVERSIBLE property: that it
	// was read and trimmed, never the value.
	if c.bearer == "" {
		t.Fatal("the token file was read as empty")
	}
	if strings.ContainsAny(c.bearer, " \n\t") {
		t.Fatal("the token was not trimmed of surrounding whitespace")
	}
	if len(c.bearer) != len("s3cr3t") {
		t.Fatalf("the trimmed token is %d bytes, want %d", len(c.bearer), len("s3cr3t"))
	}
}

func checkNamesBoth(err error, name, path string) error {
	if err == nil {
		return fmt.Errorf("no error for %s=%q", name, path)
	}
	if !strings.Contains(err.Error(), name) {
		return fmt.Errorf("the error does not name the variable %s: %v", name, err)
	}
	if !strings.Contains(err.Error(), path) {
		return fmt.Errorf("the error does not name the path %s: %v", path, err)
	}
	return nil
}
