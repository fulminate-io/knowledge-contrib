// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"

	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1/knowledgev1connect"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/tlsprofile"
)

// version is the collector program's version, set at build time with
//
//	-ldflags "-X github.com/fulminate-io/knowledge-contrib/common/collectorclient.version=<tag>"
//
// It is sent as every collection's collector_version.
var version = "dev"

// The exit statuses of a run.
const (
	// exitAccepted: the collection was accepted, or a query was answered.
	exitAccepted = 0
	// exitRefused: the service refused a call, the walk failed, or the walk's
	// result or the collector's declaration is invalid.
	exitRefused = 1
	// exitUsage: a setting the person supplies is missing or malformed.
	exitUsage = 2
)

// Collector is what a collector implements. P is its params type, decoded
// from --params or --params-file.
type Collector[P any] interface {
	// Describe returns the collector's declaration, sent as its graph's
	// registration settings.
	Describe() Declaration
	// Walk enumerates the source and returns what it found with its
	// completeness. id is the graph name the collection is of. foreign is the
	// context BeginCollect answered for the declaration's families, FamilyOwn's
	// under FamilyOwn; it is empty for a collector that declares none. An error
	// ends the run with nothing written.
	Walk(ctx context.Context, id string, params P, foreign ForeignContext) (Result, error)
}

// Spec names a collector program.
type Spec struct {
	// Name is the default graph type and the name in the version banner and in
	// every message the program prints.
	Name string
	// Summary is one line naming what the collector collects, printed by
	// --describe-summary.
	Summary string
}

