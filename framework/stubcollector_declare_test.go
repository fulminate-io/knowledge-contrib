// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// stubcollector_declare_test.go — the fixture's link-time declare option:
// -ldflags -X main.declare=<secret|none|chrome> selects the environment its
// describe tool declares.

// stubDeclaredEnv is one decoded environment entry of the stub's describe.
type stubDeclaredEnv struct {
	Name           string `json:"name"`
	Class          string `json:"class"`
	EmptySensitive bool   `json:"empty_sensitive"`
}

// stubDescribeEnvironment starts bin over stdio with env and returns the
// environment its describe tool declares.
func stubDescribeEnvironment(t *testing.T, bin string, env ...string) []stubDeclaredEnv {
	t.Helper()
	cmd := exec.Command(bin) //nolint:gosec // the test's own build.
	cmd.Env = env
	client := mcp.NewClient(&mcp.Implementation{Name: "stub-declare-suite", Version: "v1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connecting over stdio: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: DescribeToolName, Arguments: map[string]any{}})
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	if res.IsError {
		t.Fatalf("describe: %s", resultTextOf(res))
	}
	var decl struct {
		Environment []stubDeclaredEnv `json:"environment"`
	}
	if err := json.Unmarshal([]byte(mustJSON(t, res.StructuredContent)), &decl); err != nil {
		t.Fatal(err)
	}
	return decl.Environment
}

// TestStubCollector_DeclareSelectsTheEnvironment builds the stub with each
// declare value and asserts the environment its describe declares over stdio
// with STUB_SECRETS=A_SECRET set. The default row uses the unflagged build, so
// it observes the default value rather than an explicit secret: STUB_TOKEN and
// each STUB_SECRETS name, all secret class. none declares no variable even with
// STUB_SECRETS set; chrome declares exactly the browser collectors' two entries,
// KNOWLEDGE_CHROME_USER_DATA_DIR (path, empty-sensitive) and HOME (path). An
// unknown value exits non-zero before serving, naming the value on stderr.
func TestStubCollector_DeclareSelectsTheEnvironment(t *testing.T) {
	for _, tc := range []struct {
		declare     string // "" builds with no flags
		want        []stubDeclaredEnv
		wantRefusal string
	}{
		{declare: "", want: []stubDeclaredEnv{{Name: "STUB_TOKEN", Class: EnvClassSecret}, {Name: "A_SECRET", Class: EnvClassSecret}}},
		{declare: "none", want: []stubDeclaredEnv{}},
		{declare: "chrome", want: []stubDeclaredEnv{
			{Name: "KNOWLEDGE_CHROME_USER_DATA_DIR", Class: EnvClassPath, EmptySensitive: true},
			{Name: "HOME", Class: EnvClassPath},
		}},
		{declare: "bogus", wantRefusal: `"bogus"`},
	} {
		t.Run("declare="+tc.declare, func(t *testing.T) {
			var bin string
			if tc.declare == "" {
				bin = buildStubCollector(t)
			} else {
				bin = buildStubCollectorWith(t, "-ldflags", "-X main.declare="+tc.declare)
			}
			if tc.wantRefusal != "" {
				stderrPath := filepath.Join(t.TempDir(), "stderr")
				stderr, err := os.Create(stderrPath) //nolint:gosec // a t.TempDir() path.
				if err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(bin) //nolint:gosec // the test's own build.
				cmd.Stdin = bytes.NewReader(nil)
				cmd.Stdout, cmd.Stderr = stderr, stderr
				runErr := cmd.Run()
				_ = stderr.Close()
				out, _ := os.ReadFile(stderrPath) //nolint:gosec // a t.TempDir() path.
				if runErr == nil {
					t.Fatalf("a stub built with declare=%s exited 0; it must refuse the value at start (stderr %q)", tc.declare, out)
				}
				if !strings.Contains(string(out), tc.wantRefusal) {
					t.Errorf("the refusal does not name the value %s: %q", tc.wantRefusal, out)
				}
				return
			}
			got := stubDescribeEnvironment(t, bin, "STUB_SECRETS=A_SECRET")
			if !slices.Equal(got, tc.want) {
				t.Errorf("declare=%q declares %+v, want exactly %+v", tc.declare, got, tc.want)
			}
		})
	}
}
