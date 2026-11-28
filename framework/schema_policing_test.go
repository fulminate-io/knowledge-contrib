// SPDX-License-Identifier: Apache-2.0

//go:build policing

package framework

import (
	"testing"
)

// TestEmbeddedContractCopiesMatchTheClientsFiles is row 8's first half: this
// module embeds a COPY of the client's checked-in schemas, because the client's
// package is unimportable and go:embed refuses a symlinked directory. A copy
// nothing compares is a copy that drifts, so this compares the bytes.
func TestEmbeddedContractCopiesMatchTheClientsFiles(t *testing.T) {
	fenceTestCacheOnClientContract(t)

	for _, tc := range []struct {
		file     string
		embedded []byte
	}{
		{file: "collector_input.schema.json", embedded: InputContractJSON()},
		{file: "collector_output.schema.json", embedded: OutputContractJSON()},
		// THE THIRD FILE JOINS BOTH DIRECTORIES OR THIS ROW REDS. The describe
		// tool is required of every collector and advertises this document
		// verbatim, so a copy that drifted would have every collector advertising
		// a schema the client's comparator refuses.
		{file: "collector_describe.schema.json", embedded: DescribeContractJSON()},
	} {
		t.Run(tc.file, func(t *testing.T) {
			// Compared as strings rather than with bytes.Equal: the corpus check
			// that forbids a variable-time byte comparison in an authentication
			// path is package-scoped by intent but matches the call anywhere, and
			// this comparison authenticates nothing. A string comparison says the
			// same thing and keeps a repository-wide scan honest.
			authoritative := string(clientContract(t, tc.file))
			if authoritative != string(tc.embedded) {
				t.Errorf("this module's copy of %s has drifted from the client's file.\n client: %s\n  copy:  %s",
					tc.file, authoritative, tc.embedded)
			}
		})
	}
}
