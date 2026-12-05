# hubspot collector

A knowledge collector for HubSpot. It is a program you run by hand or from a
scheduler: it registers its graph type with a running knowledge client, reads
the records, lists and searches you name with the records associated with
them, sends what it read as one collection, and exits.

It reads. Every call it makes to HubSpot is a CRM read (batch reads and
searches are POSTs that read), with your own HubSpot token.

## Running it

```bash
export HUBSPOT_ACCESS_TOKEN=pat-...
export KNOWLEDGE_CLIENT_URL=http://127.0.0.1:15023
export KNOWLEDGE_COLLECTOR_TOKEN=...              # the graph's token, from Fulminate Desktop
knowledge-collector-hubspot --graph-name acme --params '{"companies": ["9876543210"]}'
```

| Flag | Variable | What it is |
|---|---|---|
| `--client-url URL` | `KNOWLEDGE_CLIENT_URL` | the knowledge client's address on this machine: a loopback address (127.0.0.0/8, ::1) or localhost (required) |
| `--token-file PATH` or `--token TOKEN` | `KNOWLEDGE_COLLECTOR_TOKEN` | the graph's token; `--token` is visible to other processes on the machine |
| `--graph-name NAME` | | the graph inside the type this collection is of, such as an account name (required) |
| `--graph-type NAME` | | the graph type to register and collect into (default `hubspot`) |
| `--params JSON` or `--params-file PATH` | | the params below, as one JSON object |
| `--embeddable` | | register the graph as embeddable; this collector suggests it |
| `--settings-file PATH` | | register these settings (protobuf JSON) in place of the collector's own |
| `--print-settings` | | print the settings a run would register, and exit |
| `--version`, `--describe-summary`, `--help` | | print and exit |

The first run with no graph token registers the graph type and exits 2: the
token is provided once, by Fulminate Desktop's Collectors page. The exit status
is 0 when the collection was accepted, 1 when it was refused or the walk
failed, and 2 when a setting is missing or malformed, named on stderr.

## The token

`HUBSPOT_ACCESS_TOKEN` is the only variable the collector reads for HubSpot: a
HubSpot Service Key, or the access token of an existing legacy private app.
HubSpot no longer lets new legacy private apps be created, so a new token is a
Service Key, created by a super admin or a user with the Developer tools access
permission. Grant the read scopes for what you collect:

| Read | Scope |
|---|---|
| contacts | `crm.objects.contacts.read` |
| companies | `crm.objects.companies.read` |
| deals | `crm.objects.deals.read` |
| tickets | `tickets` |
| lists | `crm.lists.read` |

Calls, emails, meetings, notes and tasks are read as the records associated
with the ones you name; grant the scopes HubSpot asks for them. A collect with
no token, a rejected token (401) or a missing scope (403) fails and names the
cause.

## Params

A collect names at least one target. A collect that names none is refused, and
a key the collector does not take is refused by name.

| Param | Type | What it selects |
|---|---|---|
| `companies`, `contacts`, `deals`, `tickets` | arrays of record ids | each record |
| `lists` | array of list ids | each member of each list |
| `searches` | array of `{"object_type": "contacts", "filter_groups": [...]}` | each hit of a CRM search of companies, contacts, deals or tickets; `filter_groups` is HubSpot's `filterGroups`, sent as written |
| `properties` | object of object type to property names, optional | extra properties to read, such as `{"contacts": ["jobtitle"]}`; absent reads HubSpot's default properties |

Every record a collect selects is read with the records associated with it,
one hop: its contacts, companies, deals, tickets, calls, emails, meetings,
notes and tasks. The associated records' own associations are not read.

A search is refused before any request when it has no filter, more than five
filter groups, more than six filters in a group, more than 18 filters in all,
or a body over 3,000 characters, HubSpot's own limits. A search with more than
HubSpot's 10,000 results per query is read on in `hs_object_id` windows.

```json
{"companies": ["9876543210"]}
```

A 429 is waited out the way HubSpot signals it: the
`X-HubSpot-RateLimit-Interval-Milliseconds` window for the per-app limit, one
second for a search; searches are sent at no more than five a second, which is
HubSpot's whole per-account search budget, so another integration searching the
same account makes these searches wait and can end them rate-limited. A read
still limited after three requests or twenty seconds of waiting, a spent daily
limit, an account migration (477) and a 429 HubSpot gives no wait for are kept
as far as they got and the collection is sent as incomplete. A collection is
also incomplete when an associated record does not read, an associations batch
answers with errors for some inputs, a server error interrupts a read, or the
run is interrupted. An incomplete collection removes nothing from the graph.

## What it produces

| Node type | What it is |
|---|---|
| `hubspot-contact`, `hubspot-company`, `hubspot-deal`, `hubspot-ticket` | a CRM record |
| `hubspot-call`, `hubspot-email`, `hubspot-meeting`, `hubspot-note`, `hubspot-task` | an engagement; its body is the node's `content` |
| `hubspot-list` | a list the collect named |

A record carries `record_id`, `object_type`, `created_at`, `updated_at`,
`archived` and `property:<name>` for every property it was read with; a list
carries `list_id` and `object_type_id`.

| Edge type | From | To |
|---|---|---|
| `ASSOCIATED_WITH` | a record | a record associated with it; the edge's `evidence` is the association types as JSON (`category`, `typeId`, `label`) |
| `HAS_MEMBER` | a list | each of its members |

Node ids are `hubspot:<object type>:<record id>` (a contact and a company with
the same record id are two nodes) and `hubspot:list:<list id>`.

A node carries no `summary`. This collector writes none, so a node is embedded
and keyword-indexed from its name and its `content`.

It declares no context from other graphs.
