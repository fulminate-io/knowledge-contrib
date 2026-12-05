# gitlab-ci collector

A knowledge collector for GitLab CI/CD. It is a program you run by hand or from
a scheduler: it registers its graph type with a running knowledge client, reads
the CI/CD resources of the GitLab group you name, sends what it read as one
collection, and exits.

It reads and never writes. Every call it makes to GitLab is a list or a get, and
it holds no operation that could change anything in a group.

## Running it

```bash
export GITLAB_TOKEN=...                           # a GitLab token that can read the group
export KNOWLEDGE_CLIENT_URL=http://127.0.0.1:15023
export KNOWLEDGE_COLLECTOR_TOKEN=...              # the graph's token, from Fulminate Desktop
knowledge-collector-gitlab-ci --graph-name acme --params '{"max_pipeline_runs": 50}'
```

| Flag | Variable | What it is |
|---|---|---|
| `--client-url URL` | `KNOWLEDGE_CLIENT_URL` | the knowledge client's address on this machine: a loopback address (127.0.0.0/8, ::1) or localhost, with no user or password (required) |
| `--token-file PATH` or `--token TOKEN` | `KNOWLEDGE_COLLECTOR_TOKEN` | the graph's token; `--token` is visible to other processes on the machine |
| `--graph-name NAME` | | the GitLab group to enumerate, which is also the graph this collection is of (required) |
| `--graph-type NAME` | | the graph type to register and collect into (default `gitlab-ci`) |
| `--params JSON` or `--params-file PATH` | | the params below, as one JSON object |
| `--embeddable` | | register the graph as embeddable; this collector suggests it |
| `--settings-file PATH` | | register these settings (protobuf JSON) in place of the collector's own |
| `--print-settings` | | print the settings a run would register, and exit |
| `--version`, `--describe-summary`, `--help` | | print and exit |

The first run with no graph token registers the graph type and exits 2: the
token is provided once, by Fulminate Desktop's Collectors page. The exit status
is 0 when the collection was accepted, 1 when it was refused or the walk
failed, and 2 when a setting is missing or malformed, named on stderr.

The graph type is `gitlab-ci` and not `gitlab`. The shorter name belongs to a
collector compiled into the client, and registering under it would have that
collector's own post-collect step run over this graph.

## The token and the instance

This collector reads three variables from its environment, and nothing else:

| Name | What it is |
|---|---|
| `GITLAB_TOKEN` | the API token, read first |
| `GITLAB_PRIVATE_TOKEN` | the same credential under its other common spelling, read when the first is unset or empty |
| `GITLAB_URL` | the instance to enumerate; unset means `https://gitlab.com/` |

The two token names are alternatives; set the one you use. With neither set to a
non-empty value, the collect fails naming both. It does not fall back to an
unauthenticated read: an unauthenticated read of a group returns a fraction of
what a member sees and none of what this collector is for, so it would land a
graph that looks like a small group rather than a failed collect.

`GITLAB_URL` names the GitLab instance, not a credential. Set it to your own host
to enumerate a self-hosted instance. A value carrying userinfo — a URL of the
form `https://user:token@host` — is refused rather than dialed, because it embeds
a credential in a string this collector hands to an HTTP client.

## Params

`--graph-name` is the group's path, and a subgroup path such as `acme/platform`
is an ordinary name. It is also the graph the results land in: this collector
neither prefixes nor rewrites it.

Two optional params bound the two enumerations that read a project's history
rather than its current state:

| Param | Default | Maximum |
|---|---|---|
| `max_pipeline_runs` | 20 | 100 |
| `max_deployments` | 20 | 100 |

Both read a SINGLE page, so a value above the maximum is refused by name rather
than silently answered with 100, and a value below 1 is refused rather than read
as "use the default". A key the collector does not take is refused by name.

## What it produces

One walk of a group enumerates seven things, all of them behind a single project
discovery:

| Enumeration | What it reads |
|---|---|
| `gitlab-projects` | the group, its projects, and the projects of every subgroup |
| `gitlab-pipelines` | each project's `.gitlab-ci.yml` on its default branch |
| `gitlab-pipeline-runs` | each project's most recent pipeline runs, and their jobs |
| `gitlab-runners` | the group's runners and each project's, with their tags |
| `gitlab-environments` | each project's environments and its protection rules |
| `gitlab-deployments` | each project's most recent deployments |
| `gitlab-variables` | CI/CD variable NAMES at the group and at each project |

Eleven kinds of resource come out of that: `group`, `project`, `pipeline`,
`pipeline-run`, `job`, `runner`, `runner-tag`, `environment`, `protection-rule`,
`deployment` and `variable`. They are all one node type — `cicd-resource` — with
the kind in the `resource_type` metadata key, which is the shape a consumer
already queries.

Six kinds of relationship join them: `BELONGS_TO`, `DEPLOYS_TO`, `RUNS_IN`,
`USES_SECRET`, `HAS_LABEL` and `REQUIRES_APPROVAL`.

The registration suggests embedding each node's one-line summary and name, and
keyword-indexing its name, summary and content. Each node's summary is this
collector's own, written by the walk.

It declares no context from other graphs.

### A variable's value is never read

A GitLab CI/CD variable is a secret store. This collector reads variable KEYS,
their scope and their protected and masked flags, and nothing else: a variable
node carries no content at all, and the interface these enumerations run through
carries the provider's LIST call and not its per-variable get, so there is no call
available to this code that could return a value.

### Node identity

Every node id is `gitlab:<group>/<Kind>/<path or id>`, carried over verbatim from
the built-in collector this module replaces so that a consumer's stored queries
and saved traversals keep working. A group-scoped variable and a project-scoped
one differ only in the segment naming their owner.

### Runner tags are nodes, and there is one per distinct tag

A runner's tags are materialized as `runner-tag` nodes so that every `HAS_LABEL`
edge resolves. There is ONE node per distinct tag name across the whole walk, not
one per runner: two runners carrying `docker` are two edges into one node, at
either scope.

### Three edges can still point at nothing, and that is data-dependent

- A pipeline referencing a GROUP-scoped variable. The document names the variable
  by name alone, so the edge is built at project scope; a node for that variable
  exists in the same result under the group's own owner segment.
- A job asking for a runner tag no discovered runner carries. That is the truthful
  record of a job that cannot be scheduled.
- A protected environment the environments listing did not return. This is the one
  relationship in the graph whose dangling side is its SOURCE.

None of the three is a missing node CLASS: each depends on what a pipeline
document says or on what two separate API calls happened to return.

## Anything this collector did not see is reported as not seen

A refused or failed per-project read does not fail the collect and does not vanish
either: everything that was read is still sent, every other project is still
walked, and the collection is sent as INCOMPLETE with a reason naming the
enumeration and the scope. An incomplete collection removes nothing from the
graph.

The same goes for a subgroup tree deeper than the ten levels this collector walks,
for a `.gitlab-ci.yml` that does not parse, and for a runner whose detail read
failed: each is reported rather than silently truncating the graph. A project with
no `.gitlab-ci.yml` at all is NOT an incompleteness — the provider answered, and
the answer is that the file is not there.

## Two collects of an unchanged group produce the same result

The walk fans out over its enumerations concurrently, and the graph builder sorts
and deduplicates, so two collects of a group that did not change produce
byte-identical nodes and edges.

## Building it and running its tests

```
cd cmd/collectors/gitlab-ci
go build -o knowledge-collector-gitlab-ci .
go test ./...
```

Every enumeration is exercised against recorded provider responses built from the
SDK's own types, so the whole collector runs offline with no credential and no
network.
