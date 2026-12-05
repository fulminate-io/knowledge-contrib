# knowledge-contrib

The published source of the ready-made knowledge collectors, and the protobuf
file of the collector service they call.

A knowledge collector is a program run by hand or from a scheduler. It
registers its graph type with the knowledge client on the same machine, walks
its source, sends what it read as one collection over the client's collector
service, and exits.

## What is here

<!-- BEGIN GENERATED: modules -->
- [`aws`](aws/)
- [`azure`](azure/)
- [`bitbucket-pipelines`](bitbucket-pipelines/)
- [`cloudwatch`](cloudwatch/)
- [`gcp`](gcp/)
- [`github-actions`](github-actions/)
- [`gitlab-ci`](gitlab-ci/)
- [`hubspot`](hubspot/)
- [`k8s-logs`](k8s-logs/)
- [`k8s`](k8s/)
- [`loki`](loki/)
- [`notion`](notion/)
- [`slack`](slack/)
- [`stackdriver`](stackdriver/)
<!-- END GENERATED: modules -->

Each collector's directory carries its own README: what it collects, the
environment and params it reads, and how it is run.

`proto/knowledge/v1/collector.proto` is the collector service: `Register`,
`BeginCollect`, `SendRows` and `FinishCollect`. A collector in any language is
written against a client generated from that file alone, with `buf generate`,
`protoc` or a runtime descriptor; pass your own import path for the generated
code. The Go collectors here share one such client, `common/collectorclient`.

## Getting a collector

The programs are published at `https://fulminate.io/releases/collectors/<tag>/`
for linux-amd64, linux-arm64 and darwin-arm64: one archive per collector per
platform, named `knowledge-collector-<collector>-<os>-<arch>.tar.gz` and holding
a single binary called `knowledge-collector-<collector>`, with `index.json` and
a signed `checksums.txt` beside them. Building from source is equally
supported: each collector is its own Go module, built with `go build` in its
directory.

## Releases

Each release is cut on the same tag as the knowledge client release, so a client
version and a collector version pair by tag. The release on this repository
carries `collector.proto` and its `checksums.txt` (SHA-512 rows) with its
ML-DSA-87 signature, `checksums.txt.sig`.

## License

Apache-2.0. See `LICENSE`.
