// SPDX-License-Identifier: Apache-2.0

package k8slogs

// The families this collector's registration asks context from. Each is the
// graph type a provider collector registers, which is also the graph family its
// nodes land in.
const (
	familyAWS   = "aws"
	familyAzure = "azure"
	familyGCP   = "gcp"
	familyK8s   = "k8s"
)

// cloudProviderFamilies are the graph types whose resources a Kubernetes log
// stream can correlate against, in sorted order: describedForeignContext asks
// each of them for context.
func cloudProviderFamilies() []string {
	return []string{familyAWS, familyAzure, familyGCP, familyK8s}
}
