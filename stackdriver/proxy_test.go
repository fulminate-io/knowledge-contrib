// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// proxy_test.go — the cloud-linked emission: proxy nodes, EMITTED_BY edges and
// CORRELATES_WITH edges, each asserted against the resolutions and correlations
// the module HOLDS rather than against how they arrived.
//
// HOW THEY ARRIVE IS THE ONE THING THESE ARMS DO NOT COVER. The resolutions come
// from the operator's cloud graph, which a collector process cannot read; they
// reach the module as declared foreign-graph context on the collect input, and
// the framework's Walk signature at this tree carries no such block. So the
// EMISSION is proven here and the production ROUTE is not — see
// pending_test.go, which names what is missing rather than standing in for it.

// TestProxyNodeIsDeduplicatedAndCarriesTheSharedIDConvention covers the id
// convention (which is the knowledge client's and the server's, so a proxy
// emitted here is the same node either of them would build) and the dedup.
func TestTheProxyNodeIsDeduplicatedAndCarriesTheSharedIDConvention(t *testing.T) {
	// TWO DIFFERENT LABELS resolving to ONE cloud resource.
	resolutions := []resolvedProxyEntry{
		{LabelKey: "service", LabelValue: "api", Account: "acct-1", ResourceID: "res-1"},
		{LabelKey: "namespace", LabelValue: "prod", Account: "acct-1", ResourceID: "res-1"},
	}
	nodes, edges, err := materializeProxies(resolutions)
	if err != nil {
		t.Fatalf("materializing: %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("two resolutions to one resource emitted %d proxy nodes, want 1", len(nodes))
	}
	if len(edges) != 2 {
		t.Fatalf("two resolutions emitted %d EMITTED_BY edges, want 2", len(edges))
	}

	p := nodes[0]
	if p.ID != "proxy:cloud:acct-1:res-1" {
		t.Errorf("proxy id = %q, want proxy:cloud:acct-1:res-1", p.ID)
	}
	if p.Source != "proxy:cloud:acct-1" {
		t.Errorf("proxy source = %q", p.Source)
	}
	if p.Type != nodeTypeProxy {
		t.Errorf("proxy type = %q, want %q", p.Type, nodeTypeProxy)
	}
	for k, want := range map[string]string{
		"foreign_graph": "cloud",
		"foreign_id":    "res-1",
		"account":       "acct-1",
		"foreign_type":  nodeTypeLogLabel,
	} {
		if p.Metadata[k] != want {
			t.Errorf("proxy metadata %s = %q, want %q", k, p.Metadata[k], want)
		}
	}
	if p.SymbolName != "service=api" {
		t.Errorf("proxy SymbolName = %q, want the first resolution's label", p.SymbolName)
	}
	if p.Description != "cloud proxy for log label service=api (resolved to acct-1/res-1)" {
		t.Errorf("proxy Description = %q", p.Description)
	}

	// SAME-RUN CONTROL: distinct targets produce distinct nodes, so the dedup
	// above is a dedup rather than a cap.
	distinct, _, err := materializeProxies([]resolvedProxyEntry{
		{LabelKey: "service", LabelValue: "api", Account: "acct-1", ResourceID: "res-1"},
		{LabelKey: "service", LabelValue: "worker", Account: "acct-1", ResourceID: "res-2"},
	})
	if err != nil {
		t.Fatalf("materializing the control: %v", err)
	}
	if len(distinct) != 2 {
		t.Fatalf("two resolutions to two resources emitted %d proxy nodes, want 2", len(distinct))
	}
}

// TestAResolutionMissingItsIdentifiersIsRefused is the bad-input arm: a proxy
// whose id names no resource must not be emitted looking exactly like one that
// does.
func TestAResolutionMissingItsIdentifiersIsRefused(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   resolvedProxyEntry
	}{
		{name: "no account", in: resolvedProxyEntry{LabelKey: "service", LabelValue: "api", ResourceID: "r"}},
		{name: "no resource", in: resolvedProxyEntry{LabelKey: "service", LabelValue: "api", Account: "a"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := materializeProxies([]resolvedProxyEntry{tc.in})
			if err == nil {
				t.Fatalf("an incomplete resolution was accepted")
			}
			if !strings.Contains(err.Error(), "service=api") {
				t.Errorf("the refusal does not name the label it came from: %v", err)
			}
		})
	}
}
