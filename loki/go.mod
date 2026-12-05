module github.com/fulminate-io/knowledge-contrib/loki

go 1.26.4

toolchain go1.27.4

// Dependency-purity lock: this module is a CONTRIB COLLECTOR. It requires the
// shared collector client module and nothing else of ours — not the root
// contract module, not cmd/knowledge, not cmd/knowledge-server. The collector
// service's messages are the collector client module's own generated bindings,
// and the client's own implementation of the service lives under
// cmd/knowledge/internal, which the toolchain refuses to import from here.
// census_test.go asserts that by parsing this module's own sources, because a
// workspace build resolves such an import happily.
//
// The collector client module arrives by a `require` AND a
// `replace ../common/collectorclient`. The bare workspace-resolved import builds
// but cannot be tidied and writes no go.sum, and the CI cache family names this
// module's go.sum by explicit path. The common correlation module is consumed
// the same way, through `../common/correlation`: it is NOT a sibling collector
// but shared code every logs collector requires, and it imports nothing under
// our own module root except the collector client module.
//
// github.com/klauspost/compress is a NON-TEST dependency and is forced: a
// log-chunk's Content is a zstd frame, and Go's standard library carries no
// usable zstd (internal/zstd is decode-only and importable only inside std).
// It is pinned at v1.20.2 to match the client module the parity target is
// measured against.
require (
	github.com/fulminate-io/knowledge-contrib/common/collectorclient v0.0.0
	github.com/fulminate-io/knowledge-contrib/common/correlation v0.0.0
	github.com/klauspost/compress v1.20.2
)

require google.golang.org/protobuf v1.36.12

require (
	connectrpc.com/connect v1.19.2 // indirect
	go.uber.org/goleak v1.3.0 // indirect
)

replace github.com/fulminate-io/knowledge-contrib/common/collectorclient => ../common/collectorclient

replace github.com/fulminate-io/knowledge-contrib/common/correlation => ../common/correlation
