// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
)

// TestRun_RegistersSendsOneCollectionAndExitsZero: a run registers the graph
// type with the declared vocabulary, sends one finished, complete collection of
// the walk's rows with the build stamp as collector_version and exits 0; a
// second run sends the same collector_version and scope.
func TestRun_RegistersSendsOneCollectionAndExitsZero(t *testing.T) {
	stamp := stampVersion(t)
	svc := collectortest.NewService(t)
	args := []string{"--graph-name", "board", "--params", `{ "note": "n1" }`}
	for i := range 2 {
		got := runWith(t.Context(), returning(boardResult()), serviceEnv(svc), args...)
		if got.code != exitAccepted {
			t.Fatalf("run %d exited %d, want 0; stderr: %s", i+1, got.code, got.stderr)
		}
		if want := "Collected stub board: 2 nodes, 1 edges.\n"; got.stdout != want {
			t.Errorf("run %d stdout = %q, want the finish's summary %q", i+1, got.stdout, want)
		}
	}
	regs := svc.Registrations()
	if len(regs) != 2 || regs[0].GetGraphType() != "stub" ||
		!slices.Equal(regs[0].GetSettings().GetVocabulary().GetNodeTypes(), []string{"issue"}) ||
		!slices.Equal(regs[0].GetSettings().GetVocabulary().GetEdgeTypes(), []string{"blocks"}) {
		t.Fatalf("registrations = %v, want two of graph type stub declaring issue and blocks", regs)
	}
	cols := svc.Collections()
	if len(cols) != 2 {
		t.Fatalf("%d collections, want 2", len(cols))
	}
	for i, c := range cols {
		if !c.Finished || !c.Complete || c.GraphType != "stub" || c.GraphName != "board" {
			t.Errorf("collection %d = %+v, want a finished complete collection of stub/board", i, c)
		}
		if c.CollectorVersion != stamp || c.Scope != `{"note":"n1"}` {
			t.Errorf("collection %d sent collector_version %q and scope %q, want %q and %q", i, c.CollectorVersion, c.Scope, stamp, `{"note":"n1"}`)
		}
		if len(c.Nodes) != 2 || c.Nodes[0].GetId() != "a" || c.Nodes[1].GetId() != "b" || len(c.Edges) != 1 || c.Edges[0].GetType() != "blocks" {
			t.Errorf("collection %d rows = %v %v, want nodes a, b and one blocks edge", i, c.Nodes, c.Edges)
		}
	}
	if cols[0].CollectorVersion != cols[1].CollectorVersion || cols[0].Scope != cols[1].Scope {
		t.Errorf("the two runs sent %q/%q and %q/%q; one build with one --params sends one version and one scope",
			cols[0].CollectorVersion, cols[0].Scope, cols[1].CollectorVersion, cols[1].Scope)
	}
}

