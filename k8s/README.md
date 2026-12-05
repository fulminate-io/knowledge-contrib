# k8s collector

A Kubernetes collector for the knowledge graph. It is a program you run by hand
or from a scheduler: it registers its graph type with a running knowledge
client, enumerates a cluster's objects and the relationships between them,
sends what it found as one collection, and exits.

It reads a cluster and never writes to one. Every API call it makes is a list.

## Running it

```bash
export KNOWLEDGE_CLIENT_URL=http://127.0.0.1:15023
export KNOWLEDGE_COLLECTOR_TOKEN=...              # the graph's token, from Fulminate Desktop
knowledge-collector-k8s --graph-name prod-cluster --params '{"context": "prod"}'
```

| Flag | Variable | What it is |
|---|---|---|
| `--client-url URL` | `KNOWLEDGE_CLIENT_URL` | the knowledge client's address on this machine: a loopback address (127.0.0.0/8, ::1) or localhost, with no user or password (required) |
| `--token-file PATH` or `--token TOKEN` | `KNOWLEDGE_COLLECTOR_TOKEN` | the graph's token; `--token` is visible to other processes on the machine |
| `--graph-name NAME` | | the graph inside the type this collection is of, such as the cluster's name (required) |
| `--graph-type NAME` | | the graph type to register and collect into (default `k8s`) |
| `--params JSON` or `--params-file PATH` | | the params below, as one JSON object |
| `--embeddable` | | register the graph as embeddable; this collector suggests it |
| `--settings-file PATH` | | register these settings (protobuf JSON) in place of the collector's own |
| `--print-settings` | | print the settings a run would register, and exit |
| `--version`, `--describe-summary`, `--help` | | print and exit |

The first run with no graph token registers the graph type and exits 2: the
token is provided once, by Fulminate Desktop's Collectors page. The exit status
is 0 when the collection was accepted, 1 when it was refused or the walk
failed, and 2 when a setting is missing or malformed, named on stderr.

## What it collects

**32 fixed kinds, plus every custom resource the cluster serves.** Workloads,
pods and nodes; services, endpoint slices, ingresses and network policies;
config maps, secrets, service accounts and the four RBAC kinds; claims, volumes
and storage classes; autoscalers and disruption budgets; the four Gateway API
kinds and the two AdminNetworkPolicy kinds; and one node per instance of every
custom resource definition the cluster serves.

**33 relationship types.** Eighteen are stated by an object about itself: what a
workload mounts, what it runs as, what an ingress routes to, what a binding
binds. Nine are derived from the enumeration as a whole: namespace membership,
label-selector matching, and network-policy reachability between pods. Six point
at a resource in another graph — a load balancer, a virtual machine, a cloud
identity, a disk, an external service, the managed cluster itself — and carry a
proxy node for it so both ends of the edge exist.

**Secrets are enumerated through an allowlist.** Only an explicit set of fields
reaches the graph: identity, the type, labels, two well-known annotations that
name a service account, and the key NAMES and count. Everything else is dropped,
including annotations and managed fields.

The allowlist is not a preference over a strip list. A strip list has to
enumerate every path a value can take, and it was defeated by the most ordinary
secret in any cluster: one written with `kubectl apply` keeps its whole
manifest, data block included, in
`kubectl.kubernetes.io/last-applied-configuration`, which reached both the
object body and the node's metadata. The graph a collect lands in is indexed and
replicated, so a value reaching it is a credential in a searchable store.

### Node identity

A node's id is `namespace/Kind/name`, or `Kind/name` for a cluster-scoped
object. Labels are recorded under `label/`, annotations under `annotation/`.

## Credentials

The collector takes no credential on its command line. It resolves one the
standard way, from the environment the program runs in:

1. **In-cluster**, when `KUBERNETES_SERVICE_HOST` and `KUBERNETES_SERVICE_PORT`
   are set. The service-account token and CA bundle are read from their mount
   paths. If the environment says in-cluster and the files are not readable, the
   collect fails naming the file. It does not fall back to a kubeconfig: a pod
   with a broken service account authenticating as whoever's kubeconfig is on
   the image is a worse outcome than a refusal. One of the two set without the
   other is refused, naming the missing one.
2. **A kubeconfig**, from `KUBECONFIG` if set, otherwise `$HOME/.kube/config`.

With neither available, the collect fails naming every input it looked for. It
never invents a home directory.

## Params

| Param | Type | What it selects |
|---|---|---|
| `context` | string, optional | the kubeconfig context to collect; omitted, the kubeconfig's currently selected context |

A named context the kubeconfig does not carry is an error listing the contexts
it does carry — never a silent fall back to the current one, which would
collect the wrong cluster under the graph name you gave. A context named while
the program runs inside a cluster is refused: a pod has one mounted identity. A
key the collector does not take is refused by name.

## The environment it reads

The program reads its own environment. These are the names its credential
resolution and its HTTP transport consult:

