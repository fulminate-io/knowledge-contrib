# cloudwatch collector

A knowledge collector for AWS CloudWatch Logs. It is a program you run by hand
or from a scheduler: it registers its graph type with a running knowledge
client, reads the log groups you name over a time window, sends what it built
as one collection, and exits.

It reads log groups and sends a graph of the logs rather than the log lines.
Messages that share a shape become one template; label sets become streams;
the entries of one template in one stream in one five-minute window become a
chunk. Low-cardinality labels become shared nodes so you can ask which streams
carry a label without walking every stream.

Every call it makes to AWS is a read, with the credentials the AWS default
credential chain resolves.

## Running it

```bash
export AWS_PROFILE=prod                           # or any other way the AWS default chain finds a credential
export KNOWLEDGE_CLIENT_URL=http://127.0.0.1:15023
export KNOWLEDGE_COLLECTOR_TOKEN=...              # the graph's token, from Fulminate Desktop
knowledge-collector-cloudwatch --graph-name prod-us-east-1 \
  --params '{"log_groups": ["/ecs/prod/api-server"], "start_time": "2026-03-01T12:00:00Z"}'
```

| Flag | Variable | What it is |
|---|---|---|
| `--client-url URL` | `KNOWLEDGE_CLIENT_URL` | the knowledge client's address on this machine: a loopback address (127.0.0.0/8, ::1) or localhost, with no user or password (required) |
| `--token-file PATH` or `--token TOKEN` | `KNOWLEDGE_COLLECTOR_TOKEN` | the graph's token; `--token` is visible to other processes on the machine |
| `--graph-name NAME` | | the graph inside the type this collection is of, such as an account and region (required) |
| `--graph-type NAME` | | the graph type to register and collect into (default `cloudwatch`) |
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

Credentials come from the AWS default credential chain and from nowhere else:
the environment variables, the shared credentials and config files under your
home directory, single sign-on, web identity, the container endpoint and the
instance role, as every AWS tool on the machine finds them. There is no key
parameter and no profile parameter: nothing secret rides the params. If the
chain resolves nothing, the walk fails and names the chain.

If your machine keeps its certificate bundle somewhere unusual, or reaches AWS
through a proxy, set the standard `SSL_CERT_FILE`, `SSL_CERT_DIR` and
`HTTPS_PROXY` variables; a collector that cannot reach CloudWatch fails and says
so.

## Params

| Param | Meaning |
| --- | --- |
| `log_groups` | The log groups to walk. Required, at least one. |
| `start_time`, `end_time` | RFC 3339 bounds. Both optional; with neither, the walk covers everything the group still retains. |
| `filter_pattern` | A CloudWatch filter pattern, applied by CloudWatch. |
| `text_filter` | Keep entries whose message contains this text. Applied after the message is unwrapped, so it matches what you would read. |
| `severity_min` | Keep entries at or above this level (`TRACE`, `DEBUG`, `INFO`, `WARN`, `ERROR`, `CRITICAL`). CloudWatch cannot order levels, so this is applied here. |
| `max_entries` | Stop after this many entries. Reaching it makes the walk incomplete; naming a bound the walk never reaches does not. There is no default and no ceiling: leave the key out and the walk drains every named group to the end, name any positive number and it is honored whatever its size. Zero and negative numbers are errors, because a caller asking for no entries and a caller asking for no bound have said two different things. |
| `region` | The AWS region. Absent means whatever the credential chain resolves. |

A key the collector does not take is refused by name.

## Completeness

Every collection says whether the walk enumerated its source. A walk that paged
to the end of every named group is complete, whether or not you bounded the
window — a narrower window is a smaller source, not a partial walk. Reaching
`max_entries` makes it incomplete, and the collection says which bound cut it
short. An incomplete collection removes nothing from the graph.

An error anywhere fails the whole run and writes nothing. There is no partial
result: a half-read log group reported as a complete walk would tell the graph
that everything the walk missed had been deleted.

## What it produces

| Node | What it is |
| --- | --- |
| `log-template` | A message skeleton, with the variable positions replaced by `<*>`. Carries the pattern, the maximum severity over its entries, a count and a time range. |
| `log-stream` | One distinct label set. Carries every label, plus a fingerprint over the low-cardinality ones. |
| `log-chunk` | The entries of one template, in one stream, in one five-minute window. Its content is one line per entry: the timestamp, a tab, the message. |
| `log-label` | One low-cardinality label pair, shared across every stream that carries it. |
| `proxy` | A reference to a resource in a cloud graph. Emitted only when the context names cloud resources the labels resolve to. |

| Edge | From | To |
| --- | --- | --- |
| `HAS_LABEL` | a stream | a label |
| `BELONGS_TO` | a chunk | its stream |
| `CONTAINS` | a template | its chunks |
| `EMITTED_BY` | a label | a cloud proxy |
| `CORRELATES_WITH` | a template | a template |

Every identifier is derived from the events themselves, so collecting the same
log group twice produces the same identifiers and the second collection carries
the unchanged nodes forward instead of replacing the graph. The five-minute
windows are aligned to the epoch rather than to the requested range, which is
what keeps that true when you widen or narrow the window between collections.

The registration suggests embedding and keyword-indexes a chunk's `content`.
The node and edge types it registers are closed: a row of another type is
refused by the client.

## The context it asks for

The registration asks the client for slices of two other graph types, `aws` and
`k8s`: their `cloud-resource` nodes with `id`, `symbol_name` and the
`resource_type` metadata key, and the `from_id` / `to_id` of their edges. The
client answers with what it holds of each when the collection begins.

Both serve **EMITTED_BY** and confirmed **CORRELATES_WITH**. A log group's
service label is resolved to a cloud resource by NAME and ranked by that
resource's `resource_type`, which is why the slices carry `id`, `symbol_name`
and `resource_type`; the edges are what CONFIRM a temporal correlation between
two templates, so a context without them resolves labels and confirms nothing.
`cloud-resource` is the one node type the aws and k8s collectors each emit — the
provider's own resource kind rides in `resource_type` rather than in the node
type.

**`azure` and `gcp` are deliberately absent, for two different reasons.** The
service and namespace prefix lists this collector ranks on name no Azure type at
all, so an azure slice would resolve nothing; widening those lists is a change
to the resolution rather than to the declaration. The gcp collector emits its
resource type AS the node type — forty-nine `gcp:<service>:<kind>` values plus a
`gcp-cidr-block` sentinel — and a declaration selects a type only by naming it
exactly, so gcp waits for an explicit family-level selector.

**A family with no graph on this machine is answered empty.** If you run no
Kubernetes inventory collector, say, the `k8s` slice arrives with no graphs,
the collection proceeds, and the links that would have come from Kubernetes
resources are simply absent. To ask for fewer families, print the settings with
`--print-settings > settings.json`, delete the families you do not want from
its `context`, and run with `--settings-file settings.json`.

## Linking to a cloud graph

The collector matches its service labels against the resources the context
carries and emits a proxy node per resolved resource, with an `EMITTED_BY` edge
from the label to the proxy.

It then looks for pairs of error templates in two different services whose time
ranges overlap, and emits a `CORRELATES_WITH` edge for each pair the context's
edges confirm depend on one another. Two services logging errors at the same
moment is a coincidence until the cloud graph says their resources are
connected, so an unconfirmed pair produces no edge at all. The detection is
shared with every other log collector: it lives in
`cmd/collectors/common/correlation`.

With an empty context the collector emits none of the three, which is the same
thing the built-in log pipeline does without a cloud graph attached.