// TestRun_NamesEveryMissingSetting: each missing or malformed setting exits 2
// naming its flag and variable, and makes no call; a flag value the flag
// package refuses is reported in its words; a run with no token
// registers and then names where the token comes from. The control runs the
// program with nothing of the parent's environment and a HOME whose .knowledge
// cannot be read, and collects.
func TestRun_NamesEveryMissingSetting(t *testing.T) {
	dir := t.TempDir()
	paramsFile := filepath.Join(dir, "params.json")
	if err := os.WriteFile(paramsFile, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		name     string
		dropURL  bool
		dropTok  bool
		emptyTok bool
		args     []string
		want     []string
		register int
	}{
		{name: "an empty token variable", emptyTok: true, args: []string{"--graph-name", "board"}, want: []string{envToken, "empty"}},
		{name: "no client URL", dropURL: true, args: []string{"--graph-name", "board"}, want: []string{"--client-url", envClientURL}},
		{name: "no graph name", want: []string{"--graph-name"}},
		{name: "neither", dropURL: true, want: []string{"--client-url", envClientURL, "--graph-name"}},
		{name: "an empty graph type", args: []string{"--graph-name", "board", "--graph-type", ""}, want: []string{"--graph-type"}},
		{name: "params twice", args: []string{"--graph-name", "board", "--params", "{}", "--params-file", paramsFile}, want: []string{"--params and --params-file"}},
		{name: "settings file and embeddable", args: []string{"--graph-name", "board", "--settings-file", paramsFile, "--embeddable"}, want: []string{"--settings-file and --embeddable"}},
		{name: "a value embeddable does not take", args: []string{"--graph-name", "e", "--embeddable=nope"}, want: []string{`invalid boolean value "nope" for -embeddable`}},
		{name: "a token file that does not exist", dropTok: true, args: []string{"--graph-name", "board", "--token-file", filepath.Join(dir, "absent")}, want: []string{"--token-file"}},
		{name: "no token", dropTok: true, args: []string{"--graph-name", "board"}, want: []string{envToken, "--token-file", "Fulminate Desktop"}, register: 1},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			svc := collectortest.NewService(t)
			env := serviceEnv(svc)
			if row.dropURL {
				delete(env, envClientURL)
			}
			if row.dropTok {
				delete(env, envToken)
			}
			if row.emptyTok {
				env[envToken] = ""
			}
			got := runWith(t.Context(), returning(boardResult()), env, row.args...)
			if got.code != exitUsage {
				t.Fatalf("exit %d, want 2; stderr: %s", got.code, got.stderr)
			}
			for _, w := range row.want {
				if !strings.Contains(got.stderr, w) {
					t.Errorf("stderr does not name %q: %s", w, got.stderr)
				}
			}
			if n := len(svc.Registrations()); n != row.register || len(svc.Collections()) != 0 {
				t.Errorf("%d Register calls and %d collections, want %d and 0", n, len(svc.Collections()), row.register)
			}
		})
	}

	t.Run("control_program_with_client_directory_unreadable", func(t *testing.T) {
		svc := collectortest.NewService(t)
		home := t.TempDir()
		locked := filepath.Join(home, ".knowledge")
		if err := os.Mkdir(locked, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o600) })
		got := runProgram(t, []string{"HOME=" + home, envClientURL + "=" + svc.URL, envToken + "=" + svc.Token}, "--graph-name", "board")
		if got.code != exitAccepted || finished(svc) != 1 {
			t.Fatalf("exit %d with %d finished collections, want 0 and 1; stderr: %s", got.code, finished(svc), got.stderr)
		}
	})
}

// TestRun_ARefusedOrFailedCollectionExitsOne: a refused call, a failed walk, an
// invalid result or declaration and an unreachable client each exit 1 with
// the cause on stderr, and no collection is finished. A call the client
// answered is said to be refused by it; a call to no client is said to have
// failed before an answer.
func TestRun_ARefusedOrFailedCollectionExitsOne(t *testing.T) {
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadURL := "http://" + closed.Addr().String()
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	walkErr := stubCollector{decl: stubDeclaration(), walk: func(context.Context, string, stubParams, ForeignContext) (Result, error) {
		return Result{}, errors.New("the walk broke")
	}}
	badDecl := returning(boardResult())
	badDecl.decl.NodeTypes = nil
	refuse := func(method string, code connect.Code) func(*collectortest.Service) {
		return func(s *collectortest.Service) { s.Refuse(method, code, "refused-"+method) }
	}
	const answered, unanswered = "was refused by the knowledge client", "failed before the knowledge client answered"
	rows := []struct {
		name    string
		setup   func(*collectortest.Service)
		env     func(*collectortest.Service, map[string]string)
		c       stubCollector
		want    string
		wording string
	}{
		{name: "Register refused", setup: refuse("Register", connect.CodePermissionDenied), c: returning(boardResult()), want: "refused-Register", wording: answered},
		{name: "BeginCollect refused", setup: refuse("BeginCollect", connect.CodeUnauthenticated), c: returning(boardResult()), want: "refused-BeginCollect", wording: answered},
		{name: "a wrong token", env: func(_ *collectortest.Service, e map[string]string) { e[envToken] = "not-the-token" }, c: returning(boardResult()), want: "does not carry the graph's token", wording: answered},
		{name: "SendRows refused", setup: refuse("SendRows", connect.CodeInvalidArgument), c: returning(boardResult()), want: "refused-SendRows", wording: answered},
		{name: "FinishCollect refused", setup: refuse("FinishCollect", connect.CodeAborted), c: returning(boardResult()), want: "refused-FinishCollect", wording: answered},
		{name: "the walk fails", c: walkErr, want: "the walk broke"},
		{name: "a zero Completeness", c: returning(Result{Nodes: boardResult().Nodes}), want: "zero Completeness"},
		{name: "an incomplete walk with no reason", c: returning(Result{Nodes: boardResult().Nodes, Complete: Incomplete("")}), want: "no reason"},
		{name: "a node with no type", c: returning(Result{Nodes: []Node{{ID: "typeless"}}, Complete: Complete()}), want: `nodes[0] (id "typeless")`},
		{name: "an invalid declaration", c: badDecl, want: "node_types"},
		{name: "nothing listens at the client URL", env: func(_ *collectortest.Service, e map[string]string) { e[envClientURL] = deadURL }, c: returning(boardResult()), want: deadURL, wording: unanswered},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			svc := collectortest.NewService(t)
			if row.setup != nil {
				row.setup(svc)
			}
			env := serviceEnv(svc)
			if row.env != nil {
				row.env(svc, env)
			}
			got := runWith(t.Context(), row.c, env, "--graph-name", "board")
			if got.code != exitRefused {
				t.Fatalf("exit %d, want 1; stderr: %s", got.code, got.stderr)
			}
			if !strings.Contains(got.stderr, row.want) || !strings.Contains(got.stderr, row.wording) {
				t.Errorf("stderr does not carry %q and %q: %s", row.want, row.wording, got.stderr)
			}
			if n := finished(svc); n != 0 {
				t.Errorf("%d collections finished, want 0", n)
			}
		})
	}
}

