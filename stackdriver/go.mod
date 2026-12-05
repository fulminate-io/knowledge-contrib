module github.com/fulminate-io/knowledge-contrib/stackdriver

go 1.26.4

toolchain go1.27.4

// Dependency-purity lock: this module requires the Cloud Logging read client,
// the compressor the log-chunk payload format is defined in, and the shared
// collector client module. It MUST NOT require cmd/knowledge,
// cmd/knowledge-server or the root module's gen/ package — the collector
// service's messages are the collector client module's own generated bindings,
// and the client's half of the service lives under cmd/knowledge/internal, which
// the toolchain refuses to import from here.
// cmd/collectors/stackdriver/census_test.go asserts all three refusals and the
// collector client module's admission, in both directions.
//
// The collector client module is consumed with a `require` AND a
// `replace ../common/collectorclient`. The bare workspace-resolved import builds
// but cannot be tidied and writes no go.sum, and the CI cache family names that
// go.sum by explicit path. The common correlation module is consumed the same
// way, through `../common/correlation`: it is NOT a sibling collector but shared
// code every logs collector requires, and it imports nothing under our own
// module root except the collector client module.
//
// ONE OF THE DIRECT REQUIRES IS THE SUITE'S RATHER THAN THE BINARY'S: the
// monitored-resource proto is the type a recorded Cloud Logging entry's Resource
// field carries, and no non-test file names it.
require (
	cloud.google.com/go/logging v1.15.0
	github.com/fulminate-io/knowledge-contrib/common/collectorclient v0.0.0
	github.com/fulminate-io/knowledge-contrib/common/correlation v0.0.0
	github.com/klauspost/compress v1.20.2
	google.golang.org/api v0.275.0
	google.golang.org/genproto/googleapis/api v0.0.0-20260526163538-3dc84a4a5aaa
	google.golang.org/protobuf v1.36.12
)

require (
	cloud.google.com/go v0.123.0 // indirect
	cloud.google.com/go/auth v0.20.0 // indirect
	cloud.google.com/go/auth/oauth2adapt v0.2.8 // indirect
	cloud.google.com/go/compute/metadata v0.9.0 // indirect
	cloud.google.com/go/iam v1.8.0 // indirect
	cloud.google.com/go/longrunning v0.9.0 // indirect
	connectrpc.com/connect v1.19.2 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/felixge/httpsnoop v1.0.4 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/google/s2a-go v0.1.9 // indirect
	github.com/googleapis/enterprise-certificate-proxy v0.3.14 // indirect
	github.com/googleapis/gax-go/v2 v2.21.0 // indirect
	go.opentelemetry.io/auto/sdk v1.2.1 // indirect
	go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc v0.67.0 // indirect
	go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp v0.67.0 // indirect
	go.opentelemetry.io/otel v1.47.0 // indirect
	go.opentelemetry.io/otel/log v1.47.0 // indirect
	go.opentelemetry.io/otel/metric v1.47.0 // indirect
	go.opentelemetry.io/otel/trace v1.47.0 // indirect
	go.uber.org/goleak v1.3.0 // indirect
	golang.org/x/crypto v0.58.1-0.20261009181718-2f1f834330b2 // indirect
	golang.org/x/net v0.62.0 // indirect
	golang.org/x/oauth2 v0.36.0 // indirect
	golang.org/x/sync v0.24.0 // indirect
	golang.org/x/sys v0.49.0 // indirect
	golang.org/x/text v0.43.0 // indirect
	golang.org/x/time v0.15.0 // indirect
	google.golang.org/genproto v0.0.0-20260319201613-d00831a3d3e7 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260526163538-3dc84a4a5aaa // indirect
	google.golang.org/grpc v1.83.2
)

replace github.com/fulminate-io/knowledge-contrib/common/collectorclient => ../common/collectorclient

replace github.com/fulminate-io/knowledge-contrib/common/correlation => ../common/correlation
