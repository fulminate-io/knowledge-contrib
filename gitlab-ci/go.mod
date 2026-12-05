module github.com/fulminate-io/knowledge-contrib/gitlab-ci

go 1.26.4

toolchain go1.27.4

// Dependency-purity lock: the ONLY module of ours this collector requires is
// the collector service client module:
//
//	require  github.com/fulminate-io/knowledge-contrib/common/collectorclient
//	replace  github.com/fulminate-io/knowledge-contrib/common/collectorclient => ../common/collectorclient
//
// It MUST NOT require the root `github.com/fulminate-io/knowledge` contract
// module, cmd/knowledge, or cmd/knowledge-server. modpurity_test.go parses this
// file and asserts that.
require (
	github.com/fulminate-io/knowledge-contrib/common/collectorclient v0.0.0
	github.com/google/go-cmp v0.7.0
	gitlab.com/gitlab-org/api/client-go v1.46.0
	gopkg.in/yaml.v3 v3.0.1
)

require (
	golang.org/x/mod v0.39.0
	google.golang.org/protobuf v1.36.12
)

require (
	connectrpc.com/connect v1.19.2 // indirect
	github.com/google/go-querystring v1.2.0 // indirect
	github.com/hashicorp/go-cleanhttp v0.5.2 // indirect
	github.com/hashicorp/go-retryablehttp v0.7.8 // indirect
	github.com/kr/text v0.2.0 // indirect
	go.uber.org/goleak v1.3.0 // indirect
	golang.org/x/oauth2 v0.35.0 // indirect
	golang.org/x/sys v0.49.0 // indirect
	golang.org/x/time v0.15.0 // indirect
)

replace github.com/fulminate-io/knowledge-contrib/common/collectorclient => ../common/collectorclient
