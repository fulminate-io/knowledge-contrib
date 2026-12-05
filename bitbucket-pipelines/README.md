# bitbucket-pipelines collector

A knowledge collector for Bitbucket Pipelines. It is a program you run by hand
or from a scheduler: it registers its graph type with a running knowledge
client, reads the Pipelines CI/CD resources of the Bitbucket workspace you name,
sends what it read as one collection, and exits.

It reads. Every call it makes to Bitbucket is a GET, and it holds no operation
that could change anything in a workspace.

## Running it

```bash
export BITBUCKET_USERNAME=...                     # the account the app password belongs to
export BITBUCKET_APP_PASSWORD=...                 # a Bitbucket app password
export KNOWLEDGE_CLIENT_URL=http://127.0.0.1:15023
export KNOWLEDGE_COLLECTOR_TOKEN=...              # the graph's token, from Fulminate Desktop
knowledge-collector-bitbucket-pipelines --graph-name acme
```

| Flag | Variable | What it is |
|---|---|---|
| `--client-url URL` | `KNOWLEDGE_CLIENT_URL` | the knowledge client's address on this machine: a loopback address (127.0.0.0/8, ::1) or localhost, with no user or password (required) |
| `--token-file PATH` or `--token TOKEN` | `KNOWLEDGE_COLLECTOR_TOKEN` | the graph's token; `--token` is visible to other processes on the machine |
| `--graph-name NAME` | | the Bitbucket workspace to enumerate, which is also the graph this collection is of (required) |
| `--graph-type NAME` | | the graph type to register and collect into (default `bitbucket-pipelines`) |
| `--params JSON` or `--params-file PATH` | | the params below, as one JSON object |
| `--embeddable` | | register the graph as embeddable; this collector suggests it |
| `--settings-file PATH` | | register these settings (protobuf JSON) in place of the collector's own |
| `--print-settings` | | print the settings a run would register, and exit |
| `--version`, `--describe-summary`, `--help` | | print and exit |

The first run with no graph token registers the graph type and exits 2: the
token is provided once, by Fulminate Desktop's Collectors page. The exit status
is 0 when the collection was accepted, 1 when it was refused or the walk
failed, and 2 when a setting is missing or malformed, named on stderr.

## The credential and the history depth

This collector reads three variables from its environment, and nothing else:

| Name | What it is |
|---|---|
| `BITBUCKET_USERNAME` | the account the app password belongs to |
| `BITBUCKET_APP_PASSWORD` | the app password itself |
| `BITBUCKET_PIPELINE_HISTORY_DEPTH` | how many recent pipeline runs to read per repository; unset means 50 |

Both credential halves are required together: an app password without its
username authenticates nothing. With either unset or empty, the collect fails
naming BOTH. It does not fall back to an unauthenticated read: an
unauthenticated read of a workspace returns a fraction of what a member sees and
none of what this collector is for, so it would land a graph that looks like a
small workspace rather than a failed collect.

An EMPTY history depth is refused rather than read as the default: the empty
string names no number. A non-integer, a zero and a negative are refused on the
same terms, naming the variable, quoting what was sent and naming the default.

**No variable value reaches the graph.** Pipeline variables appear as a key, a
scope and a secured flag and nothing else — the decoder declares no field for a
value, so one is dropped before it is ever a string this collector holds. A test
asserts over the raw bytes of a whole collect result that a planted value
appears in none of them.

## Params

The `--graph-name` is the Bitbucket workspace to enumerate, and it is also the
graph the results land in. This collector takes no parameter naming a workspace
and reads no environment variable to resolve one.

One optional param:

| Param | Default | Maximum |
|---|---|---|
| `max_concurrency` | 10 | 32 |

It bounds how many enumerations run at once. A value above the maximum is REFUSED
naming the param and the ceiling, rather than clamped and reported as what you
asked for. A key the collector does not take is refused by name.

The history depth is NOT a parameter. It already has an environment home, and one
value with two sources would be a precedence question with no right answer.

## What it produces

One node per resource and one edge per relationship, for **nine resource kinds**
across a workspace's CI/CD:

| Kind | What it is |
|---|---|
| workspace | the workspace the collect names |
| repository | each repository in it |
| pipeline | each pipeline definition in each repository's `bitbucket-pipelines.yml` |
| pipeline_run | the most recent runs of each repository |
| runner | each runner, at the workspace and at each repository |
| label | each distinct runner label |
| environment | each deployment environment |
| approval_gate | the deployment restriction an environment carries, where it has one |
| variable | each pipeline variable NAME, at the workspace, the repository and each deployment environment |

Every node carries the single node type with its kind in the `resource_type`
metadata key, which is the shape a consumer queries on.

