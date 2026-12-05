# k8s-logs collector

A knowledge collector for Kubernetes pod and container logs. It is a program
you run by hand or from a scheduler: it registers its graph type with a running
knowledge client, reads the pods you name, turns their container logs into a
log graph, sends it as one collection, and exits. It reads the cluster through
the Kubernetes client library and never by running `kubectl`.

## Running it

```bash
export KUBECONFIG=$HOME/.kube/config              # or run it inside a cluster
export KNOWLEDGE_CLIENT_URL=http://127.0.0.1:15023
export KNOWLEDGE_COLLECTOR_TOKEN=...              # the graph's token, from Fulminate Desktop
knowledge-collector-k8s-logs --graph-name dev-window \
  --params '{"context": "my-cluster", "namespaces": ["dev"], "since": "2026-09-07T10:00:00Z"}'
```

| Flag | Variable | What it is |
|---|---|---|
| `--client-url URL` | `KNOWLEDGE_CLIENT_URL` | the knowledge client's address on this machine: a loopback address (127.0.0.0/8, ::1) or localhost, with no user or password (required) |
| `--token-file PATH` or `--token TOKEN` | `KNOWLEDGE_COLLECTOR_TOKEN` | the graph's token; `--token` is visible to other processes on the machine |
| `--graph-name NAME` | | the graph inside the type this collection is of (required) |
| `--graph-type NAME` | | the graph type to register and collect into (default `k8s-logs`) |
| `--params JSON` or `--params-file PATH` | | the params below, as one JSON object |
| `--embeddable` | | register the graph as embeddable; this collector suggests it |
| `--settings-file PATH` | | register these settings (protobuf JSON) in place of the collector's own |
| `--print-settings` | | print the settings a run would register, and exit |
| `--version`, `--describe-summary`, `--help` | | print and exit |

The first run with no graph token registers the graph type and exits 2: the
token is provided once, by Fulminate Desktop's Collectors page. The exit status
is 0 when the collection was accepted, 1 when it was refused or the walk
failed, and 2 when a setting is missing or malformed, named on stderr.

The graph type is `k8s-logs` and not `k8s`: `k8s` is the Kubernetes inventory
collector's, which models the cluster's objects rather than its logs.

## Credentials

Two sources, in order: the kubeconfig resolved by client-go's own default rules
(`KUBECONFIG`, else `~/.kube/config`), then the in-cluster service account. The
params carry no credential of any kind.

| Where it runs | What it reads |
|---|---|
| Linux, macOS | `HOME`, `KUBECONFIG`, `PATH` |
| Windows | those, plus `HOMEDRIVE`, `HOMEPATH`, `USERPROFILE`, `SYSTEMROOT` |
| Inside a cluster | `KUBERNETES_SERVICE_HOST`, `KUBERNETES_SERVICE_PORT` and the mounted service account |

`PATH` is load-bearing even when your kubeconfig names its auth plugin by
absolute path: the plugin itself runs another binary, and that spawn resolves
through `PATH`.

**`HOME` must be real or absent, never empty.** Leaving `HOME` unset works — a
cloud auth plugin falls back to the password database. Setting it to an empty
directory FAILS, because the plugin then looks for credentials in a home that
has none.

A run in a pod whose service-account credentials fail names the in-cluster
source; a run anywhere else that finds neither source names both.

## Params

Every param is optional except the namespaces. A key the collector does not
take is refused by name.

| Param | Meaning |
| --- | --- |
| `context` | The kubecontext to read. Empty uses the kubeconfig's current context. A context the kubeconfig does not hold is an error naming it, never a fall-through. |
| `namespaces` | The namespaces to read. **Required.** There is no cluster-wide default: at the API an empty namespace means every namespace, so this collector makes you name them. |
| `label_selector` | Narrows the pod list, in the API's own selector syntax. |
| `containers` | Container names to read. Empty reads every container of each pod, **including every init container**. |
| `since` | RFC3339 start of the range, applied server-side. |
| `until` | RFC3339 end of the range, applied client-side: the Kubernetes API has no end bound. |
| `tail_lines` | Read only the last N lines of each container. Unset reads the whole retained log. |
| `limit_bytes` | Stop each container's read after N bytes. Unset reads the whole retained log. |
| `stream` | `all` (the default), `stdout` or `stderr`. The API accepts `tail_lines` only with the combined stream. |
| `chunk_window_seconds` | Chunk bucket width. Zero uses the default of five minutes. |

