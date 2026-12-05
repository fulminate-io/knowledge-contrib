# loki collector

A knowledge collector for [Grafana Loki](https://grafana.com/oss/loki/). It is a
program you run by hand or from a scheduler: it registers its graph type with a
running knowledge client, reads a window of logs over Loki's HTTP API, sends a
log graph of them as one collection — the recurring message patterns, the label
sets that produced them, the compressed entries themselves, and the shared
labels that join them — and exits.

It talks to Loki, with the credentials in its environment, and to the knowledge
client, and to nothing else.

## Running it

```bash
export LOKI_BEARER_TOKEN=...                      # or any of the Loki variables below
export KNOWLEDGE_CLIENT_URL=http://127.0.0.1:15023
export KNOWLEDGE_COLLECTOR_TOKEN=...              # the graph's token, from Fulminate Desktop
knowledge-collector-loki --graph-name prod-checkout-logs --params '{
  "address": "http://localhost:3100",
  "start": "2026-09-07T12:00:00Z",
  "end": "2026-09-07T13:00:00Z",
  "selector": "{app=\"checkout\"}",
  "severity_min": "WARN"
}'
```

| Flag | Variable | What it is |
|---|---|---|
| `--client-url URL` | `KNOWLEDGE_CLIENT_URL` | the knowledge client's address on this machine: a loopback address (127.0.0.0/8, ::1) or localhost, with no user or password (required) |
| `--token-file PATH` or `--token TOKEN` | `KNOWLEDGE_COLLECTOR_TOKEN` | the graph's token; `--token` is visible to other processes on the machine |
| `--graph-name NAME` | | the graph inside the type this collection is of (required) |
| `--graph-type NAME` | | the graph type to register and collect into (default `loki`) |
| `--params JSON` or `--params-file PATH` | | the params below, as one JSON object |
| `--embeddable` | | register the graph as embeddable; this collector suggests it |
| `--settings-file PATH` | | register these settings (protobuf JSON) in place of the collector's own |
| `--print-settings` | | print the settings a run would register, and exit |
| `--version`, `--describe-summary`, `--help` | | print and exit |

The first run with no graph token registers the graph type and exits 2: the
token is provided once, by Fulminate Desktop's Collectors page. The exit status
is 0 when the collection was accepted, 1 when it was refused or the walk
failed, and 2 when a setting is missing or malformed, named on stderr.

The graph name is stable across windows: collecting a second window into the
same graph updates it rather than creating another.

## Params

| Param | Required | What it is |
|---|---|---|
| `address` | yes | The Loki endpoint, as an absolute `http` or `https` URL. An address carrying a user or password is refused: set `LOKI_USERNAME` and `LOKI_PASSWORD` instead. |
| `start`, `end` | yes | The collect window, as RFC 3339 timestamps. |
| `selector` | no | A LogQL stream selector, braces included. When empty it is built from `source` and `field_filters`, and failing those it selects every stream carrying a `namespace` label. |
| `source` | no | A namespace, used only when `selector` is empty. |
| `field_filters` | no | Exact-match label filters, used only when `selector` is empty. The names `service`, `host`, `namespace`, `pod` and `container` map to Loki's own label names. |
| `text_filter` | no | Keep only entries whose message contains this text, case-insensitively. |
| `severity_min` | no | Keep only entries at or above this level: `TRACE`, `DEBUG`, `INFO`, `WARN`, `ERROR` or `CRITICAL`. |
| `raw_query` | no | LogQL appended to the built query verbatim. |

A key the collector does not take is refused by name.

The **endpoint address is a param**, not an environment variable. `LOKI_ADDR`
is deliberately not read: a collect names which Loki it is reading from, so the
address belongs beside the query.

## The Loki environment

Everything else comes from the environment the program runs in, using the same
variable names [logcli](https://grafana.com/docs/loki/latest/query/logcli/)
reads, so a Loki you can already query from your shell needs no new
configuration.

| Variable | What it does |
|---|---|
| `LOKI_USERNAME`, `LOKI_PASSWORD` | Basic authentication. Both or neither: one without the other is refused rather than sent as an empty password. |
| `LOKI_BEARER_TOKEN` | A bearer token, sent as `Bearer <token>`. |
| `LOKI_BEARER_TOKEN_FILE` | A file holding that token. Setting both spellings is refused. |
| `LOKI_AUTH_HEADER` | The header the bearer token goes into. Defaults to `Authorization`. |
| `LOKI_ORG_ID` | The tenant, sent as `X-Scope-OrgID`. |
| `LOKI_CA_CERT_PATH` | A certificate authority bundle to verify the endpoint against. |
| `LOKI_TLS_SKIP_VERIFY` | Skip certificate verification. A boolean. |
| `LOKI_CLIENT_CERT_PATH`, `LOKI_CLIENT_KEY_PATH` | A client certificate and its key. Both or neither. |
| `LOKI_HTTP_PROXY_URL` | Send every request through this proxy. |
| `LOKI_ENV_PROXY` | Honor the standard `HTTP_PROXY` family instead. A boolean. |
| `LOKI_HTTP_COMPRESSION` | Ask Loki for compressed responses. A boolean. |
| `LOKI_NO_CACHE` | Send `Cache-Control: no-cache`. A boolean. |
| `LOKI_QUERY_TAGS` | Sent as `X-Query-Tags`, for Loki's own query attribution. |
| `LOKI_CLIENT_RETRIES` | How many times to retry a transport failure or a 5xx. Defaults to none. A 4xx is never retried. |
| `LOKI_CLIENT_MIN_BACKOFF`, `LOKI_CLIENT_MAX_BACKOFF` | The retry backoff, doubling from one to the other. Go durations, such as `500ms`. Default `500ms` and `5s`. |

A value that is not what its variable expects is an error naming the variable
and the value. Nothing is coerced: `LOKI_TLS_SKIP_VERIFY=yes` is refused rather
than read as false, and `LOKI_BEARER_TOKEN=` (set and empty) is refused rather
than read as no token at all; unset a variable to leave it out.

`SSL_CERT_FILE` and `SSL_CERT_DIR` are read by Go's own certificate verification
on Linux and the BSDs: a Loki endpoint is usually one you host yourself, often
behind a private certificate authority.

## What the window bounds

The window is the only throttle. There is no entry cap and no size cap: the
collector pages backwards through the window until it is exhausted and sends
everything it read.

One case cannot be read whole, and the collector says so rather than pretending
otherwise. Loki's range query has no cursor, so paging works by moving the end
of the window below the oldest entry returned. If a full page of 5000 entries
all carry the same timestamp, moving below it would step over any further
entries at that instant, and nothing narrower can reach them. The walk stops
there and the collection is incomplete, naming the instant; collecting that
instant as its own window reads the rest. An incomplete collection removes
nothing from the graph.

Severity is read from each log line, not from Loki: a level in a JSON body wins
over one in the message text, which wins over one in the stream's labels. That
is why `severity_min` is applied after the entries arrive rather than pushed
into the query.

## What it produces

| Node | What it is |
|---|---|
| `log-template` | A clustered message pattern, with the variable parts replaced by `<*>`. Carries the pattern, the highest severity observed, the match count and the time range. |
| `log-stream` | One distinct label set. Its id is a hash of the whole label set, so the same source keeps the same node between collections. |
| `log-chunk` | A compressed block of entries sharing one stream, one template and one five-minute window. Its `content` is the standard base64 of a zstd frame, and its `content_encoding` metadata says so (`base64+zstd`): decode the base64, then decompress. |
| `log-label` | One shared `key=value` pair, hoisted out so streams that share it point at one node. |
| `proxy` | A cloud resource a label resolved to, from the context below. |

| Edge | From | To |
|---|---|---|
| `HAS_LABEL` | a stream | one of its labels |
| `BELONGS_TO` | a chunk | its stream |
| `CONTAINS` | a template | a chunk of its entries |
| `EMITTED_BY` | a label | a cloud proxy |
| `CORRELATES_WITH` | a template | a template |

The node and edge types it registers are closed: a row of another type is
refused by the client. This collector writes no summary.

## The context it asks for

The collector holds no cloud session and never queries one. Its registration
asks the client for slices of three other graph types, `aws`, `azure` and
`k8s`: their `cloud-resource` nodes with `id`, `symbol_name` and the `name` and
`service` metadata keys, and the `from_id` / `to_id` of their edges. The client
answers with what it holds of each when the collection begins.

All three serve **EMITTED_BY** and confirmed **CORRELATES_WITH**. A log stream's
service-identifying label is resolved to a cloud resource by NAME, and the three
values a resource can be matched under are its `symbol_name` and its `name` and
`service` metadata keys — which is exactly what the slices carry. The edges are
what CONFIRM a temporal correlation between two templates; without them this
collector resolves labels and confirms nothing. `cloud-resource` is the one node
type each of those inventory collectors emits.

**`gcp` is deliberately absent.** The gcp collector emits its resource type AS
the node type — forty-nine `gcp:<service>:<kind>` values plus a `gcp-cidr-block`
sentinel — and a declaration selects a type only by naming it exactly. The
family waits for an explicit family-level selector rather than a forty-nine-entry
list or a key that selects nothing.

**A family with no graph on this machine is answered empty.** If you run no
azure collector, say, the `azure` slice arrives with no graphs, the collection
proceeds, and the links that would have come from Azure resources are simply
absent. To ask for fewer families, print the settings with
`--print-settings > settings.json`, delete the families you do not want from
its `context`, and run with `--settings-file settings.json`.

## Linking log labels to cloud resources

A label resolves to a cloud resource when all of this holds.

- The label is **low cardinality** for this collect. A label naming a pod or a
  container names an instance, and the cloud graph holds services.
- Its key is one of `service`, `namespace`, `deployment` or `app`, and its value
  is not empty.
- Some context node **is** named that value, exactly. A node is named by its
  symbol name, its `name` metadata or its `service` metadata, in that order.
  Matching on more than one of them is not matching more than once.
- **The first graph carrying such a node wins**, and the first such node within
  it. Its graph name is the account the proxy is stamped with, and the node's id
  is the resource.

Two streams naming one service resolve once, so one resource is one proxy node
with an edge from each label. A label matching nothing is skipped. With an
empty context nothing resolves, and none of the three is emitted.

## Correlating errors across services

Two services logging errors at the same moment is a coincidence until something
says their resources are actually connected. The collector pairs error templates
owned by different services whose time ranges overlap, and emits an edge only
for a pair the **context's own edges** connect.

Only templates at `ERROR` or above are paired, and two resources in different
accounts are never connected: the edges are within one graph by the context's
shape. The detection and the edge itself come from a module every knowledge logs
collector shares, so the edge one collector writes is the edge the others write.

## Building it

```
go build ./cmd/collectors/loki
```

The module requires the shared collector client module, the common correlation
module and a compression library, and nothing else of the knowledge tree. A
test asserts that.
