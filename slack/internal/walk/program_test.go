// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"

	"github.com/fulminate-io/knowledge-contrib/slack/internal/slackapi"
	"github.com/fulminate-io/knowledge-contrib/slack/internal/walk"
)

// programModeEnv switches this test binary into the collector program, its
// walk reading the fixture at the URL in fixtureURLEnv.
const (
	programModeEnv = "SLACK_COLLECTOR_WALK_PROGRAM_MODE"
	fixtureURLEnv  = "SLACK_COLLECTOR_WALK_FIXTURE_URL"
)

func TestMain(m *testing.M) {
	if os.Getenv(programModeEnv) == "1" {
		base := os.Getenv(fixtureURLEnv)
		collector := walk.Collector{Client: func(token string) *slackapi.Client {
			return slackapi.NewAt(base, http.DefaultClient, token)
		}}
		os.Exit(collectorclient.Main(collectorclient.Spec{Name: "slack", Summary: "Slack channels, threads and message searches"}, collector))
	}
	os.Exit(m.Run())
}

// TestTheProgramSendsItsWalkToTheService runs the collector program against a
// collector service: it exits 0, and the one finished, complete collection of
// slack/acme holds every message of the fixture and no row carries the token.
func TestTheProgramSendsItsWalkToTheService(t *testing.T) {
	f := newFixture(t, corpus())
	svc := collectortest.NewService(t)
	params, err := json.Marshal(map[string]any{
		"channels": []string{"C0123GENERAL", "C0123RANDOM"},
		"threads":  []map[string]string{{"channel": "C0123GENERAL", "ts": "1512104434.000490"}},
		"search":   []string{"deploy"},
	})
	if err != nil {
		t.Fatal(err)
	}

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
	cmd := exec.Command(self, "--graph-name", "acme", "--params", string(params))
	cmd.Env = []string{
		programModeEnv + "=1",
		fixtureURLEnv + "=" + f.server.URL,
		walk.TokenVariable + "=" + fixtureToken,
		"KNOWLEDGE_CLIENT_URL=" + svc.URL,
		"KNOWLEDGE_COLLECTOR_TOKEN=" + svc.Token,
		"PATH=" + os.Getenv("PATH"),
	}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	runErr := cmd.Run()
	_ = stdout.Close()
	_ = stderr.Close()
	out, _ := os.ReadFile(stdoutPath)
	errOut, _ := os.ReadFile(stderrPath)
	if runErr != nil {
		t.Fatalf("the program failed: %v\nstdout: %s\nstderr: %s", runErr, out, errOut)
	}

	cols := svc.Collections()
	if len(cols) != 1 || !cols[0].Finished || !cols[0].Complete || cols[0].GraphType != "slack" || cols[0].GraphName != "acme" {
		t.Fatalf("collections = %+v, want one finished complete collection of slack/acme; stderr: %s", cols, errOut)
	}
	messages := 0
	for _, n := range cols[0].Nodes {
		if n.GetType() == walk.NodeMessage {
			messages++
		}
		if strings.Contains(n.String(), fixtureToken) {
			t.Errorf("node %s carries the token", n.GetId())
		}
	}
	if want := len(fixtureMessageIDs(t)); messages != want {
		t.Errorf("the collection holds %d message nodes, want %d", messages, want)
	}
	for _, e := range cols[0].Edges {
		if strings.Contains(e.String(), fixtureToken) {
			t.Errorf("edge %s -> %s carries the token", e.GetFromId(), e.GetToId())
		}
	}
}