**Six relationship types.** `BELONGS_TO` from every child to its parent, at six
sites; `DEPLOYS_TO` from a pipeline to the environment its step deploys to;
`RUNS_IN` from a pipeline to each runner label its step asks to run on;
`USES_SECRET` from a pipeline to each variable its script references;
`HAS_LABEL` from a runner to each label it carries; and `REQUIRES_APPROVAL` from
an environment to its approval gate.

There is no TRIGGERED_BY. A pipeline run carries a trigger TYPE and names no
other resource, so an edge asserting one would be invented; a test asserts its
absence, because a coverage check that only looks for what should be there never
notices what should not.

The registration suggests embedding each node's one-line summary and name, and
keyword-indexing its name, summary and content. Each node's summary is this
collector's own, written by the walk.

It declares no context from other graphs.

### Node identity

A node's id is the provider's own: `bitbucket:<workspace>/<Kind>/<name>`, with
the repository's slug in the middle for anything that belongs to one. A variable
carries its SCOPE in the id as well: `workspace/<key>`, `repository/<slug>/<key>`
or `env/<slug>/<environment>/<key>`.

### Every edge points at a node this collector emitted

Two node classes exist, and three edge classes are resolved before they are
emitted, so that stays true.

**One label node per distinct label name**, not one per runner: the id carries
the workspace and the name and nothing else, so two runners sharing `self-hosted`
are two edges into one node, and a pipeline step's `runs-on` reaches the same
node the runner does.

**An approval gate** is a node rather than a field, so the restriction an
environment carries is a thing in the graph that a traversal can reach.

**Three edge classes are resolved against the walk's own nodes**, because all
three are names read out of a repository's `bitbucket-pipelines.yml` while the
things they name come from the API through other enumerations.

A step's `$VAR` is resolved most specific scope first: the step's deployment
environment, then the repository, then the workspace. A step's `deployment` is
resolved against the environments that repository declares. A step's `runs-on`
label is resolved against the labels the workspace's runners advertise.

Where nothing satisfies one, **no edge is emitted and the name is recorded** on
the pipeline node, under `unresolved_variable_refs`, `unresolved_deployments` or
`unresolved_runs_on` — an omission you can see rather than an edge pointing at
nothing. A step deploying to an environment nobody created, or asking for a
runner label none advertises, is an ordinary workspace configuration; the
alternative of minting the node would assert that a deployment target or a runner
class exists when the provider says it does not.

Because a refused or failed environments, runners or variables read marks the
whole collect INCOMPLETE, a name recorded on a COMPLETE collect means the thing
really is not there.

## Anything this collector did not see is reported as not seen

Every collection says whether it enumerated the whole workspace, and an
incomplete collection removes nothing from the graph.

| Outcome | What happened | What you do |
|---|---|---|
| refused | the app password may not read one repository's variables, runners or environments | grant the permission |
| rate limited | the provider answered 429 to every one of four attempts on one read | collect less often, or lower the history depth |
| partial | the provider did not return one repository, one environment or one pipeline definition, or a read exceeded the 30-second timeout | usually nothing; it is the provider's and it passes |

None of the three fails the collect. Every other repository is still walked and
everything they found is still sent, including whatever page a refused,
rate-limited or partial read had already collected. What changes is the mark on
the collection.

A 404 on a listing is a partial read, and the reason quotes the URL. Bitbucket
reports a feature nobody configured by answering the listing with an empty page,
not with a 404 — a workspace with no variables, a repository with no runners and
a repository that has never run a pipeline all answer 200 — so a 404 means the
URL was not there: a wrong path, a scope this credential cannot address, a
repository that is gone.

A 404 on a repository's pipeline definition is not, and it is the only 404 that
is not. `bitbucket-pipelines.yml` is a file rather than a listing, most
repositories do not have one, and marking that incomplete would leave nearly
every workspace permanently marked.

If the repository listing itself fails, the collect fails outright and nothing
is written: five of the six enumerations start from that list, so a walk that
could not read it never found out what the workspace contains.

## Two collects of an unchanged workspace produce the same result

The output is sorted by node id and by edge, and one node is emitted per id, so a
second collect of a workspace nothing changed is identical to the first, byte for
byte. That is not automatic here: the pipeline definition's trigger sections are
YAML maps, and the enumerations merge concurrently, so both orders vary run to
run.

## Building it and running its tests

```
cd cmd/collectors/bitbucket-pipelines
go build -o knowledge-collector-bitbucket-pipelines .
go test ./...
```

No credential and no network. This collector has no provider SDK, so its tests
stand a real HTTP server in for the Bitbucket API: the pagination, the retry
budget, the `Retry-After` parse, the cancellation arm and every per-status
outcome are exercised against it.
