// SPDX-License-Identifier: Apache-2.0

// Command gitlab-ci is a knowledge collector for GitLab CI/CD. Run against a
// knowledge client, it registers its graph type and sends one collection of the
// CI/CD resources of the GitLab group --graph-name names, then exits.
//
// IT READS AND NEVER WRITES. Every call it makes to GitLab is a list or a get,
// and it holds no operation that could change anything in a group.
//
// IT AUTHENTICATES ONLY FROM ITS ENVIRONMENT: the GitLab token is read from
// GITLAB_TOKEN or GITLAB_PRIVATE_TOKEN, and no flag or param carries one.
package main

import (
	"os"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"

	"github.com/fulminate-io/knowledge-contrib/gitlab-ci/internal/glclients"
	"github.com/fulminate-io/knowledge-contrib/gitlab-ci/internal/walk"
)

func main() {
	os.Exit(collectorclient.Main(collectorclient.Spec{Name: "gitlab-ci", Summary: "GitLab CI pipelines"}, walk.Collector{API: glclients.API}))
}
