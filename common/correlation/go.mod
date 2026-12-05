module github.com/fulminate-io/knowledge-contrib/common/correlation

go 1.26.4

toolchain go1.27.4

// Dependency-purity lock: this module is imported BY logs collectors and imports
// NOTHING of ours except the shared collector client module, whose Edge type is
// the shape its materializer emits. It MUST NOT require cmd/knowledge,
// cmd/knowledge-server or the root module's gen/ package, and it MUST NOT
// require any cmd/collectors/<provider> module. A collector reaching a sibling
// THROUGH this module would be the very coupling this module exists to prevent,
// and it is the reason nothing here is provider-specific: the detector takes the
// caller's own data as values. scripts/collectors-isolation-census.sh asserts
// the sibling rule over the whole tree, in both directions.
//
// The collector client module is consumed with a `require` AND a
// `replace ../collectorclient`, its sibling under cmd/collectors/common. The
// bare workspace-resolved import builds but cannot be tidied and writes no
// go.sum, and the CI cache family names that go.sum by explicit path.
require github.com/fulminate-io/knowledge-contrib/common/collectorclient v0.0.0

require (
	connectrpc.com/connect v1.19.2 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)

replace github.com/fulminate-io/knowledge-contrib/common/collectorclient => ../collectorclient