// TestRun_AnIncompleteWalkIsDeliveredAndRemovesNothing: an incomplete walk's
// rows and reason are finished as incomplete and the run exits 0, saying
// nothing was removed; a walk interrupted mid-way still delivers what it read.
func TestRun_AnIncompleteWalkIsDeliveredAndRemovesNothing(t *testing.T) {
	const reason = "two namespaces could not be listed"
	svc := collectortest.NewService(t)
	got := runWith(t.Context(), returning(Result{Nodes: boardResult().Nodes, Complete: Incomplete(reason)}), serviceEnv(svc), "--graph-name", "board")
	if got.code != exitAccepted {
		t.Fatalf("exit %d, want 0; stderr: %s", got.code, got.stderr)
	}
	cols := svc.Collections()
	if len(cols) != 1 || !cols[0].Finished || cols[0].Complete || cols[0].IncompleteReason != reason || len(cols[0].Nodes) != 2 {
		t.Fatalf("collections = %+v, want one finished incomplete collection of two nodes with reason %q", cols, reason)
	}
	if !strings.Contains(got.stderr, reason) || !strings.Contains(got.stderr, "nothing was removed") {
		t.Errorf("stderr does not give the reason and say nothing was removed: %s", got.stderr)
	}

	t.Run("interrupted_during_the_walk", func(t *testing.T) {
		svc := collectortest.NewService(t)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		interrupted := stubCollector{decl: stubDeclaration(), walk: func(ctx context.Context, _ string, _ stubParams, _ ForeignContext) (Result, error) {
			read := []Node{{ID: "a", Type: "issue"}}
			cancel()
			<-ctx.Done()
			return Result{Nodes: read, Complete: Incomplete("interrupted: " + ctx.Err().Error())}, nil
		}}
		got := runWith(ctx, interrupted, serviceEnv(svc), "--graph-name", "board")
		cols := svc.Collections()
		if got.code != exitAccepted || len(cols) != 1 || !cols[0].Finished || cols[0].Complete || len(cols[0].Nodes) != 1 {
			t.Fatalf("exit %d, collections %+v; want 0 and one finished incomplete collection holding the node read; stderr: %s", got.code, cols, got.stderr)
		}
	})
}

// TestRun_AnswersVersionAndSummaryWithoutAClient: --version prints the banner
// ending in the stamp and --describe-summary the summary, and neither calls
// the service.
func TestRun_AnswersVersionAndSummaryWithoutAClient(t *testing.T) {
	stamp := stampVersion(t)
	svc := collectortest.NewService(t)
	v := runWith(t.Context(), returning(boardResult()), serviceEnv(svc), "--version")
	if want := "knowledge-collector stub " + stamp + "\n"; v.code != exitAccepted || v.stdout != want {
		t.Errorf("--version exited %d printing %q, want 0 and %q", v.code, v.stdout, want)
	}
	s := runWith(t.Context(), returning(boardResult()), serviceEnv(svc), "--describe-summary")
	if s.code != exitAccepted || s.stdout != "a stub\n" {
		t.Errorf("--describe-summary exited %d printing %q, want 0 and %q", s.code, s.stdout, "a stub\n")
	}
	if len(svc.Registrations()) != 0 || len(svc.Collections()) != 0 {
		t.Errorf("the queries called the service")
	}
}
