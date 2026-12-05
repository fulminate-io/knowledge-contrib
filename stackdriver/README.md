# stackdriver collector

A knowledge collector for Google Cloud Logging (formerly Stackdriver). It is a
program you run by hand or from a scheduler: it registers its graph type with a
running knowledge client, reads a project's log entries, sends them as one
collection of a graph — clustered message templates, label streams, compressed
entry chunks and shared labels — and exits.

Every call it makes to Google is a read, with Application Default Credentials.
Nothing of the knowledge client is compiled into it.

## Running it

```bash
export KNOWLEDGE_CLIENT_URL=http://127.0.0.1:15023
export KNOWLEDGE_COLLECTOR_TOKEN=...              # the graph's token, from Fulminate Desktop
knowledge-collector-stackdriver --graph-name fulminate-services \
  --params '{"project": "fulminate-services", "start": "2026-09-07T12:00:00Z", "severity_min": "WARN"}'
```

| Flag | Variable | What it is |
|---|---|---|
| `--client-url URL` | `KNOWLEDGE_CLIENT_URL` | the knowledge client's address on this machine: a loopback address (127.0.0.0/8, ::1) or localhost, with no user or password (required) |
| `--token-file PATH` or `--token TOKEN` | `KNOWLEDGE_COLLECTOR_TOKEN` | the graph's token; `--token` is visible to other processes on the machine |
| `--graph-name NAME` | | the graph inside the type this collection is of, such as a project name (required) |
| `--graph-type NAME` | | the graph type to register and collect into (default `stackdriver`) |
| `--params JSON` or `--params-file PATH` | | the params below, as one JSON object |
| `--embeddable` | | register the graph as embeddable; this collector suggests it |
| `--settings-file PATH` | | register these settings (protobuf JSON) in place of the collector's own |
| `--print-settings` | | print the settings a run would register, and exit |
| `--version`, `--describe-summary`, `--help` | | print and exit |

The first run with no graph token registers the graph type and exits 2: the
token is provided once, by Fulminate Desktop's Collectors page. The exit status
is 0 when the collection was accepted, 1 when it was refused or the walk
failed, and 2 when a setting is missing or malformed, named on stderr.

## Credentials

Application Default Credentials, and nothing else. There is no service-account
path parameter and no inline credential parameter. ADC looks in three places,
in order:

1. `GOOGLE_APPLICATION_CREDENTIALS`, if set, naming a key file.
2. The gcloud well-known credential file under the home directory.
3. The metadata server, when running on Google infrastructure.

A run that finds none fails, naming Application Default Credentials rather than
blaming the network. A failure to REACH the endpoint reports itself as a
transport failure instead, because the two have different remedies: the proxy
variables (`HTTPS_PROXY`, `NO_PROXY`), the trust roots (`SSL_CERT_FILE`,
`SSL_CERT_DIR`) and the Google endpoint variables are read from the environment
the program runs in, as every other Google client on the machine reads them.

The collector needs read access to the project's logs and nothing more.

## Params

| Param | Meaning |
|---|---|
| `project` | The Google Cloud project to read. Required. |
| `filter` | A Cloud Logging advanced filter expression, appended verbatim. |
| `log_name` | One log to read, short (`stderr`) or fully qualified. |
| `start`, `end` | RFC 3339 bounds. Either may be omitted. |
| `severity_min` | One of TRACE, DEBUG, INFO, WARN, ERROR, CRITICAL. |
| `text_filter` | Keep entries whose message contains this text. |
| `fields` | Exact-match label filters. |
| `max_entries` | Bound on entries read, positive. Omit it to read the whole range. |

A key the collector does not take is refused by name.

Every value except `filter` is sanitized and escaped before it enters the filter
string. `filter` is passed through untouched, because a caller asking for a
native filter expression is asking for exactly that.

**There is no cap.** Omitting `max_entries` reads the whole time range, and a
bound you name is honored at any size with no ceiling above it. The three inputs
are distinct: **absent** (or an explicit `null`) means read everything, a
**positive** value is honored as given, and **zero or negative is refused**,
naming what was sent.

