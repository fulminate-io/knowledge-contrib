// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
)

// TestRun_SendsTheTokenOnRegisterAndReadsItFromAFile: a token from a file
// (with a trailing newline), from --token or from the variable is sent on
// Register and the collection is accepted; two sources holding different
// tokens exit 2 naming both sources and neither token, and make no call.
func TestRun_SendsTheTokenOnRegisterAndReadsItFromAFile(t *testing.T) {
	writeToken := func(t *testing.T, value string) string {
		path := filepath.Join(t.TempDir(), "token")
		if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	accepted := []struct {
		name string
		env  func(svc *collectortest.Service) map[string]string
		args func(t *testing.T, svc *collectortest.Service) []string
	}{
		{name: "--token-file with a trailing newline", env: urlOnly, args: func(t *testing.T, svc *collectortest.Service) []string {
			return []string{"--token-file", writeToken(t, svc.Token+"\n")}
		}},
		{name: "--token", env: urlOnly, args: func(_ *testing.T, svc *collectortest.Service) []string { return []string{"--token", svc.Token} }},
		{name: envToken, env: serviceEnv, args: func(*testing.T, *collectortest.Service) []string { return nil }},
		{name: "--token and the variable holding the same token", env: serviceEnv, args: func(_ *testing.T, svc *collectortest.Service) []string {
			return []string{"--token", svc.Token}
		}},
	}
	for _, row := range accepted {
		t.Run(row.name, func(t *testing.T) {
			svc := collectortest.NewService(t)
			got := runWith(t.Context(), returning(boardResult()), row.env(svc), append([]string{"--graph-name", "board"}, row.args(t, svc)...)...)
			headers := svc.RegisterHeaders()
			if got.code != exitAccepted || finished(svc) != 1 {
				t.Fatalf("exit %d with %d finished collections, want 0 and 1; stderr: %s", got.code, finished(svc), got.stderr)
			}
			if len(headers) != 1 || headers[0] != "Bearer "+svc.Token {
				t.Errorf("Register carried the Authorization headers %q, want one Bearer of the graph's token", headers)
			}
		})
	}

	const flagToken, otherToken = "token-given-by-flag", "token-given-elsewhere"
	refused := []struct {
		name  string
		env   map[string]string
		args  func(t *testing.T) []string
		names []string
	}{
		{name: "--token and the variable differ", env: map[string]string{envToken: otherToken}, args: func(*testing.T) []string {
			return []string{"--token", flagToken}
		}, names: []string{"--token", envToken}},
		{name: "--token and --token-file differ", env: map[string]string{}, args: func(t *testing.T) []string {
			return []string{"--token", flagToken, "--token-file", writeToken(t, otherToken)}
		}, names: []string{"--token", "--token-file"}},
	}
	for _, row := range refused {
		t.Run(row.name, func(t *testing.T) {
			svc := collectortest.NewService(t)
			row.env[envClientURL] = svc.URL
			got := runWith(t.Context(), returning(boardResult()), row.env, append([]string{"--graph-name", "board"}, row.args(t)...)...)
			if got.code != exitUsage || len(svc.Registrations()) != 0 {
				t.Fatalf("exit %d with %d Register calls, want 2 and none; stderr: %s", got.code, len(svc.Registrations()), got.stderr)
			}
			for _, n := range row.names {
				if !strings.Contains(got.stderr, n) {
					t.Errorf("stderr does not name the source %s: %s", n, got.stderr)
				}
			}
			if strings.Contains(got.stderr, flagToken) || strings.Contains(got.stderr, otherToken) {
				t.Errorf("stderr prints a token: %s", got.stderr)
			}
		})
	}
}

// urlOnly names svc's address and no token.
func urlOnly(svc *collectortest.Service) map[string]string {
	return map[string]string{envClientURL: svc.URL}
}

// TestDecodeParams_RefusesWhatTheCollectorDoesNotTake: a params key the
// collector does not take and data after the object exit 2 naming them before
// any call; absent --params walks with the zero value and sends the scope {}.
func TestDecodeParams_RefusesWhatTheCollectorDoesNotTake(t *testing.T) {
	for _, row := range []struct{ name, params, want string }{
		{name: "an unknown key", params: `{"note": "a", "notes": "b"}`, want: `"notes"`},
		{name: "data after the object", params: `{"note": "a"} {"note": "b"}`, want: "after the JSON object"},
	} {
		t.Run(row.name, func(t *testing.T) {
			svc := collectortest.NewService(t)
			got := runWith(t.Context(), returning(boardResult()), serviceEnv(svc), "--graph-name", "board", "--params", row.params)
			if got.code != exitUsage || !strings.Contains(got.stderr, row.want) || len(svc.Registrations()) != 0 {
				t.Fatalf("exit %d with %d Register calls and stderr %q; want 2, none, and %s named", got.code, len(svc.Registrations()), got.stderr, row.want)
			}
		})
	}

	svc := collectortest.NewService(t)
	var walked []stubParams
	c := stubCollector{decl: stubDeclaration(), walk: func(_ context.Context, _ string, p stubParams, _ ForeignContext) (Result, error) {
		walked = append(walked, p)
		return boardResult(), nil
	}}
	got := runWith(t.Context(), c, serviceEnv(svc), "--graph-name", "board")
	cols := svc.Collections()
	if got.code != exitAccepted || len(walked) != 1 || walked[0] != (stubParams{}) || len(cols) != 1 || cols[0].Scope != "{}" {
		t.Fatalf("exit %d, walked %v, collections %+v; want 0, one walk of the zero params and the scope {}; stderr: %s",
			got.code, walked, cols, got.stderr)
	}
}