// Main runs collector c as a program over os.Args, the process environment,
// stdout and stderr, and answers the exit status. It first puts the TLS
// profile on http.DefaultTransport (tlsprofile.Apply) and answers exitRefused
// when that fails. An interrupt or SIGTERM before the walk returns cancels the
// run's context; once the walk has returned, the next one ends the process.
func Main[P any](spec Spec, c Collector[P]) int {
	if err := tlsprofile.Apply(); err != nil {
		return output{spec: spec, stdout: os.Stdout, stderr: os.Stderr}.fail(exitRefused, "%v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return run(ctx, stop, os.Args[1:], os.LookupEnv, os.Stdout, os.Stderr, spec, c)
}

// Run runs collector c as Main does, over args, the variables env reads,
// stdout and stderr, under ctx, and answers the exit status. It neither puts
// the TLS profile on http.DefaultTransport nor watches for signals, and ctx
// does not cancel the calls after the walk.
func Run[P any](ctx context.Context, args []string, env func(string) (string, bool), stdout, stderr io.Writer, spec Spec, c Collector[P]) int {
	return run(ctx, func() {}, args, env, stdout, stderr, spec, c)
}

// run answers a query in args, or registers c's graph type with the client
// the settings name, sends one collection of c's walk and finishes it. stop
// is called once the walk has returned, and the calls after the walk are not
// cancelled by ctx. It answers the exit status.
func run[P any](ctx context.Context, stop func(), args []string, env func(string) (string, bool), stdout, stderr io.Writer, spec Spec, c Collector[P]) int {
	o := output{spec: spec, stdout: stdout, stderr: stderr}
	cfg, err := parseConfig(args, env, os.ReadFile, spec)
	if err != nil {
		return o.fail(exitUsage, "%v", err)
	}
	switch cfg.query {
	case queryVersion:
		fmt.Fprintf(stdout, "knowledge-collector %s %s\n", spec.Name, version)
		return exitAccepted
	case querySummary:
		fmt.Fprintln(stdout, spec.Summary)
		return exitAccepted
	case queryHelp:
		printUsage(stdout, spec, c.Describe())
		return exitAccepted
	}

	d := c.Describe()
	own := ""
	if _, ok := d.Context[FamilyOwn]; ok {
		own = cfg.graphType
	}
	var settings *knowledgev1.CollectorGraphSettings
	if cfg.hasSettingsFile {
		if settings, err = settingsFromFile(cfg.settings, d, cfg.graphType); err != nil {
			return o.fail(exitUsage, "%v", err)
		}
	} else if settings, err = settingsOf(d, cfg.embeddable, cfg.graphType); err != nil {
		return o.fail(exitRefused, "the collector's declaration is invalid: %v", err)
	}
	settings = escaped(settings)
	if cfg.query == queryPrintSettings {
		raw, err := protojson.MarshalOptions{Multiline: true}.Marshal(settings)
		if err != nil {
			return o.fail(exitRefused, "the settings do not encode: %v", err)
		}
		fmt.Fprintln(stdout, string(raw))
		return exitAccepted
	}

	params, scope, err := decodeParams[P](cfg.params)
	if err != nil {
		return o.fail(exitUsage, "%v", err)
	}
	return collect(ctx, stop, o, cfg, settings, own, params, scope, c)
}

// output is where a run writes: stdout for answers and the finish's summary,
// stderr for every message, prefixed with the collector's name.
type output struct {
	spec           Spec
	stdout, stderr io.Writer
}

// fail writes the message to stderr and answers code.
func (o output) fail(code int, format string, a ...any) int {
	fmt.Fprintf(o.stderr, "%s collector: %s\n", o.spec.Name, fmt.Sprintf(format, a...))
	return code
}

// collect registers cfg.graphType with settings, begins a collection of
// cfg.graphName with scope, writes a non-empty context report BeginCollect
// answered to stderr, walks c with params and the context answered, the
// family own keyed FamilyOwn, sends the result and finishes it, and answers
// the exit status. Every string of the Register, BeginCollect and
// FinishCollect requests passes through wireText (escaped), and every row
// through nodeProto or edgeProto. stop is called once the walk has returned;
// the calls after it are not cancelled by ctx.
func collect[P any](ctx context.Context, stop func(), o output, cfg config, settings *knowledgev1.CollectorGraphSettings, own string, params P, scope string, c Collector[P]) int {
	client := knowledgev1connect.NewCollectorServiceClient(http.DefaultClient, cfg.clientURL)
	reg, err := client.Register(ctx, authed(escaped(&knowledgev1.RegisterRequest{GraphType: cfg.graphType, Settings: settings}), cfg.token))
	if err != nil {
		return o.fail(exitRefused, "%s", callFailure(fmt.Sprintf("the Register of graph type %q at %s", cfg.graphType, cfg.clientAddr), err))
	}
	if cfg.token == "" {
		return o.fail(exitUsage, "%s", noTokenMessage(cfg.graphType, reg.Msg))
	}

	begun, err := client.BeginCollect(ctx, authed(escaped(&knowledgev1.BeginCollectRequest{
		GraphType:        cfg.graphType,
		GraphName:        cfg.graphName,
		CollectorVersion: version,
		Scope:            scope,
	}), cfg.token))
	if err != nil {
		return o.fail(exitRefused, "%s", callFailure(fmt.Sprintf("BeginCollect of %s/%s", cfg.graphType, cfg.graphName), err))
	}
	if report := begun.Msg.GetContextReport(); report != "" {
		fmt.Fprintf(o.stderr, "%s collector: %s\n", o.spec.Name, report)
	}

	result, err := c.Walk(ctx, cfg.graphName, params, contextOf(begun.Msg.GetContext(), own))
	stop()
	if err != nil {
		return o.fail(exitRefused, "the walk failed, and nothing was written: %v", err)
	}
	ctx = context.WithoutCancel(ctx)
	if err := checkResult(result); err != nil {
		return o.fail(exitRefused, "the walk's result is invalid, and nothing was written: %v", err)
	}
	collectionID := begun.Msg.GetCollectionId()
	last, err := send(ctx, client, cfg.token, collectionID, result)
	if err != nil {
		return o.fail(exitRefused, "%v; the collection is not finished, and nothing was written", err)
	}
	finished, err := client.FinishCollect(ctx, authed(escaped(&knowledgev1.FinishCollectRequest{
		CollectionId:     collectionID,
		Complete:         result.Complete.IsComplete(),
		IncompleteReason: result.Complete.Reason(),
		LastSequence:     last,
	}), cfg.token))
	if err != nil {
		call := fmt.Sprintf("FinishCollect of %s/%s", cfg.graphType, cfg.graphName)
		if connect.IsWireError(err) {
			return o.fail(exitRefused, "%s was refused by the knowledge client: %v", call, err)
		}
		return o.fail(exitRefused, "%s failed before the knowledge client answered, so whether the collection was written is not known: %v", call, err)
	}
	fmt.Fprintln(o.stdout, finished.Msg.GetSummary())
	switch {
	case finished.Msg.GetRemovedNothing():
		fmt.Fprintf(o.stderr, "%s collector: the walk was incomplete (%s), so nothing was removed from %s/%s\n",
			o.spec.Name, result.Complete.Reason(), cfg.graphType, cfg.graphName)
	case !result.Complete.IsComplete() && finished.Msg.GetNodesRemoved() > 0:
		fmt.Fprintf(o.stderr, "%s collector: the walk was incomplete (%s), so only the %d nodes it named were removed from %s/%s\n",
			o.spec.Name, result.Complete.Reason(), finished.Msg.GetNodesRemoved(), cfg.graphType, cfg.graphName)
	}
	return exitAccepted
}

// noTokenMessage says that graphType is registered and where its token comes
// from, after a Register a run without a token made.
func noTokenMessage(graphType string, reg *knowledgev1.RegisterResponse) string {
	how := "it was already registered"
	if reg.GetCreated() {
		how = "this run created the registration"
	}
	provided := "Fulminate Desktop's Collectors page provides its token once"
	if reg.GetTokenProvided() {
		provided = "a token has been provided for it by Fulminate Desktop's Collectors page"
	}
	return fmt.Sprintf("graph type %q is registered (%s), and no token was given, so nothing was collected; %s. "+
		"Set %s, or pass --token-file or --token, and run again", graphType, how, provided, envToken)
}

// printUsage writes the flags, the two variables and, when the declaration
// suggests it, the --embeddable suggestion.
func printUsage(w io.Writer, spec Spec, d Declaration) {
	fmt.Fprintf(w, `Usage: knowledge-collector-%[1]s [flags]

%[2]s

Registers the graph type with the knowledge client, sends one collection and
exits 0 when the collection was accepted, 1 when it was refused or the walk
failed, and 2 when a setting is missing or malformed.

  --client-url URL       the knowledge client's address on this machine (a loopback address or
                         localhost), e.g. http://127.0.0.1:15023; else %[3]s
  --token TOKEN          the graph's token; visible to other processes on this machine
  --token-file PATH      a file holding the graph's token; else %[4]s
  --graph-type NAME      the graph type to register and collect into (default %[1]s)
  --graph-name NAME      the graph inside the type this collection is of (required)
  --params JSON          the collector's params as one JSON object (default {})
  --params-file PATH     the params from a file
  --embeddable           register the graph as embeddable
  --settings-file PATH   register these settings (protobuf JSON) in place of the collector's own
  --print-settings       print the settings this run would register and exit
  --version              print the version banner and exit
  --describe-summary     print the one-line summary and exit
`, spec.Name, spec.Summary, envClientURL, envToken)
	if e := d.Behavior.Embeddable; e != nil && *e {
		fmt.Fprintln(w, "\nthis collector suggests --embeddable")
	}
}