When a bound you set stops the read before the source is exhausted, the
collection says so and is incomplete, and an incomplete collection removes
nothing from the graph. Whether anything remained is measured by looking past
the bound rather than inferred from reaching it.

## What it produces

| Node | Id | Carries |
|---|---|---|
| `log-template` | Hash of the clustered pattern | The pattern, severity, count, first and last seen |
| `log-stream` | Fingerprint of the full label set | Every label, and a fingerprint over the shared ones |
| `log-chunk` | Hash of stream, template and time window | The compressed entries for one five-minute bucket |
| `log-label` | `log-label:key=value` | One shared node per low-cardinality label pair |
| `proxy` | `proxy:cloud:<account>:<resource>` | A pointer to a resource in a cloud graph |

Edges: `HAS_LABEL` from a stream to each shared label, `BELONGS_TO` from a chunk
to its stream, `CONTAINS` from a template to its chunks, `EMITTED_BY` from a
label to a cloud resource, and `CORRELATES_WITH` between two templates whose
errors burned together in services that actually depend on each other.

**Every id is derived, never generated.** That is what makes a second collection
over the same window reconcile against the first instead of duplicating it, and
it is why the message masking, the label set and the chunk window are all fixed
rules rather than tunables.

A chunk's payload rides in `content` as standard base64 of a zstd frame, and the
chunk says so in its `content_encoding` metadata (`base64+zstd`): decode the
base64, then decompress.

The node and edge types it registers are closed: a row of another type is
refused by the client. This collector writes no summary.

## The context it asks for

The registration asks the client for slices of three other graph types, `aws`,
`azure` and `k8s`: their `cloud-resource` nodes with `id`, `symbol_name` and the
`name` and `service` metadata keys, and the `from_id` / `to_id` of their edges.
The client answers with what it holds of each when the collection begins.

All three serve **EMITTED_BY** and confirmed **CORRELATES_WITH**. A log stream's
service-identifying label is resolved to a cloud resource by NAME, and the three
values a resource can be matched under are its `symbol_name` and its `name` and
`service` metadata keys — which is exactly what the slices carry. A field the
registration does not ask for arrives absent, so a slice missing those keys
would index every candidate under its symbol name alone. The edges are what
CONFIRM a temporal correlation between two templates. `cloud-resource` is the
one node type each of those inventory collectors emits.

**`gcp` is deliberately absent, and it is the one you would expect here.** The
gcp inventory collector emits its resource type AS the node type — forty-nine
`gcp:<service>:<kind>` values plus a `gcp-cidr-block` sentinel — and a
declaration selects a type only by naming it exactly. The family waits for an
explicit family-level selector rather than a forty-nine-entry list or a key that
selects nothing.

**A family with no graph on this machine is answered empty.** If you run no
azure collector, say, the `azure` slice arrives with no graphs, the collection
proceeds, and the links that would have come from Azure resources are simply
absent. To ask for fewer families, print the settings with
`--print-settings > settings.json`, delete the families you do not want from
its `context`, and run with `--settings-file settings.json`.

## Cloud-linked output

The proxy nodes, the `EMITTED_BY` edges and the `CORRELATES_WITH` edges all rest
on knowing which log label names which cloud resource, and whether two resources
depend on each other. Neither is a fact about logs, and this process cannot read
the graph that holds them: those answers arrive as the context above.

A log label resolves to a context node when the label's value equals that node's
`symbol_name`, or its `metadata.name`, or its `metadata.service`. Matching is
exact: a fuzzy rule would resolve a label to a resource that merely resembles it,
and every resolution becomes an edge asserting that this log stream came from
that cloud resource, so a wrong one is worse than a missing one. Two error
templates in different services correlate only when the context carries an edge
between their two resources.

**With an empty context the collector emits none of the three, and the
collection succeeds.** Nothing was dropped and no resolution was attempted and
abandoned; there was nothing to resolve against.

The proxy is a node in **this** collector's own graph that points at a cloud
resource through its metadata, and the edge to it is an ordinary in-graph edge.

## Running the tests

```
cd cmd/collectors/stackdriver && go test ./...
```

No test reaches the network or needs a credential. The program tests run the
test binary as the collector program against a recording collector service.
