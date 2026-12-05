// SPDX-License-Identifier: Apache-2.0

// Package enventry declares the ENVIRONMENT NAMES this collector reads, and it
// is the only place in the module that names one.
//
// Declaring the set here lets a test census the module's own source and assert
// that the names it reads and the names it declares are the same set.
//
// THE WHOLE CLOSURE IS THREE NAMES: two spellings of one credential, and one
// selector. This collector reads no file-based credential chain, no proxy name,
// no trust-root name and no home directory.
package enventry

import "slices"

// The two names the token is read from, in the order they are consulted.
//
// TWO NAMES RATHER THAN ONE because both are in wide use: the first is what a
// pipeline and most tooling set, the second is what the provider's own API
// documentation and several clients use. A collector that read only one would
// work on half the machines it runs on and fail on the other half with a
// message about a variable the person had in fact set.
const (
	// PrimaryTokenVariable is consulted first.
	PrimaryTokenVariable = "GITLAB_TOKEN"
	// FallbackTokenVariable is consulted when the primary is unset or empty.
	FallbackTokenVariable = "GITLAB_PRIVATE_TOKEN"
	// BaseURLVariable selects the instance this collector talks to. It is NOT a
	// credential: it names a host.
	BaseURLVariable = "GITLAB_URL"
)

// Names returns every environment variable name this collector reads, in
// consultation order.
//
// THE ORDER IS THE CONSULTATION ORDER, not sorted, because for the two token
// names it is the answer to "which one wins" as well as to "which ones are read".
func Names() []string {
	return []string{PrimaryTokenVariable, FallbackTokenVariable, BaseURLVariable}
}

// TokenNames returns the credential names in consultation order, which is what
// the token resolver walks.
func TokenNames() []string { return []string{PrimaryTokenVariable, FallbackTokenVariable} }

// IsDeclared reports whether a name is one this collector reads.
func IsDeclared(name string) bool { return slices.Contains(Names(), name) }
