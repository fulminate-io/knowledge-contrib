// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
)

// collector.go — the COLLECTOR the program runs: the walk.

// entryReader performs one read of Cloud Logging. It is a function type on the
// collector rather than a package-level call so the WHOLE walk — the pipeline,
// the graph assembly and the completeness assertion — is exercised against
// recorded entries with no network and no credential.
//
// THE SEAM IS AT THE READ AND NOT AT THE CLIENT deliberately. Faking the SDK's
// concrete client type is not possible, and faking one layer lower, at the
// entries iterator, would leave the bound and the truncation assertion outside
// what a test of the walk covers — those are exactly the behaviors that decide
// whether the server may treat missing rows as deleted.
type entryReader func(ctx context.Context, projectID string, q logQuery) (drainResult, error)

// Collector runs the Cloud Logging walk.
type Collector struct {
	read   entryReader
	config pipelineConfig
}

// New builds the collector the program runs, reading Cloud Logging for real.
func New() *Collector {
	return &Collector{read: readCloudLogging, config: defaultPipelineConfig()}
}

// Walk performs one collect.
//
// foreign is the DECLARED FOREIGN-GRAPH CONTEXT: the cloud resources this
// collector's registration declared it needs (Describe's Context), read out of
// the operator's own graphs by the client and answered at BeginCollect. It is
// what lets the walk resolve its log labels to cloud resources and emit the
// proxy nodes, the EMITTED_BY edges and the confirmed CORRELATES_WITH edges —
// none of which this process could derive from its own source, because which
// log label names which cloud resource is a fact about a graph it cannot read.
//
// A CONTEXT THAT CARRIES NOTHING GIVES THE ZERO VALUE, and the walk then emits
// none of the three and succeeds. That is the honest result rather than a
// degraded one: nothing was dropped and no resolution was attempted and
// abandoned; there was nothing to resolve against.
func (c *Collector) Walk(
	ctx context.Context, id string, p params, foreign collectorclient.ForeignContext,
) (collectorclient.Result, error) {
	query, err := p.toQuery()
	if err != nil {
		return collectorclient.Result{}, err
	}
	read, err := c.read(ctx, p.Project, query)
	if err != nil {
		return collectorclient.Result{}, err
	}
	// EVERY DECLARED FAMILY BUT code, flattened. This collector matches a log
	// stream against resource NAMES and metadata, not against a provider: which
	// provider graph a resource came from is not a fact it reads. Naming the
	// family to exclude rather than the ones to include is what keeps it
	// correlating against a provider registered after it was written.
	out, err := runPipeline(read.Entries, c.config,
		newForeignCloudContext(foreign.Except(collectorclient.FamilyCode)))
	if err != nil {
		return collectorclient.Result{}, err
	}
	result, err := buildResult(out, read.Truncated, query.MaxEntries)
	if err != nil {
		return collectorclient.Result{}, fmt.Errorf("stackdriver: building the result for collect %s: %w", id, err)
	}
	return result, nil
}

// compile-time assertion that this collector satisfies the collector client
// module's interface at the params type it declares, so a signature drift
// surfaces here rather than as a type-inference error at the Main call.
var _ collectorclient.Collector[params] = (*Collector)(nil)
