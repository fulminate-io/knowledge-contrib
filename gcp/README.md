# gcp collector

A knowledge collector for Google Cloud. It is a program you run by hand or from
a scheduler: it registers its graph type with a running knowledge client,
enumerates the project you name, sends what it found as one collection, and
exits.

It reads. It never writes to your cloud, and it asks for a read-only credential
scope, so it cannot.

## Running it

```bash
export KNOWLEDGE_CLIENT_URL=http://127.0.0.1:15023
export KNOWLEDGE_COLLECTOR_TOKEN=...              # the graph's token, from Fulminate Desktop
knowledge-collector-gcp --graph-name my-project --params '{"project": "my-project"}'
```

| Flag | Variable | What it is |
|---|---|---|
| `--client-url URL` | `KNOWLEDGE_CLIENT_URL` | the knowledge client's address on this machine: a loopback address (127.0.0.0/8, ::1) or localhost, with no user or password (required) |
| `--token-file PATH` or `--token TOKEN` | `KNOWLEDGE_COLLECTOR_TOKEN` | the graph's token; `--token` is visible to other processes on the machine |
| `--graph-name NAME` | | the graph inside the type this collection is of, such as the project's name (required) |
| `--graph-type NAME` | | the graph type to register and collect into (default `gcp`) |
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

Application Default Credentials, and nothing else. This collector takes no
Google Cloud credential on its command line, and requests only a read-only
scope.

The chain looks, in order, for the file named by
`GOOGLE_APPLICATION_CREDENTIALS`, then the logged-in account's well-known file
under the home directory (`HOME`; `APPDATA` on Windows), then the instance
metadata server. It reads them from the environment the program runs in, as
the provider's own tools do.

If it finds nothing, the collect fails with an error naming the chain and its
variables. It does not fall back to an unauthenticated call.

The same environment carries the switches the provider's client libraries
read, such as `GOOGLE_CLOUD_UNIVERSE_DOMAIN` and `GOOGLE_API_USE_CLIENT_CERTIFICATE`,
and the proxy (`HTTPS_PROXY`, `NO_PROXY`) and trust-root (`SSL_CERT_FILE`,
`SSL_CERT_DIR`) variables. Set them in the environment the program runs in.

## Params

| Param | Type | What it selects |
|---|---|---|
| `project` | string, required | the Google Cloud project id to enumerate |

```json
{"project": "my-project"}
```

The `project` is REQUIRED: this collector reads no environment variable to
resolve a project, so a run without one is refused rather than walked against
whatever the host happened to be configured for. A malformed id is refused
naming what is wrong with it, and a key the collector does not take is refused
by name.

## What it produces

One node per resource and one edge per relationship, for 49 resource kinds
across compute, networking, load balancing, containers, serverless, storage,
databases, messaging, identity, keys, DNS, observability and analytics. A
node's type is its resource kind. Node ids are the provider's own: a compute
self-link where the API has one, the relative resource name everywhere else, a
scheme-qualified name for a storage bucket.

Three kinds of node are synthetic, because the provider has no resource to point
at: a firewall CIDR block, an external routing peer, and the upstream a mirror
repository proxies. Each says in its metadata that it was referenced rather than
read, so you can tell it from a resource the walk failed to describe.

Six relationships are DERIVED rather than enumerated — nothing in the API
returns them, and they are computed over the walk's own contents before it
returns:

| Derived | What it says |
|---|---|
| instance reachability | which instances a firewall rule actually lets talk, and to which address ranges |
| shared network linkage | a subnet whose parent network lives in another project |
| image lineage | which repository a running service's image comes from |
| cross-project trust | a service account in another project holding an impersonation role here |
| record targeting | which resource answers on the address a DNS record publishes |
| group binding resolution | a policy binding naming a group by email, resolved onto the group's own node |

The last one also REMOVES the unresolved placeholder, so the graph holds no
permanently dangling group reference.

Each node carries a one-line `summary` this collector writes. The registration
it sends names a node's `summary` and `symbol_name` as its embed text, used when
the graph is registered `--embeddable`, and its `symbol_name`, `summary` and
`content` as its keyword text: the content is a JSON document, which a keyword
search for an address, a label value or a machine type finds and an embedding
spends on punctuation. `--print-settings` prints the whole registration.

It declares no context from other graphs.

## Anything this collector did not see is reported as not seen

Three outcomes make a collection INCOMPLETE, and the reason names which
enumerations and which kind.

| Outcome | What happened | What you do |
|---|---|---|
| refused | the provider answered "not with this credential" | enable the API or grant the role |
| partially read | the provider answered and said part is missing: an unreachable zone, a failed location | usually nothing; it is the provider's and it passes |
| failed | the call did not complete | investigate the service |

None of the three fails the run. Every other enumeration still runs and
everything they found is still sent, including whatever page a refused or
partially read enumeration had already collected.

WHY THE INCOMPLETE MARK MATTERS MORE THAN IT LOOKS. A COMPLETE collection lets
the knowledge client remove everything of the graph the collection did not
carry. A collector that reported an unreadable zone as an ordinary empty result
would therefore, on the next run, delete every resource in that zone and report
success. An incomplete collection removes nothing, so a region that was merely
unreachable for a minute costs you a mark on the collection rather than your
graph.

If EVERY enumeration FAILS, the run fails outright and nothing is written: a
walk that learned nothing is not a partial answer. If every enumeration is
refused or partially read, the collection is sent and marked incomplete,
because the provider answered every time.

## Two runs over an unchanged project produce the same collection

The output is sorted by node id and by edge, so a second run over a project
nothing changed sends the same rows as the first, byte for byte.

## Building it

```
cd cmd/collectors/gcp
go build -o knowledge-collector-gcp .
```

## Running its tests

```
cd cmd/collectors/gcp
go test ./...
```

No credential and no network. Every converter runs against a recorded API
response, and the suite asserts that the whole collector reaches every resource
kind and every relationship it declares.
