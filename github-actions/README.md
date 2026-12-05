# github-actions collector

A knowledge collector for GitHub Actions. It is a program you run by hand or
from a scheduler: it registers its graph type with a running knowledge client,
enumerates the GitHub organization you name, sends what it found as one
collection, and exits.

It reads. Every call it makes is a list, and it holds no operation that could
change anything in an organization.

## Running it

```bash
export GITHUB_TOKEN=...                           # a GitHub token that can read the organization
export KNOWLEDGE_CLIENT_URL=http://127.0.0.1:15023
export KNOWLEDGE_COLLECTOR_TOKEN=...              # the graph's token, from Fulminate Desktop
knowledge-collector-github-actions --graph-name acme
```

| Flag | Variable | What it is |
|---|---|---|
| `--client-url URL` | `KNOWLEDGE_CLIENT_URL` | the knowledge client's address on this machine: a loopback address (127.0.0.0/8, ::1) or localhost, with no user or password (required) |
| `--token-file PATH` or `--token TOKEN` | `KNOWLEDGE_COLLECTOR_TOKEN` | the graph's token; `--token` is visible to other processes on the machine |
| `--graph-name NAME` | | the GitHub organization to enumerate, which is also the graph this collection is of (required) |
| `--graph-type NAME` | | the graph type to register and collect into (default `github-actions`) |
| `--params JSON` or `--params-file PATH` | | the params below, as one JSON object |
| `--embeddable` | | register the graph as embeddable; this collector suggests it |
| `--settings-file PATH` | | register these settings (protobuf JSON) in place of the collector's own |
| `--print-settings` | | print the settings a run would register, and exit |
| `--version`, `--describe-summary`, `--help` | | print and exit |

The first run with no graph token registers the graph type and exits 2: the
token is provided once, by Fulminate Desktop's Collectors page. The exit status
is 0 when the collection was accepted, 1 when it was refused or the walk
failed, and 2 when a setting is missing or malformed, named on stderr.

## The GitHub token

The collector reads two variables, and both are credentials:

| Name | Why |
|---|---|
| `GITHUB_TOKEN` | the token, consulted first |
| `GH_TOKEN` | consulted when the first is unset or empty |

With neither set to a non-empty value, the run fails naming both, and nothing is
written. It does not fall back to an unauthenticated read: an unauthenticated
read of an organization returns a fraction of what a member sees and none of
what this collector is for, so it would land a graph that looks like a small
organization rather than a failed collection.

A variable set to the EMPTY STRING is present and empty. This collector treats
it as a missing token, so an operator reading "the variable is set" cannot
conclude the collector has a credential.

**No token value reaches the graph.** Secrets appear as names, scopes and
visibility and nothing else; a test asserts over the raw bytes of a whole walk
result that a planted credential appears in none of them.

## Params

`--graph-name` is the GitHub organization to enumerate, and it is also the
graph the collection is of. This collector reads no environment variable to
resolve an organization, so a malformed name is refused rather than walked
against something else.

Two optional parameters bound the two enumerations that read history rather than
current state:

| Parameter | Default | Maximum |
|---|---|---|
| `max_runs` | 10 | 100 |
| `max_deployments` | 20 | 100 |

```json
{"max_runs": 5}
```

Both are per repository. A value above the maximum is REFUSED naming the
parameter and the ceiling, rather than answered with 100 and reported as what you
asked for. A key the collector does not take is refused by name.

## What it produces

One node per resource and one edge per relationship, across an organization's
CI/CD:

| Kind | What it is |
|---|---|
| organization | the organization the collection names |
| repository | each non-archived repository in it |
| workflow | each active workflow of each repository |
| workflow_run | the most recent runs of each repository |
| runner | each self-hosted runner, at the organization and at each repository |
| environment | each deployment environment, with its protection rules |
| deployment | the most recent deployments of each repository |
| secret | each secret NAME, at the organization, the repository and the environment |
| user | each person the walked objects name: a run's actor and triggering actor, a deployment's creator, and the reviewers an environment's protection rules require |
| team | the teams an environment's protection rules require as reviewers |
| label | each distinct runner label |

Every node carries the single node type `cicd-resource` with its kind in the
`resource_type` metadata key, which is the shape a consumer queries on.

**The relationships.** `BELONGS_TO` from every child to its parent, at seven
sites; `TRIGGERED_BY` from a run to the repository, carrying the trigger event as
evidence; `DEPLOYS_TO` from a deployment and from a workflow to an environment;
`USES_SECRET` from a workflow to each secret its text names; `REQUIRES_APPROVAL`
from an environment to each required reviewer; and `HAS_LABEL` from a runner to
each label it carries.

