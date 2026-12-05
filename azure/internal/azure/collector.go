// SPDX-License-Identifier: Apache-2.0

package azure

import (
	"context"
	"fmt"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"

	"github.com/fulminate-io/knowledge-contrib/azure/internal/sdktls"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
)

// collector.go — the surface the program runs: this collector's params, and
// the walk the collectorclient module calls.

// Params is what a collect may carry, decoded from the program's --params or
// --params-file; a key it does not name is refused before the walk.
//
// NO FIELD HERE IS A CREDENTIAL, and that is a property rather than an
// oversight: credentials reach this process through the Azure default chain
// reading its own environment and the Azure CLI's files. A credential field
// here would invite a person to put a secret on a command line.
//
// EVERY FIELD IS OPTIONAL. A run that passes no params decodes the zero value
// and walks the subscription the graph name names.
type Params struct {
	// SubscriptionID overrides which subscription this collect walks. It is
	// for the person whose graph name names a graph by some other convention;
	// ordinarily the graph name IS the subscription.
	SubscriptionID string `json:"subscription_id,omitempty"`
	// MaxConcurrency bounds how many of this collector's per-service walks run
	// at once. Zero means the built-in degree.
	MaxConcurrency int `json:"max_concurrency,omitempty"`
}

// Collector is the Azure collector. Its two seams — the credential builder and
// the subcollector builder — are unexported fields left nil in the shipped
// binary and set by tests, so a test drives the whole walk without a
// subscription, and no test hook is reachable from the program a person runs.
type Collector struct {
	newCredential    func(ctx context.Context) (azcore.TokenCredential, error)
	buildSubs        func(cred azcore.TokenCredential, subscriptionID string) []subCollector
	concurrencyFloor int
}

// New returns the Azure collector the program runs.
func New() *Collector { return &Collector{} }

// Walk enumerates the subscription and returns everything it found together
// with the completeness assertion for this run.
//
// THE ASSERTION IS THE POINT OF THE ERROR HANDLING BELOW. A failure that stops
// the walk from starting at all — no usable credential — is a walk
// that produced nothing and is returned as an ERROR, which the program turns
// into a refused collect that writes nothing. A failure INSIDE the walk leaves
// real resources gathered, so it returns them with an INCOMPLETE assertion
// naming what failed. The one outcome that must never happen is a partial walk
// asserting completeness.
//
// THE FOREIGN-CONTEXT BLOCK IS NAMED `_` DELIBERATELY. This collector's
// declaration names no foreign graph, so the block it receives is empty on
// every call. The parameter stays in the signature because the
// collectorclient.Collector interface requires it.
func (c *Collector) Walk(ctx context.Context, id string, params Params, _ collectorclient.ForeignContext) (collectorclient.Result, error) {
	subscriptionID := resolveSubscriptionID(id, params)

	cred, err := c.credential(ctx)
	if err != nil {
		return collectorclient.Result{}, err
	}

	subs := c.subCollectors(cred, subscriptionID)
	outcome := runSubCollectors(ctx, subs, c.concurrency(params))

	// The resolvers run over the merged walk, after the fan-out has joined:
	// every input they read is a node or edge this walk already produced, so
	// they cost no further round trips and none of them can fail.
	outcome = runResolvers(outcome)

	result := collectorclient.Result{
		Nodes: nodesOf(dedupeResources(outcome.resources)),
		Edges: edgesOf(dedupeEdges(outcome.edges)),
	}
	if reason := outcome.incompleteReason(); reason != "" {
		result.Complete = collectorclient.Incomplete(reason)
		return result, nil
	}
	result.Complete = collectorclient.Complete()
	return result, nil
}

// resolveSubscriptionID returns the subscription this collect walks: params'
// subscription_id when it is set, else the graph name the program was given.
func resolveSubscriptionID(id string, params Params) string {
	if params.SubscriptionID != "" {
		return params.SubscriptionID
	}
	return id
}

// credential builds the Azure credential chain, or returns the test seam's.
//
// THE FAILURE NAMES THE CHAIN. A missing credential is the single most common
// way an install is wrong, and azidentity's own error names the arms it tried;
// wrapping it with the chain's name and the fact that this collector supplies
// nothing itself is what turns "DefaultAzureCredential: failed to acquire a
// token" into something a person can act on in the environment they run it in.
func (c *Collector) credential(ctx context.Context) (azcore.TokenCredential, error) {
	if c.newCredential != nil {
		return c.newCredential(ctx)
	}
	cred, err := azidentity.NewDefaultAzureCredential(&azidentity.DefaultAzureCredentialOptions{ClientOptions: sdktls.Azure()})
	if err != nil {
		return nil, wrapCredentialError(err)
	}
	return cred, nil
}

// wrapCredentialError turns the SDK's own credential failure into one an
// operator can act on.
//
// IT IS A FUNCTION RATHER THAN AN INLINE WRAP because the branch that reaches
// it is not reachable from a test: azidentity's chain constructor succeeds on a
// machine with no Azure configuration at all and defers its failure to the
// token request, so a test asserting this wording through Collector.credential
// asserts nothing and silently degrades into an `if err != nil` that never
// fires. Taking the cause as an argument makes the wording testable
// unconditionally, which is the only way this requirement is observed.
//
// WHAT IT ADDS TO THE CAUSE, and each part earns its place: the CHAIN it tried,
// because the SDK's message names arms an operator has never heard of; that
// this collector supplies no credential of its own, because the first guess is
// always that the knowledge client passes one; and WHERE the fix is: the
// environment the program runs in, or the sign-in of the Azure tool the chain
// shells out to.
func wrapCredentialError(cause error) error {
	return fmt.Errorf(
		"azure collector: no usable credential in the Azure default credential chain "+
			"(environment, workload identity, managed identity, Azure CLI, Azure Developer CLI, Azure PowerShell); "+
			"this collector reads credentials only from that chain, and the chain reads the environment this "+
			"program runs in and the sign-in of those tools, so the fix is in that environment or that sign-in: %w", cause)
}

// subCollectors returns the walk's subcollectors, or the test seam's.
func (c *Collector) subCollectors(cred azcore.TokenCredential, subscriptionID string) []subCollector {
	if c.buildSubs != nil {
		return c.buildSubs(cred, subscriptionID)
	}
	return buildSubCollectors(cred, subscriptionID)
}

// concurrency resolves the fan-out degree: the caller's, then the collector's
// own floor, then the built-in default.
func (c *Collector) concurrency(params Params) int {
	if params.MaxConcurrency > 0 {
		return params.MaxConcurrency
	}
	if c.concurrencyFloor > 0 {
		return c.concurrencyFloor
	}
	return defaultConcurrency
}

// nodesOf converts walked resources into collectorclient nodes.
func nodesOf(rs []resource) []collectorclient.Node {
	out := make([]collectorclient.Node, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.node())
	}
	return out
}

// edgesOf converts walked edges into collectorclient edges.
func edgesOf(es []edge) []collectorclient.Edge {
	out := make([]collectorclient.Edge, 0, len(es))
	for _, e := range es {
		out = append(out, e.contractEdge())
	}
	return out
}
