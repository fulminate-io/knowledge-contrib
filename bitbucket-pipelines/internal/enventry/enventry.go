// SPDX-License-Identifier: Apache-2.0

// Package enventry declares the ENVIRONMENT NAMES this collector reads, and it
// is the only place in the module that names one.
//
// Declaring the set here lets a test census the module's own source and assert
// that the names it reads and the names it declares are the same set.
//
// THE CLOSURE IS THREE NAMES: the two halves of one credential and one optional
// history depth. This collector reads no file-based credential chain, no proxy
// name, no trust-root name and no home directory.
package enventry

import "slices"

// The two halves of this collector's credential. BOTH ARE REQUIRED TOGETHER: an
// app password without the username it belongs to authenticates nothing, so a
// walk with one of them fails naming both rather than proceeding to be refused
// by the provider.
const (
	// UsernameVariable is the Bitbucket account the app password belongs to.
	UsernameVariable = "BITBUCKET_USERNAME"
	// AppPasswordVariable is the app password itself. It is a credential and its
	// value never reaches a node, a log line, a file or an argv.
	AppPasswordVariable = "BITBUCKET_APP_PASSWORD"
)

// HistoryDepthVariable overrides how many recent pipeline runs are read per
// repository.
//
// IT IS AN ENVIRONMENT SELECTOR AND NOT A COLLECT PARAMETER. Unset means this
// collector's default; set, it must be a positive integer and anything else is
// refused by name.
const HistoryDepthVariable = "BITBUCKET_PIPELINE_HISTORY_DEPTH"

// Names returns every environment variable name this collector reads, in
// consultation order.
//
// THE ORDER IS THE CONSULTATION ORDER, not sorted, because it is the answer to
// "which is read first" as well as to "which ones are read".
func Names() []string {
	return []string{UsernameVariable, AppPasswordVariable, HistoryDepthVariable}
}

// IsDeclared reports whether a name is one this collector reads.
func IsDeclared(name string) bool { return slices.Contains(Names(), name) }
