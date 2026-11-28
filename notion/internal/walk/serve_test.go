// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/fulminate-io/knowledge-contrib/framework"

	"github.com/fulminate-io/knowledge-contrib/notion/internal/notionapi"
	"github.com/fulminate-io/knowledge-contrib/notion/internal/walk"
)

// serveModeEnv switches this test binary into a collector child serving the
// real walk over stdio against the fixture URL in fixtureURLEnv.
const (
	serveModeEnv  = "NOTION_COLLECTOR_WALK_SERVE_MODE"
	fixtureURLEnv = "NOTION_COLLECTOR_WALK_FIXTURE_URL"
)

func TestMain(m *testing.M) {
	if os.Getenv(serveModeEnv) == "1" {
		base := os.Getenv(fixtureURLEnv)
		collector := walk.Collector{Client: func(token string) *notionapi.Client {
			return notionapi.NewAt(base, http.DefaultClient, token)
		}}
		if err := framework.ServeStdio(context.Background(), collector); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// TestACollectOverStdioReturnsACompleteEnvelope drives the real collector in a
// child process through the SDK's client: the arguments, the data source filter
// object included, are validated against the advertised schema, the walk reads
// the fixture, and the envelope carries the corpus with walk_complete present
// and true.
func TestACollectOverStdioReturnsACompleteEnvelope(t *testing.T) {
	f := newFixture(t, corpus())

	self, err := os.Executable()
	if err != nil {
		t.Fatalf("resolving the test binary: %v", err)
	}
	cmd := exec.Command(self)
	cmd.Env = []string{
		serveModeEnv + "=1",
		fixtureURLEnv + "=" + f.server.URL,
		walk.TokenVariable + "=" + fixtureToken,
		"PATH=" + os.Getenv("PATH"),
	}
	cmd.Stderr = os.Stderr
	// A child that stays alive without answering ends this context, so the
	// row fails naming the step rather than at go test's timeout panic.
	ctx := untilTestDeadline(t)
	client := mcp.NewClient(&mcp.Implementation{Name: "notion-walk-suite", Version: "v1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connecting to the collector child: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })

	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "collect",
		Arguments: map[string]any{"id": "acme", "params": map[string]any{
			"pages":        []any{pageRoadmap},
			"descendants":  true,
			"databases":    []any{databaseTasks},
			"data_sources": []any{map[string]any{"id": sourceArchive, "filter": map[string]any{"property": "Status", "select": map[string]any{"equals": "Done"}}}},
			"title_search": []any{"roadmap"},
		}},
	})
	if err != nil {
		t.Fatalf("calling collect: %v", err)
	}
	if res.IsError {
		raw, err := json.Marshal(res.Content)
		if err != nil {
			t.Fatalf("the collect was refused, and its content did not encode: %v", err)
		}
		t.Fatalf("the collect was refused: %s", raw)
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Nodes []struct {
			ID   string `json:"id"`
			Type string `json:"type"`
		} `json:"nodes"`
		WalkComplete *bool `json:"walk_complete"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("decoding the envelope: %v", err)
	}
	if envelope.WalkComplete == nil || !*envelope.WalkComplete {
		t.Fatalf("walk_complete is absent or false: %s", raw)
	}
	pages := 0
	for _, n := range envelope.Nodes {
		if n.Type == walk.NodePage {
			pages++
		}
	}
	if pages != 7 {
		t.Errorf("the envelope carries %d page nodes, want the corpus's 7", pages)
	}
	if strings.Contains(string(raw), fixtureToken) {
		t.Errorf("the envelope carries the token")
	}
}

// untilTestDeadline returns a context that ends when a tenth of the time left
// before go test's deadline remains, or t.Context when the test has no deadline.
func untilTestDeadline(t *testing.T) context.Context {
	t.Helper()
	deadline, ok := t.Deadline()
	if !ok {
		return t.Context()
	}
	margin := time.Until(deadline) / 10
	ctx, cancel := context.WithDeadline(t.Context(), deadline.Add(-margin))
	t.Cleanup(cancel)
	return ctx
}
