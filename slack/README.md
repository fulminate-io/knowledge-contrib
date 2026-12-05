# slack collector

A knowledge collector for Slack. It is a program you run by hand or from a
scheduler: it registers its graph type with a running knowledge client, reads
the channels, threads and searches you name, sends what it read as one
collection, and exits.

It reads. Every call it makes to Slack is a Web API read method, with your own
Slack token.

## Running it

```bash
export SLACK_TOKEN=xoxb-...                      # or a user token, xoxp-...
export KNOWLEDGE_CLIENT_URL=http://127.0.0.1:15023
export KNOWLEDGE_COLLECTOR_TOKEN=...              # the graph's token, from Fulminate Desktop
knowledge-collector-slack --graph-name acme --params '{"channels": ["C0123456789"]}'
```

| Flag | Variable | What it is |
|---|---|---|
| `--client-url URL` | `KNOWLEDGE_CLIENT_URL` | the knowledge client's address on this machine: a loopback address (127.0.0.0/8, ::1) or localhost (required) |
| `--token-file PATH` or `--token TOKEN` | `KNOWLEDGE_COLLECTOR_TOKEN` | the graph's token; `--token` is visible to other processes on the machine |
| `--graph-name NAME` | | the graph inside the type this collection is of, such as a workspace name (required) |
| `--graph-type NAME` | | the graph type to register and collect into (default `slack`) |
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

`SLACK_TOKEN` is the only variable the collector reads for Slack. A collect with
no token, or with one Slack refuses (`invalid_auth`, `not_authed`,
`token_revoked`, `token_expired`, `account_inactive`), fails and names the
cause.

Create a Slack app in your workspace and grant the scopes for the targets you
collect:

| Read | Scopes |
|---|---|
| channel history and thread replies | `channels:history`, `groups:history`, `im:history`, `mpim:history` (the ones for the conversation kinds you name) |
| channel names and topics | `channels:read`, `groups:read`, `im:read`, `mpim:read` |
| the users who posted | `users:read` |
| `params.search` | `search:read`, on a **user** token (`xoxp`) |

A bot token reads only the channels the bot is a member of; a user token reads
the public channels and the private ones its user belongs to. A missing scope
fails the collect, naming the method and the scopes it takes.

## Params

A collect names at least one target. A collect that names none is refused, and
a key the collector does not take is refused by name.

| Param | Type | What it selects |
|---|---|---|
| `channels` | array of conversation ids | every message of each channel, and every reply of every thread in it |
| `threads` | array of `{"channel": "<id>", "ts": "<parent ts>"}` | one thread each: its parent and every reply |
| `search` | array of query strings | every `search.messages` match of each query; Slack's own `in:`, `from:`, `before:`, `after:` modifiers work inside a query |
| `start_time` | RFC 3339 timestamp, optional | the window's start, inclusive, for every target |
| `end_time` | RFC 3339 timestamp, optional | the window's end, inclusive, for every target |

```json
{"channels": ["C0123456789"], "start_time": "2026-01-01T00:00:00Z"}
```

Each collect walks its targets completely: every history page, every reply page
and every search page. A 429 is retried after the `Retry-After` Slack names, up
to three requests per read and two minutes of waiting in total; a read still
rate-limited after that is kept as far as it got and the collection is sent as
incomplete with the method named. A collection is incomplete whenever a read
did not return its whole scope: a free-plan workspace whose history is cut off
(`is_limited`), a search whose reported total exceeds the matches read, a
server error mid-read, or an interrupted run. An incomplete collection removes
nothing from the graph.

## What it produces

| Node type | What it is | Metadata keys |
|---|---|---|
| `slack-channel` | a conversation the collect read | `channel_id`, `name`, `kind` (`channel`, `group`, `im`, `mpim`), `is_private`, `is_archived`, `topic`, `purpose`, `created` |
| `slack-message` | a message or a thread reply; the text is the node's `content` | `channel_id`, `ts`, `user`, `bot_id`, `username`, `subtype`, `thread_ts`, `reply_count`, `permalink` |
| `slack-user` | a user who posted a message the collect read | `user_id`, `team_id`, `name`, `real_name`, `display_name`, `title`, `tz`, `is_bot`, `deleted` |

| Edge type | From | To |
|---|---|---|
| `BELONGS_TO` | a message | its channel |
| `POSTED_BY` | a message | the user who posted it (a bot message, which names no user, has none) |
| `REPLIES_TO` | a thread reply | the thread's parent message |

Node ids are `slack:channel:<channel id>`, `slack:message:<channel id>:<ts>` and
`slack:user:<user id>`.

A node carries no `summary`. This collector writes none, so a node is embedded
and keyword-indexed from its name and its `content`.

It declares no context from other graphs.