### Init containers are log sources

A pod's log sources are its regular containers **and** its init containers. On a
service mesh those are long-running sidecars carrying most of the pod's output,
so a collect that enumerated only the regular containers would silently omit
them. This one does not.

### Severity comes from the message, not from the stream

Many container runtimes surface everything a container writes to stderr as
ERROR, whatever the application meant. So the level on each entry is read from
the line's own text — a `level=` field, a bracketed level, a leading level word
— and falls back to INFO. Use the `stream` param to choose which stream you
read; the level still comes from the body.

## What it produces

| Node | What it is |
| --- | --- |
| `log-stream` | One container's log, identified by its labels. Two pods are two streams. |
| `log-template` | A message pattern, clustered from many lines with the variable parts replaced by wildcards. |
| `log-chunk` | A time-bounded, compressed block of the lines that matched one template on one stream. |
| `log-label` | A shared label value, so "every stream in this namespace" is a graph walk. |
| `proxy` | A cloud resource a label resolved to, from the context below. |

| Edge | Direction |
| --- | --- |
| `BELONGS_TO` | chunk to stream |
| `CONTAINS` | template to chunk |
| `HAS_LABEL` | stream to label |
| `EMITTED_BY` | label to proxy |
| `CORRELATES_WITH` | template to template |

A chunk stores each line's timestamp and the tokens at its template's wildcard
positions, compressed. The template recovers the rest of the text, which is what
makes the graph much smaller than the log it came from. A chunk node's `content`
is the standard base64 of that zstd frame, and its `content_encoding` metadata
says so (`base64+zstd`): decode the base64, then decompress.

The registration suggests embedding, keyword-indexes `symbol_name` and
`description` graph-wide, and turns embedding off for `log-chunk`, whose content
is not text. The node and edge types it registers are closed: a row of another
type is refused by the client. This collector writes no summary.

## Completeness and deletion

Every collection says whether the walk enumerated everything it was asked for.
A complete collection lets the client treat rows it did not carry as gone, so
this collector asserts completeness conservatively: complete only when every
container it named was read to the end of the requested window with no bound
engaging, and incomplete the moment a bound cut a stream short, a pod could not
be read, or a line arrived without a parseable timestamp. An incomplete
collection removes nothing.

A namespace that cannot be listed does not fail the run. It is a reason the
walk is incomplete, so the collection carries what WAS read and nothing else is
treated as gone.

## Stability across collections

A stream's identity is a hash of its labels, so a re-collect of an unchanged
source reproduces the same node ids and the graph carries forward rather than
being rebuilt. That is why the label set excludes everything that moves under
the collector: restart counts, timestamps, pod UIDs and the stream a line
arrived on.

The chunk window is aligned to the UTC epoch rather than to the first entry, so
two collections covering overlapping ranges agree about where the bucket
boundaries are.

## Cloud resources

The registration asks the client for every node of four other graph types,
`aws`, `azure`, `gcp` and `k8s`, with `id`, `type` and the `namespace`,
`cluster_name`, `resource_type`, `region` and `provider` metadata keys, and the
`from_id` / `to_id` of their edges. The client answers with what it holds of
each when the collection begins.

This collector matches its streams' namespaces and clusters against those
resources and emits proxy nodes with **EMITTED_BY** edges from the matching
labels, plus **CORRELATES_WITH** edges between error templates in two services
whose resources the context's edges say depend on one another. A temporal
overlap alone is a candidate and never an edge.

**The context is declared, never queried.** The registration says which graphs
and which fields this collector needs; the client reads them out of your own
graphs and answers them when the collection begins. A context that carries
nothing gives nothing, and the run then emits none of the three. That zero is
correct rather than degraded: nothing was dropped and no cloud read failed,
there is simply nothing to resolve against — which is also what the built-in
log pipeline does with no cloud graph attached.

**A family with no graph on this machine is answered empty.** If you run no
gcp collector, say, the `gcp` slice arrives with no graphs, the collection
proceeds, and the links that would have come from Google Cloud resources are
simply absent. To ask for fewer families, print the settings with
`--print-settings > settings.json`, delete the families you do not want from
its `context`, and run with `--settings-file settings.json`.

## Building and testing

```bash
cd cmd/collectors/k8s-logs
go build ./...
go test ./...
```

The tests need no cluster, no network and no knowledge client: pod listing and
log streaming run against an in-test HTTP server through a real client, and the
program tests run the test binary as the collector program against a recording
collector service.