| Name | Why |
|---|---|
| `KUBECONFIG`, `HOME` | Where the kubeconfig is found |
| `PATH` | A credential plugin runs another program to mint a token, and finds it here |
| `CLOUDSDK_CONFIG` | Substitutes for the cloud SDK's configuration directory |
| `KUBERNETES_SERVICE_HOST`, `KUBERNETES_SERVICE_PORT` | The in-cluster arm |
| `KUBERNETES_MASTER`, `POD_NAMESPACE` | Read by the kubeconfig loader itself |
| `HTTP_PROXY`, `HTTPS_PROXY`, `NO_PROXY` and their lower-case spellings | Consulted by the transport on every call |
| `DISABLE_HTTP2`, `HTTP2_READ_IDLE_TIMEOUT_SECONDS`, `HTTP2_PING_TIMEOUT_SECONDS` | Transport tuning, read on the same path |
| `SSL_CERT_FILE`, `SSL_CERT_DIR` | The trust roots, on Linux and the other unix targets |
| `HOMEDRIVE`, `HOMEPATH`, `USERPROFILE` | The home-directory fallbacks, on Windows |

Two notes measured against a real managed cluster, because they are the reverse
of the intuitive ones:

- **`PATH` is load-bearing** even when the kubeconfig names its credential
  plugin by absolute path, because the plugin runs another program.
- **An absent `HOME` works; a `HOME` pointing at an empty directory does not.**
  If you are not passing a real home directory, unset the variable rather than
  setting it to a placeholder.

## Completeness

Every collection asserts whether it enumerated the whole cluster, and that
assertion decides whether the client may treat what the collection did not
carry as deleted; an incomplete collection removes nothing. This collector asserts an incomplete walk whenever it did not see
everything, and names what it missed:

- An API group the cluster does not serve.
- A listing the API server truncated.
- A custom resource with more instances than the per-resource bound, which the
  collector pages up to and then stops at, saying how many it reached.

A failure it cannot survive — a permission refusal, an unreachable API server, a
transport failure — fails the collect outright rather than returning a partial
result. A partial graph asserting a complete walk would hand the client a
deletion basis built out of an outage.

## Cross-graph edges

Two relationship types name an endpoint in another graph: a Helm chart to what
it deploys, and a service account to the cloud identity it assumes.

**All four are emitted**, each carrying the graph family its far endpoint lives
in. The client resolves that endpoint against the family's loaded graphs and
links the edge into the linkage graph.

**Which field a shape uses says which end is foreign.** Three of them put the
Kubernetes node on the near side and name the family in `target_graph`: a
service account to its cloud identity on each of the three providers. The Helm
relationship runs the other way — from the chart file to the Kubernetes object —
so it names the family in `source_graph` and leaves `target_graph` empty.
Setting both on one edge is refused by the client, because one resolution
reaches one foreign family.

**A workload to the source repository its image was built from is not emitted**,
because that edge's far endpoint is a code graph's name and a code graph holds
no node denoting a repository for it to resolve against.

The Helm shape was computed and held while the contract had only the
target-graph field, since reversing the edge would have asserted the reverse
relationship and emitting it with no family would have landed an
in-graph edge to a chart id nothing here resolves. The mirror field is the third
option and this collector now takes it. The edge builder sets both fields by
name, so dropping either one from the edge type fails to compile rather than
silently turning these edges into dangling in-graph ones.

## What it declares about itself

The program registers its graph type with a declaration: its suggested
behavior and field lists, its two node types and its thirty-five edge types,
and the context it needs from other graphs. `--print-settings` prints it as the
client receives it.

- **The node and edge types it declares are CLOSED once registered.** A
  collection carrying a type outside them is refused, by name, and nothing is
  written.
- **Embedding stays yours.** The declaration suggests it and `--help` prints the
  suggestion; the graph is registered embeddable only when you pass
  `--embeddable`.
- **Summaries are this collector's own.** The walk writes a one-line summary on
  every object node (its kind, name, namespace and the facts the walk reads off
  it), which is the text its graph embeds; there is no summarizer opt-in.

### The context it declares, and what each entry is for

It declares two families. The client answers exactly those, and refuses a family
it holds no registered graph type for, naming it.

`code` is the **DEPLOYS** shape: the chart name is parsed out of a `Chart.yaml`
file's body and the edge is emitted FROM that file node's id, so the
declaration asks for the id, the path and the content, narrowed to the two
chart basenames `Chart.yaml` and `Chart.yml`.

`azure` is the **WORKLOAD_IDENTITY** shape: an `azure.workload.identity/client-id`
annotation is a bare UUID that names nothing on its own, so the declaration asks
for azure resources' ids and their `client_id` metadata. It names the
`cloud-resource` node type because that is the one node type the azure collector
emits — the Azure resource kind rides in the `resource_type` metadata key rather
than in the node type. The IRSA and GCP identity shapes compose their targets
from the service account's own metadata and declare nothing.

## Development

```
go test ./...
```

The tests use fake clientsets and no cluster. The one place a fake is not enough
is paging: the fake clientsets ignore the page limit and the continuation token
entirely, so the truncation is built with a reactor instead. `cap_test.go`
measures that blind spot in the same run, so the reactor is a demonstrated
necessity rather than an assertion.

Every declared relationship type carries an emit-and-suppress pair in
`edge_census_test.go`, and a type with no pair fails the census. That exists
because one family shipped with only its suppress half, so disabling its whole
branch left the suite green while the type stayed in the declared vocabulary.
