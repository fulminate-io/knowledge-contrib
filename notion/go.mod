module github.com/fulminate-io/knowledge-contrib/notion

go 1.26.4

toolchain go1.27.4

require (
	github.com/fulminate-io/knowledge-contrib/common/collectorclient v0.0.0
	google.golang.org/protobuf v1.36.12
)

require (
	connectrpc.com/connect v1.19.2 // indirect
	go.uber.org/goleak v1.3.0 // indirect
)

replace github.com/fulminate-io/knowledge-contrib/common/collectorclient => ../common/collectorclient
