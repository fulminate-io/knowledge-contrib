// SPDX-License-Identifier: Apache-2.0

// Command k8s-logs is the Kubernetes pod-and-container log collector. Run
// against a knowledge client, it registers its graph type and sends one
// collection of a log graph of streams, Drain-clustered templates, compressed
// chunks and shared label nodes, read through the standard kubeconfig or
// in-cluster credentials, then exits.
//
// # Architecture rationale (a module of its own)
//
// A collector is a separate PROGRAM, which means it is a separate main package
// with its own dependency closure. It is desirable independently: this
// collector pulls in the whole Kubernetes client library, and that dependency
// is the reason the client module is excluded from the repository's
// static-analysis matrix today — the analyzer's memory goes from under two
// gigabytes to nearly eight on those packages. Every collector that moves out
// takes its SDK with it.
package main

import (
	"os"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/k8s-logs/internal/k8slogs"
)

func main() {
	os.Exit(collectorclient.Main(collectorclient.Spec{Name: "k8s-logs", Summary: "Kubernetes pod log graphs"}, &k8slogs.Collector{}))
}
