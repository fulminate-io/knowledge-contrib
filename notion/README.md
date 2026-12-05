# notion collector

A knowledge collector for Notion. It is a program you run by hand or from a
scheduler: it registers its graph type with a running knowledge client, reads
the pages, databases, data sources and title searches you name, sends what it
read as one collection, and exits.

It reads. Every call it makes to Notion is an API read (a data source query and
a search are POSTs that read), with your own Notion token.

## Running it

```bash
export NOTION_API_KEY=ntn_...
export KNOWLEDGE_CLIENT_URL=http://127.0.0.1:15023
export KNOWLEDGE_COLLECTOR_TOKEN=...              # the graph's token, from Fulminate Desktop
knowledge-collector-notion --graph-name acme --params '{"pages": ["59833787-2cf9-4fdf-8782-e53db20768a5"]}'
```

| Flag | Variable | What it is |
|---|---|---|
| `--client-url URL` | `KNOWLEDGE_CLIENT_URL` | the knowledge client's address on this machine: a loopback address (127.0.0.0/8, ::1) or localhost (required) |
| `--token-file PATH` or `--token TOKEN` | `KNOWLEDGE_COLLECTOR_TOKEN` | the graph's token; `--token` is visible to other processes on the machine |
| `--graph-name NAME` | | the graph inside the type this collection is of, such as a workspace name (required) |
| `--graph-type NAME` | | the graph type to register and collect into (default `notion`) |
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

`NOTION_API_KEY` is the only variable the collector reads for Notion: a
personal access token, which acts as you and reads every page you can see, or
an internal connection token, which reads the pages shared with that
connection. A personal access token expires (7 days to 1 year) and has no
refresh; a collect with an expired, revoked or missing token fails and says so,
and the fix is a new token.

## Params

A collect names at least one target. A collect that names none is refused, and
a key the collector does not take is refused by name.

| Param | Type | What it selects |
|---|---|---|
| `pages` | array of page ids | each page: every block, recursively, and every unresolved comment on the page and its blocks |
| `descendants` | boolean, optional | also read every child page and child database of every page read, recursively |
| `databases` | array of database ids | every entry of every data source of each database |
| `data_sources` | array of `{"id": "<data source id>", "filter": {...}}` | every entry of the data source the optional Notion filter object selects; the filter is sent as written and may filter on properties, `created_time` or `last_edited_time` |
| `title_search` | array of query strings | every page and data source whose title matches; pages are read, data sources queried |

```json
{"pages": ["59833787-2cf9-4fdf-8782-e53db20768a5"], "descendants": true}
```

Each collect walks its targets completely: every page of every list, every
level of every block tree. A 429 or 529 is retried after the `Retry-After` Notion
names, up to three requests per read and two minutes of waiting in total; a read
still limited after that is kept as far as it got and the collection is sent as
incomplete with the path named. A data source query Notion caps at its result
limit is read on in `created_time` windows. A collection is incomplete whenever
a read did not return its whole scope: a capped query no window gets past, a
server error mid-read, a child page the token cannot read, or an interrupted
run. An incomplete collection removes nothing from the graph.

Resolved comments are not returned by Notion's API, so they are not collected.
A block type the API does not support (a form, a button) is listed on its page
in `unsupported_blocks`. A file Notion hosts reaches the graph by its caption or
name only, because its URL is a signed link that expires within an hour; an
external file keeps its URL.

## What it produces

| Node type | What it is | Metadata keys |
|---|---|---|
| `notion-page` | a page or a database entry; its block text, in document order, is the node's `content` | `page_id`, `url`, `created_time`, `last_edited_time`, `created_by`, `parent_type`, `parent_id`, `in_trash`, `unsupported_blocks`, and `property:<name>` for every property |
| `notion-database` | a database the collect read | `database_id`, `url`, `created_time`, `parent_type`, `parent_id` |
| `notion-data-source` | a data source of a database | `data_source_id`, `database_id` |
| `notion-comment` | an unresolved comment; its text is the node's `content` | `comment_id`, `page_id`, `block_id`, `discussion_id`, `created_time`, `created_by` |

| Edge type | From | To |
|---|---|---|
| `CHILD_OF` | a child page or child database | the page it sits in |
| `BELONGS_TO` | a data source, or a database entry | its database, or its data source |
| `COMMENTS_ON` | a comment | the page it, or its block, sits in |

Node ids are `notion:page:<id>`, `notion:database:<id>`,
`notion:data-source:<id>` and `notion:comment:<id>`.

A node carries no `summary`. This collector writes none, so a node is embedded
and keyword-indexed from its name and its `content`.

It declares no context from other graphs.