Three more name a **person**. `ATTRIBUTED_TO` from a run to the user it is filed
under; `INITIATED_BY` from a run to the user whose action started that particular
run; and `CREATED_BY` from a deployment to the user who created it. A run's two
users are the same person on a first run and different people on a re-run, which
is the only thing in the provider's answer that says a re-run happened — so they
are two classes rather than one.

`TRIGGERED_BY` names the repository and not a person, and it stays that way. The
trigger event is a kind of occurrence rather than a thing with an identity, so
that edge says which kind fired and where; who caused it is at the other end of
one of the three above.

There is no `RUNS_IN`. Nothing this collector reads names the runner a run
executed on, so an edge asserting one would be invented; a test asserts its
absence, because a coverage check that only looks for what should be there never
notices what should not.

Each node carries a one-line `summary` this collector writes. The registration
it sends names a node's `summary` and `symbol_name` as its embed text, used when
the graph is registered `--embeddable`, and its `symbol_name`, `summary` and
`content` as its keyword text: the content is a JSON document or a workflow
definition, which a keyword search for a workflow path, a secret name or a
runner label finds and an embedding spends on punctuation. `--print-settings`
prints the whole registration.

It declares no context from other graphs.

### Node identity

A node's id is the provider's own: `github:<org>/<Kind>/<name>`, with the
repository's `owner/name` in the middle for anything that belongs to one. An
organization-scoped secret is one segment shorter than a repository-scoped one,
because there is no repository to name.

### The people, and what their nodes carry

A `user` node is minted from every field of a walked object that names a person:
a run's actor and triggering actor, a deployment's creator, and an environment's
required reviewers. All four ride responses this collector already fetches, so
the whole class costs no extra call to the provider.

The node is keyed on the provider's own login and carries the person's numeric
id, whether they are a `User` or a `Bot`, and the provider URL. The login is what
every edge already joins on and what a reader recognizes; the numeric id is
carried beside it because it is the one that survives a rename.

**No address reaches the graph.** The provider's user object has an `email` field
and a run's head commit has an author with another. Neither is read: a person's
address is not inventory of an organization's CI/CD. A test asserts over the raw
bytes of a whole walk result that no address appears in any of them.

### Two more kinds of node exist so an edge resolves

The reviewer `team` nodes and the runner `label` nodes are minted from the
enumerations that already read them. Without them, every approval edge naming a
team and every label edge would name something no query returns and no traversal
can follow.

**One label node per distinct label name**, not one per runner: the id carries the
organization and the name and nothing else, so two runners sharing `self-hosted`
are two edges into one node.

### Two edges can still point at nothing, and that is data-dependent

A workflow's text names a secret by name alone and says nothing about which scope
it comes from, so the edge is built at repository scope and does not resolve for
an organization- or environment-scoped secret. A workflow's text can likewise name
an environment the environments API did not return, including one written as an
expression the provider evaluates when the workflow runs.

Both are left as they are rather than guessed at. A test asserts each stays
unresolved, so a later change to either is a decision on the record rather than a
silent difference in a consumer's graph.

## Anything this collector did not see is reported as not seen

Every collection asserts whether it enumerated the whole organization, and that
assertion decides whether the knowledge client may remove what the collection
did not carry.

| Outcome | What happened | What you do |
|---|---|---|
| refused | the token may not read one repository's secrets, runners or environments | grant the scope or the membership |
| partial | the provider did not return one repository, one environment or one workflow's definition | usually nothing; it is the provider's and it passes |

Neither fails the run. Every other repository is still walked and everything
they found is still sent, including whatever page a refused or partial read had
already collected. What changes is the mark on the collection.

WHY THE INCOMPLETE MARK MATTERS MORE THAN IT LOOKS. A COMPLETE collection lets
the knowledge client remove everything of the graph the collection did not
carry. A collector that reported an unreadable repository as an ordinary empty
result would therefore, on the next run, delete that repository's whole
inventory and report success. An incomplete collection removes nothing.

If the repository listing itself fails, the run fails outright and nothing is
written: six of the seven enumerations start from that list, so a walk that
could not read it never found out what the organization contains.

## Two runs over an unchanged organization produce the same collection

The output is sorted by node id and by edge, and one node is emitted per id, so a
second run over an organization nothing changed sends the same rows as the first,
byte for byte.

## Building it

```
cd cmd/collectors/github-actions
go build -o knowledge-collector-github-actions .
```

## Running its tests

```
cd cmd/collectors/github-actions
go test ./...
```

No credential and no network. Every converter runs against a recorded API
response, assembled into one organization so a single walk reaches the whole
declared vocabulary, and the suite asserts that the collector emits every resource
kind and every relationship it declares.
