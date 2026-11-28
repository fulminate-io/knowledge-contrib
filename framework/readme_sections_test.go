// SPDX-License-Identifier: Apache-2.0

//go:build policing

package framework

import "testing"

// readme_sections_test.go — the README's TEACHING SECTIONS, each read at its own
// heading.
//
// WHY THIS FILE EXISTS, measured rather than supposed. The first version of this
// gate asserted the contract's vocabulary and its numbers, and nothing else: the
// refusal-class list, the declared foreign-graph context, the worked collector,
// the registration rules and the pointer to the client-side guide could each be
// DELETED WHOLE with the module's suite green. They are the sections a collector
// author in another language reads to write a provider at all, and this document
// is the only place they exist, so a silent deletion is the failure this whole
// file guards.
//
// EACH CASE IS SCOPED TO ITS SECTION. An assertion over the whole page passes on
// a corrected sentence that landed under some other heading and on a section
// deleted rather than fixed; the scoped read makes both impossible, and the
// section reader fatals when the heading is gone.
//
// THE PHRASES ARE THE LOAD-BEARING SENTENCES, not keywords. A keyword that also
// occurs in a neighboring paragraph observes the neighbor, not the claim —
// which is exactly how the rule-3 claim in the live file was found to be
// observing rule 1's text.

// TestREADMETeachingSectionsCarryTheirClaims reads each teaching section at its
// heading and requires every claim in it, one subtest per section so a red
// names the section that lost a sentence.
//
// The refusal section's classes are asserted by name, never by count: the
// declaration tool adds classes to the same section, so a count would red on a
// correct edit. The absence half of that section is in readme_absence_test.go.
// The worked collector's served tool name is read from this package's own
// constant and matched backticked, because the bare word is a substring of
// "collector". The completeness section asserts its consequence, not the
// walk_complete token, which survives elsewhere on the page. The client-side
// guide is asserted by its path: a pointer a reader cannot follow is the same as
// no pointer. The declaration section's claims are the ones a port author and
// an operator are wrong without: the tool is required and its absence is a
// refusal, the declaration carries environment names and classes and never a
// value, and embed stays an operator flag whatever the collector suggests.
func TestREADMETeachingSectionsCarryTheirClaims(t *testing.T) {
	doc := readmeDoc(t)
	for _, tc := range []struct {
		heading string
		claims  []claim
	}{
		{heading: "### Every refusal is by name, and nothing is written", claims: []claim{
			{"Dial and handshake", "the class an operator meets first: the command cannot be spawned, or the child dies before the handshake"},
			{"The schema gate", "the class a port author meets first, and the one the two contract documents exist for"},
			{"The declaration", "the class the required declaration tool adds, which a port that serves no declaration will meet"},
			{"The call and its result", "the class a walk's own output is refused under, including an edge naming both graph fields"},
			{"The cross-graph resolution", "the class a cross-graph edge is refused under when its family or endpoint does not resolve"},
			{"The registration record itself", "the class read BEFORE any dial, which is why a hand-edited entry is refused without the collector running"},
		}},
		{heading: "### The declared foreign-graph context arrives from the entry", claims: []claim{
			{"keyed by graph-type name", "the block's shape; a reader who expects a fixed set of fields writes a decoder that drops every registered family"},
			{"present with an empty array", "a declared family whose store held no graph — a fact a collector is entitled to read"},
			{"has no key at all", "and the other absence, a family the entry never declared, which is a different fact from the one above"},
		}},
		{heading: "## A worked collector", claims: []claim{
			{"`" + DefaultToolName + "`", "the served tool the majority shape uses, read from this package's own constant"},
			{"ServeStdio", "the entry point a collector main calls; an example that built a server by hand would teach the thing this module exists to remove"},
			{"signal.NotifyContext", "the context every collector main installs"},
			{"SIGTERM", "the signal a daemon stops a collector with — a cancelled walk that reported a complete enumeration would arm the deletion phase over everything it never reached"},
			{"Most collectors published here serve the default", "the majority tool shape the example mirrors; inverted, it sends a reader to serve a name of their own for no reason"},
		}},
		{heading: "## Registering it is a config entry", claims: []claim{
			{"knowledge collector add", "the command that writes the entry, dialing the collector first; a reader told only about a file edit never learns their provider is checked"},
			{"resolved against the daemon's PATH", "why a bare program name that works in a terminal resolves to nothing under a service manager"},
			{"The project scope beats the user scope", "the precedence, whole and with no per-field merge; inverted, an operator debugs the wrong file"},
		}},
		{heading: "### An incomplete walk says so, and that is what protects the graph", claims: []claim{
			{"deletes the half it never reached", "what asserting completeness for a walk that gave up half way actually does; without it the section reads as bookkeeping"},
		}},
		{heading: "## Where the rest is written", claims: []claim{
			{"docs/guides/tools/custom_collector.md", "the client-side guide's path, which carries the operator's half: the full config reference, the CLI, the transports, the limits"},
		}},
		{heading: "## Declaring what your collector is", claims: []claim{
			{"required", "the tool is required rather than optional; that is the fact a port author most needs"},
			{"refused", "a collector that does not serve it, or serves a bad declaration, is refused by name " +
				"and nothing is written"},
			{"secret", "one of the three environment classes the declaration carries"},
			{"path", "the second class"},
			{"selector", "the third class"},
			{"vocabular", "the node and edge type vocabularies, which the server refuses a collect outside of"},
			{"operator flag", "embed does not come from the declaration"},
			{"defaults OFF", "and it defaults off, which is the spend ruling this paragraph carries"},
			{"never applied", "the collector's suggestion is printed and not acted on"},
			{"names and never their values", "the declaration carries environment names, not values"},
		}},
	} {
		t.Run(tc.heading, func(t *testing.T) {
			if err := checkClaims(readmeSection(t, doc, tc.heading), tc.claims); err != nil {
				t.Error(err)
			}
		})
	}
}
