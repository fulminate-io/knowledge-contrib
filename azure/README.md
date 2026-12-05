# Azure collector

A knowledge collector for an Azure subscription. It is a program you run by
hand or from a scheduler: it registers its graph type with a running knowledge
client, walks the subscription through the Azure Resource Manager APIs, sends
the subscription's resources and the relationships between them as one
collection, and exits.

It authenticates only through the Azure default credential chain, reading the
environment it runs in and the sign-in of the Azure command-line tools. It is
passed no credential by anything.

## Running it

```bash
az login                                           # or any other arm of the default chain
export KNOWLEDGE_CLIENT_URL=http://127.0.0.1:15023
export KNOWLEDGE_COLLECTOR_TOKEN=...               # the graph's token, from Fulminate Desktop
knowledge-collector-azure --graph-name 00000000-0000-0000-0000-000000000000
```

| Flag | Variable | What it is |
|---|---|---|
| `--client-url URL` | `KNOWLEDGE_CLIENT_URL` | the knowledge client's address on this machine: a loopback address (127.0.0.0/8, ::1) or localhost, with no user or password (required) |
| `--token-file PATH` or `--token TOKEN` | `KNOWLEDGE_COLLECTOR_TOKEN` | the graph's token; `--token` is visible to other processes on the machine |
| `--graph-name NAME` | | the graph inside the type this collection is of; it is the subscription walked unless `params.subscription_id` names another (required) |
| `--graph-type NAME` | | the graph type to register and collect into (default `azure`) |
| `--params JSON` or `--params-file PATH` | | the params below, as one JSON object |
| `--embeddable` | | register the graph as embeddable; this collector suggests it |
| `--settings-file PATH` | | register these settings (protobuf JSON) in place of the collector's own |
| `--print-settings` | | print the settings a run would register, and exit |
| `--version`, `--describe-summary`, `--help` | | print and exit |

The first run with no graph token registers the graph type and exits 2: the
token is provided once, by Fulminate Desktop's Collectors page. The exit status
is 0 when the collection was accepted, 1 when it was refused or the walk
failed, and 2 when a setting is missing or malformed, named on stderr.

## Params

`params` is optional, and a key the collector does not take is refused by name.
No params key is a credential.

| Param | What it does |
| --- | --- |
| `subscription_id` | walks this subscription instead of the one the graph name names |
| `max_concurrency` | how many per-service walks run at once; 0 means the built-in bound |

## What each variable does

The Azure default credential chain and the transport beneath it read these from
the environment the program runs in.

| Variable | What it does |
| --- | --- |
| `AZURE_TENANT_ID` | the Entra tenant the service-principal and user credentials authenticate against |
| `AZURE_CLIENT_ID` | the application id of the service principal, or the user-assigned managed identity |
| `AZURE_CLIENT_SECRET` | the service-principal secret |
| `AZURE_CLIENT_CERTIFICATE_PATH` | the certificate file, for certificate authentication |
| `AZURE_CLIENT_CERTIFICATE_PASSWORD` | that file's password, when it is encrypted |
| `AZURE_CLIENT_SEND_CERTIFICATE_CHAIN` | sends the whole chain, which subject-name/issuer authentication requires |
| `AZURE_USERNAME` / `AZURE_PASSWORD` | the resource-owner-password arm of the chain |
| `AZURE_ADDITIONALLY_ALLOWED_TENANTS` | extra tenants a credential may acquire tokens for |
| `AZURE_AUTHORITY_HOST` | the Entra authority host, which a sovereign cloud changes |
| `AZURE_TOKEN_CREDENTIALS` | selects which arms of the default chain are built; set to an empty or unknown value, the chain refuses to build |
| `AZURE_FEDERATED_TOKEN_FILE` | the projected token workload identity exchanges |
| `AZURE_REGIONAL_AUTHORITY_NAME` | pins the token authority region |
| `IDENTITY_ENDPOINT`, `IDENTITY_HEADER` | the managed-identity endpoint injected by App Service, Container Apps and Arc, and its secret header |
| `IDENTITY_SERVER_THUMBPRINT` | the Service Fabric managed-identity server thumbprint |
| `IMDS_ENDPOINT` | the Azure Arc instance-metadata endpoint |
| `MSI_ENDPOINT`, `MSI_SECRET` | the legacy App Service managed-identity endpoint and its secret |
| `DEFAULT_IDENTITY_CLIENT_ID` | the client id a system-assigned-by-default host injects |
| `MSAL_FORCE_REGION`, `REGION_NAME` | region selection for the token authority |
| `AZURE_SDK_GO_LOGGING` | turns on the Azure SDK's own logging, which goes to stderr |
| `HTTPS_PROXY`, `HTTP_PROXY`, `NO_PROXY` and their lowercase spellings | the proxy this collector reaches the management plane through |
| `PATH` | how the Azure CLI, Azure Developer CLI and Azure PowerShell arms find the tool they shell out to |
| `HOME` | where those arms find their cached sign-in, on Linux and macOS (`AZURE_CONFIG_DIR` replaces it rather than adding to it) |
| `SSL_CERT_FILE`, `SSL_CERT_DIR` | the CA bundle, on Linux only; macOS verifies through the system keychain and Windows through its own store |
| `SYSTEMROOT` | **Windows only**: where the Windows developer-credential arm finds the shell it runs; without it that arm reports itself unavailable |
| `ProgramData` | **Windows only**: where the Azure Arc managed-identity path looks for its key file |

## What it collects

Every resource becomes one node of type `cloud-resource`, keyed by its Azure
resource id verbatim, carrying its Azure resource type under the metadata key
`resource_type` and its region under `region`. Fifty-one Azure resource types
are walked, across compute, networking, identity, storage, data, messaging, web
and monitoring. Each node's `summary` is a one-line description the walk writes,
and the graph is keyword-indexed from `summary`, `symbol_name` and `content`.

Some relationships name something Azure has no resource id for: an address range
in a security rule, a certificate authority, a queue named by a function's
trigger binding, a workload federated from outside Azure. Those become PROXY
nodes, carrying `collected: "false"` with the reason they were not enumerated
and what referenced them, so a gap in coverage reads differently from a gap in
the source data.

Twenty-eight relationship types are drawn. Four of them can only be derived
after the whole walk has run — reachability from security rules, cross-tenant
trust, container image lineage, and grants that terminate on a directory group —
and this collector derives them inside its own walk, because nothing enriches a
collector's graph afterwards.

The node and edge types are declared when the graph type is registered, and a
collection carrying a type outside them is refused by name. It declares no
context from other graphs.

## What it does when something goes wrong

Nothing is swallowed and nothing degrades quietly.

- **No credential** in the chain: the run is refused with an error naming the
  chain it tried, and exits 1. Nothing is written.
- **One service fails** mid-walk: the other services still run, the resources
  already gathered are sent, and the collection is marked INCOMPLETE naming
  every service that failed; the program prints the reason. That mark is what
  stops the knowledge client treating the resources this run could not read as
  deleted.
- **A relationship pass fails**: the same, as an incomplete collection naming
  the pass. It is never logged and forgotten.

## Building and testing

```
cd cmd/collectors/azure
go build ./...
go test ./...
```

The tests need no Azure subscription: every walk is driven from hand-built API
response values, and the program tests run this module's own test binary as the
program against a recording collector service rather than talking to Azure.
