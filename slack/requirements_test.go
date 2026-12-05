// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
)

// requirements_test.go — the Slack collector ticket's requirement rows that the
// program states: the types its registration declares, the params a collect
// takes, and what a collect naming no target or carrying no token answers. The
// program each row runs is this test binary running the module's own main(),
// so a row names no package or type of the module.

// reqChildEnv switches this test binary into the collector program.
const reqChildEnv = "KNOWLEDGE_SLACK_REQUIREMENTS_CHILD"

func init() {
	if os.Getenv(reqChildEnv) == "1" {
		main()
	}
}

// reqResult is one run of the program.
type reqResult struct {
	code           int
	stdout, stderr string
}

// reqRun runs the program with args and exactly the environment given here
// plus PATH and every proxy variable pointed at a closed local port, its
// output captured to files.
func reqRun(t *testing.T, env []string, args ...string) reqResult {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("resolving the test binary: %v", err)
	}
	dir := t.TempDir()
	stdoutPath, stderrPath := filepath.Join(dir, "stdout"), filepath.Join(dir, "stderr")
	stdout, err := os.Create(stdoutPath)
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := os.Create(stderrPath)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, args...)
	cmd.Env = append([]string{
		reqChildEnv + "=1",
		"PATH=" + os.Getenv("PATH"),
		"HTTPS_PROXY=http://127.0.0.1:9",
		"HTTP_PROXY=http://127.0.0.1:9",
		"https_proxy=http://127.0.0.1:9",
		"http_proxy=http://127.0.0.1:9",
	}, env...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = stdout, stderr
	runErr := cmd.Run()
	_ = stdout.Close()
	_ = stderr.Close()
	out, _ := os.ReadFile(stdoutPath)
	errOut, _ := os.ReadFile(stderrPath)
	code := 0
	if runErr != nil {
		var exit *exec.ExitError
		if !errors.As(runErr, &exit) {
			t.Fatalf("running the program: %v", runErr)
		}
		code = exit.ExitCode()
	}
	return reqResult{code: code, stdout: string(out), stderr: string(errOut)}
}

// reqService is a collector service and the two variables that point the
// program at it.
func reqService(t *testing.T) (*collectortest.Service, []string) {
	svc := collectortest.NewService(t)
	return svc, []string{"KNOWLEDGE_CLIENT_URL=" + svc.URL, "KNOWLEDGE_COLLECTOR_TOKEN=" + svc.Token}
}

// reqTypesMatch reports whether any declared type matches the pattern.
func reqTypesMatch(types []string, pattern string) bool {
	return slices.ContainsFunc(types, regexp.MustCompile(pattern).MatchString)
}

// TestRequirement3_TheRegistrationDeclaresChannelsMessagesRepliesAndUsers is
// requirement 3: the collector's registration declares the channels,
// messages, thread replies and posting users it emits, and the relations
// between them.
func TestRequirement3_TheRegistrationDeclaresChannelsMessagesRepliesAndUsers(t *testing.T) {
	got := reqRun(t, nil, "--print-settings")
	settings := &knowledgev1.CollectorGraphSettings{}
	if got.code != 0 {
		t.Fatalf("--print-settings exited %d: %s", got.code, got.stderr)
	}
	if err := protojson.Unmarshal([]byte(got.stdout), settings); err != nil {
		t.Fatalf("decoding the printed settings: %v\n%s", err, got.stdout)
	}
	nodeTypes, edgeTypes := settings.GetVocabulary().GetNodeTypes(), settings.GetVocabulary().GetEdgeTypes()
	for _, want := range []struct{ noun, pattern string }{
		{noun: "channels", pattern: `(?i)channel`},
		{noun: "messages", pattern: `(?i)message`},
		{noun: "the users who posted", pattern: `(?i)user`},
	} {
		if !reqTypesMatch(nodeTypes, want.pattern) {
			t.Errorf("the registration declares no node type for %s: node_types %v", want.noun, nodeTypes)
		}
	}
	if !reqTypesMatch(slices.Concat(nodeTypes, edgeTypes), `(?i)repl|thread`) {
		t.Errorf("the registration declares neither a node type nor an edge type for thread replies: node_types %v, edge_types %v",
			nodeTypes, edgeTypes)
	}
	if len(edgeTypes) == 0 {
		t.Errorf("the registration declares no edge type, so the relations between channels, messages, replies and users are not declared")
	}
}

// TestRequirement1_TheTargetIsOneOrMoreChannelsWithAnOptionalTimeWindow is
// requirement 1's selection: params naming channels, with or without a time
// window, reach the walk, which then refuses the collect for its missing
// token rather than for its params.
func TestRequirement1_TheTargetIsOneOrMoreChannelsWithAnOptionalTimeWindow(t *testing.T) {
	for _, params := range []string{
		`{"channels": ["C0123456789"]}`,
		`{"channels": ["C0123456789", "C0123456780"], "start_time": "2026-01-01T00:00:00Z", "end_time": "2026-02-01T00:00:00Z"}`,
	} {
		_, env := reqService(t)
		got := reqRun(t, env, "--graph-name", "requirements", "--params", params)
		if got.code != 1 || !strings.Contains(got.stderr, "SLACK_TOKEN") {
			t.Errorf("params %s: exit %d, stderr %q; want the walk to refuse the collect for SLACK_TOKEN", params, got.code, got.stderr)
		}
	}
}

// TestRequirement1_ACollectNamingNoTargetIsRefused is requirement 1's refusal:
// a collect that names no channel is refused naming the params it needs, and
// nothing is collected.
func TestRequirement1_ACollectNamingNoTargetIsRefused(t *testing.T) {
	targets := []string{"params.channels", "params.threads", "params.search"}
	for _, params := range []string{`{}`, `{"channels": []}`, `{"threads": []}`, `{"search": []}`} {
		svc, env := reqService(t)
		got := reqRun(t, append(env, "SLACK_TOKEN=requirements-placeholder-not-a-token"), "--graph-name", "requirements", "--params", params)
		if got.code != 1 {
			t.Errorf("params %s: a collect naming no target exited %d, want 1: %s", params, got.code, got.stderr)
		}
		for _, target := range targets {
			if !strings.Contains(got.stderr, target) {
				t.Errorf("params %s: the refusal does not name %s: %s", params, target, got.stderr)
			}
		}
		if cols := svc.Collections(); len(cols) != 1 || cols[0].Finished {
			t.Errorf("params %s: collections %+v, want one that was not finished", params, cols)
		}
	}
}
