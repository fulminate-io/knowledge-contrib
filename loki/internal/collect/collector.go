// SPDX-License-Identifier: Apache-2.0

// Package collect is the collector this module's program runs: the params it
// accepts, and the walk that reads a Loki window and returns a log graph.
package collect

import (
	"context"
	"fmt"
	"time"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/loki/internal/logpipe"
	"github.com/fulminate-io/knowledge-contrib/loki/internal/lokiapi"
)

// collector.go — the collectorclient.Collector this module's program runs.
//
// THE DIVISION OF LABOR. The collector client module owns the flags, the params
// decoding, the registration and the calls to the collector service; this
// module owns the params and the walk. Everything below the Walk call is this
// collector's.

// Params is the collect params this collector accepts: the JSON object a person
// passes as --params or --params-file, decoded with every key it does not name
// refused.
//
// THE ADDRESS IS A PARAMETER, NOT AN ENVIRONMENT VARIABLE, and that is a
// decision rather than an oversight: a collect names which Loki it reads, the
// way the built-in path takes the URL from its backend record. The CREDENTIALS
// are the other way round — they come from the standard Loki client
// environment, and the params carry none of them.
type Params struct {
	// Address is the Loki endpoint to read from, as an absolute http or https
	// URL, for example http://localhost:3100. Required.
	Address string `json:"address"`
	// Start and End bound the collect window, RFC 3339, for example
	// 2026-09-07T00:00:00Z. Both required; the end must be after the start.
	Start string `json:"start"`
	End   string `json:"end"`

	// Selector is the LogQL stream selector, braces included, for example
	// {app="checkout"}. When it is empty the selector is built from source and
	// field_filters, and when those name nothing it falls back to every stream
	// carrying a namespace label.
	Selector string `json:"selector,omitempty"`
	// Source selects one namespace, used only when selector is empty.
	Source string `json:"source,omitempty"`
	// FieldFilters are exact-match label filters used only when selector is
	// empty; the canonical names service, host, namespace, pod and container
	// are mapped onto Loki's label names.
	FieldFilters map[string]string `json:"field_filters,omitempty"`
	// TextFilter keeps only entries whose message contains it, case-insensitively.
	TextFilter string `json:"text_filter,omitempty"`
	// SeverityMin keeps only entries at or above a severity: TRACE, DEBUG, INFO,
	// WARN, ERROR or CRITICAL.
	SeverityMin string `json:"severity_min,omitempty"`
	// RawQuery is appended to the built LogQL verbatim, for the stages the
	// structured fields cannot express.
	RawQuery string `json:"raw_query,omitempty"`
}

// resolved is Params after parsing and validation.
type resolved struct {
	address string
	start   time.Time
	end     time.Time
	query   lokiapi.Query
}

// validate parses every param and refuses the ones that are not what they say.
//
// IT RUNS BEFORE ANY REQUEST IS BUILT. The params decoding refuses an unknown
// key and a value of the wrong JSON type, and nothing about what a string says,
// so every check below is this collector's own.
func (p Params) validate() (resolved, error) {
	address, err := lokiapi.NormalizeAddress(p.Address)
	if err != nil {
		return resolved{}, err
	}
	start, err := parseWindowBound("start", p.Start)
	if err != nil {
		return resolved{}, err
	}
	end, err := parseWindowBound("end", p.End)
	if err != nil {
		return resolved{}, err
	}
	if !start.Before(end) {
		return resolved{}, fmt.Errorf(
			"the collect window starts at %s and ends at %s; start must be before end",
			p.Start, p.End)
	}
	severity, err := normalizeSeverityMin(p.SeverityMin)
	if err != nil {
		return resolved{}, err
	}
	return resolved{
		address: address,
		start:   start,
		end:     end,
		query: lokiapi.Query{
			Selector:     p.Selector,
			Source:       p.Source,
			FieldFilters: p.FieldFilters,
			TextFilter:   p.TextFilter,
			SeverityMin:  severity,
			RawQuery:     p.RawQuery,
		},
	}, nil
}

// parseWindowBound reads an RFC 3339 timestamp, naming the field and the value.
// An empty bound is refused rather than defaulted to "now" or "the epoch": a
// window with an implied end is a different collect every time it runs, and the
// graph it lands in is keyed on the graph name rather than on the window.
func parseWindowBound(field, value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, fmt.Errorf("the collect window's %q bound is empty; both bounds are required, as RFC 3339 timestamps", field)
	}
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("the collect window's %q bound %q is not an RFC 3339 timestamp: %w", field, value, err)
	}
	return t, nil
}

// normalizeSeverityMin refuses a severity outside the canonical vocabulary.
// ParseSeverity maps an unknown level to INFO, which is right for a log line
// and wrong for a filter: a caller who wrote "ERR0R" would silently get every
// entry at INFO and above.
func normalizeSeverityMin(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	switch value {
	case logpipe.SeverityTrace, logpipe.SeverityDebug, logpipe.SeverityInfo,
		logpipe.SeverityWarn, logpipe.SeverityError, logpipe.SeverityCritical:
		return value, nil
	default:
		return "", fmt.Errorf(
			"severity_min %q is not a severity; use one of TRACE, DEBUG, INFO, WARN, ERROR or CRITICAL",
			value)
	}
}

