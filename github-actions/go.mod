module github.com/fulminate-io/knowledge-contrib/github-actions

go 1.26.4

toolchain go1.27.4

// Dependency-purity lock: this module is a collector program. It sends its
// collection through the collector client module and it does NOT speak the
// knowledge wire, so the ONLY thing of ours it may require is that module:
//
//	require  github.com/fulminate-io/knowledge-contrib/common/collectorclient
//	replace  github.com/fulminate-io/knowledge-contrib/common/collectorclient => ../common/collectorclient
//
// It MUST NOT require the root `github.com/fulminate-io/knowledge` contract
// module, cmd/knowledge, or cmd/knowledge-server. The import half of that rule
// enforces itself — Go refuses another module's `internal` outright — but the
// `require` half does not, which is why modpurity_test.go parses this file and
// asserts it. Requiring the client would put the collector back inside the
// binary this project exists to take it out of.
require (
	github.com/fulminate-io/knowledge-contrib/common/collectorclient v0.0.0
	github.com/google/go-cmp v0.7.0
	github.com/google/go-github/v68 v68.0.0
	golang.org/x/oauth2 v0.36.0
)

require golang.org/x/mod v0.41.0

require (
	connectrpc.com/connect v1.19.2 // indirect
	github.com/google/go-querystring v1.1.0 // indirect
	go.uber.org/goleak v1.3.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)

replace github.com/fulminate-io/knowledge-contrib/common/collectorclient => ../common/collectorclient
