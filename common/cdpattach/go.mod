module github.com/fulminate-io/knowledge-contrib/common/cdpattach

go 1.26.4

toolchain go1.27.4

// Dependency-purity lock: this module is imported BY the collectors that read
// through the user's own running Chrome. Its non-test code imports nothing of
// ours; its tests import the collector client module's collectortest package
// for the goroutine-leak gate. It MUST NOT require cmd/knowledge,
// cmd/knowledge-server, the root module or any cmd/collectors/<provider> or
// cmd/collectors-internal/<provider> module.
//
// github.com/gobwas/ws is the one third-party require: the websocket client the
// DevTools connection rides.
require (
	github.com/fulminate-io/knowledge-contrib/common/collectorclient v0.0.0
	github.com/gobwas/ws v1.5.0
)

require (
	connectrpc.com/connect v1.19.2 // indirect
	github.com/gobwas/httphead v0.1.0 // indirect
	go.uber.org/goleak v1.3.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)

replace github.com/fulminate-io/knowledge-contrib/common/collectorclient => ../collectorclient
