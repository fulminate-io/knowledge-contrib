module github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines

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
//
// There is no provider SDK here: the provider is read through the hand-written
// REST v2.0 client in internal/bbclient. gopkg.in/yaml.v3 parses a repository's
// bitbucket-pipelines.yml.
require (
	github.com/fulminate-io/knowledge-contrib/common/collectorclient v0.0.0
	github.com/google/go-cmp v0.7.0
	gopkg.in/yaml.v3 v3.0.1
)

require (
	golang.org/x/mod v0.41.0
	google.golang.org/protobuf v1.36.12
)

require (
	connectrpc.com/connect v1.19.2 // indirect
	github.com/kr/text v0.2.0 // indirect
	go.uber.org/goleak v1.3.0 // indirect
)

replace github.com/fulminate-io/knowledge-contrib/common/collectorclient => ../common/collectorclient
