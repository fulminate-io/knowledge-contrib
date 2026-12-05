module github.com/fulminate-io/knowledge-contrib/common/collectorclient

go 1.26.4

toolchain go1.27.4

// This module is required by every collector module and requires nothing of
// ours: not the root module, not gen/, not cmd/knowledge. Its Go bindings of
// cmd/collectors/proto/knowledge/v1/collector.proto are generated into
// knowledge/v1 under this module's own import path (buf.gen.collectors.yaml).
//
// A collector module consumes it with a `require` and a
// `replace ../common/collectorclient`.
require (
	connectrpc.com/connect v1.19.2
	go.uber.org/goleak v1.3.0
	google.golang.org/protobuf v1.36.12
)
