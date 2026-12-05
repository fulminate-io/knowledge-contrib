// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
)

// collector.go — THE COLLECTOR THE PROGRAM RUNS.
//
// The flags, the params decoding, the registration and the calls to the
// collector service belong to the shared collector client module. What lives
// here is the walk: get a client, read the log groups, build the graph, and say
// whether the walk enumerated its source.

// Collector walks CloudWatch log groups.
type Collector struct {
	// newClient builds the CloudWatch client for a region. It is a field
	// rather than a direct call so a test drives the walk against recorded
	// pages with no credential and no network; production leaves it nil and
	// gets the default-chain client.
	newClient func(ctx context.Context, region string) (filterLogEventsClient, error)
}

// New returns a collector that reads AWS credentials from the default chain.
func New() *Collector { return &Collector{} }

// Walk reads the named log groups and returns the graph they produce.
//
// THE GRAPH NAME IS DELIBERATELY UNUSED. It names the graph INSTANCE this
// result lands in, which the person running the program decides; nothing
// derived from it may enter a node id, or two instances collecting the same log
// group would produce different ids for the same events and never carry
// anything forward.
//
// THE FOREIGN CONTEXT IS THE CLOUD SIDE, and it arrives per run rather than on
// this value: the client answers BeginCollect with the slices of the graphs
// this collector's registration declares (Describe's Context), and the program
// hands them over as an argument. An EMPTY context is the ordinary case and
// emits no proxy, no EMITTED_BY and no CORRELATES_WITH, which is what the
// built-in path does with no cloud graph attached.
//
// THE ERROR ARMS WRITE NOTHING. A refusal here ends the run with exit status 1
// before any row is sent, so the collection writes no graph at all. The
// alternative — returning what was read so far with a complete assertion —
// would tell the deletion phase that everything the failed walk missed is gone.
func (c *Collector) Walk(
	ctx context.Context, _ string, params Params, foreign collectorclient.ForeignContext,
) (collectorclient.Result, error) {
	w, err := params.validate()
	if err != nil {
		return collectorclient.Result{}, err
	}

	client, err := c.clientFor(ctx, params.Region)
	if err != nil {
		return collectorclient.Result{}, err
	}

	fetched, err := fetchAll(ctx, client, params, w)
	if err != nil {
		return collectorclient.Result{}, err
	}

	nodes, edges, err := buildGraph(fetched.Entries, cloudContextFrom(foreign))
	if err != nil {
		return collectorclient.Result{}, err
	}

	complete := collectorclient.Complete()
	if fetched.Truncated {
		complete = collectorclient.Incomplete(fetched.Reason)
	}
	return collectorclient.Result{Nodes: nodes, Edges: edges, Complete: complete}, nil
}

// clientFor builds the CloudWatch client for this collect, through the
// collector's own constructor when one was installed.
func (c *Collector) clientFor(ctx context.Context, region string) (filterLogEventsClient, error) {
	if c.newClient != nil {
		return c.newClient(ctx, region)
	}
	client, err := newDefaultChainClient(ctx, region)
	if err != nil {
		return nil, err
	}
	return client, nil
}