// Collector reads a Loki window and returns its log graph.
type Collector struct {
	// Lookup reads the environment the credentials and transport come from. It
	// is a field so a test can supply one without mutating the process's
	// environment; a nil value reads the real one.
	Lookup lokiapi.LookupFunc
	// Options tunes the pipeline. The zero value takes every default, which is
	// what the binary uses.
	Options logpipe.Options
}

// Walk reads the window and returns the graph.
//
// THE GRAPH NAME IS NOT USED TO DERIVE ANYTHING. It names the graph INSTANCE
// the result lands in; this collector emits the same nodes for the same window
// whatever the graph name is, which is what makes a second collection into one
// graph a diff rather than a new graph.
//
// THE FOREIGN CONTEXT IS THE ONE INPUT THIS COLLECTOR CANNOT COMPUTE. It
// carries the cloud graphs this collector's registration declared it needs
// (Describe's Context), read out of the operator's own graphs by the client and
// answered at BeginCollect; the log-to-cloud resolutions are derived from it
// here, and the proxy nodes and EMITTED_BY edges are emitted from those. A
// context that carries nothing yields the zero value and this walk resolves
// nothing, which is what the built-in path does with no cloud graph attached.
func (c *Collector) Walk(ctx context.Context, _ string, params Params, foreign collectorclient.ForeignContext) (collectorclient.Result, error) {
	r, err := params.validate()
	if err != nil {
		return collectorclient.Result{}, err
	}
	lookup := c.Lookup
	if lookup == nil {
		lookup = lokiapi.OSLookup
	}
	settings, err := lokiapi.LoadSettings(lookup)
	if err != nil {
		return collectorclient.Result{}, err
	}
	client, err := lokiapi.NewClient(r.address, settings)
	if err != nil {
		return collectorclient.Result{}, err
	}

	read, err := client.Walk(ctx, r.query, r.start, r.end)
	if err != nil {
		return collectorclient.Result{}, err
	}
	graph, err := logpipe.Build(read.Entries, c.Options)
	if err != nil {
		return collectorclient.Result{}, err
	}

	// THE CLOUD CONTEXT IS BUILT ONCE and answers both cloud questions, so the
	// resource a proxy names and the resource a correlation's evidence names
	// cannot disagree. A collect whose context carries no provider family gets a
	// nil context, resolves nothing and confirms nothing.
	//
	// EVERY DECLARED FAMILY BUT code, flattened, is what the resolver takes. The
	// block used to carry a `Cloud` field and now it is keyed by family, because
	// there is no built-in cloud type: inventory is collected by contrib
	// collectors, each registering its OWN graph type, so a declaration names the
	// providers an operator installed and this collector cannot know their names
	// ahead of time. Naming what to EXCLUDE is what keeps that open — a list of
	// families to include would need revising every time an operator registers a
	// provider, and a stale one drops resolutions silently rather than failing.
	cloud := logpipe.NewCloudContext(foreign.Except(collectorclient.FamilyCode))

	// THE RESOLUTIONS drive the proxy nodes and the EMITTED_BY edges.
	resolutions := logpipe.ResolutionsFromContext(graph.Streams, cloud)

	// THE CORRELATIONS come from the common detector, which every logs
	// collector shares. Its confirmation half asks whether the two owning
	// resources depend on each other, which only the operator's cloud graph
	// knows and which arrives in the same declared block; only a confirmed pair
	// becomes an edge, so the graph never carries a coincidence under the same
	// edge type as a dependency.
	//
	// A DETECTOR ERROR FAILS THE WALK. It reports malformed input — a nil
	// template, an empty id, a range running backwards — which is this
	// collector's own pipeline contradicting itself, not a source it can
	// tolerate.
	//
	// NO TEST REDS ON REMOVING THIS RETURN, and that is stated rather than left
	// for a reviewer to measure: the pipeline this walk runs cannot produce any
	// of those shapes, so the branch is unreachable from here. It is kept
	// because the detector's contract permits the error and swallowing a
	// contract's error arm is how the next change to the pipeline becomes a
	// silent wrong answer. The propagation itself IS observed one layer down,
	// where the error is reachable: TestMalformedPipelineOutputFailsTheWalk in
	// the logpipe package reds when the adapter swallows it.
	correlations, err := logpipe.FindCorrelations(graph, resolutions, cloud)
	if err != nil {
		return collectorclient.Result{}, err
	}

	nodes, edges, err := logpipe.Emit(graph, resolutions, correlations)
	if err != nil {
		return collectorclient.Result{}, err
	}

	complete := collectorclient.Complete()
	if !read.Complete {
		complete = collectorclient.Incomplete(read.Incomplete)
	}
	return collectorclient.Result{Nodes: nodes, Edges: edges, Complete: complete}, nil
}
