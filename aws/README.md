# aws collector

A knowledge collector for an AWS account. It is a program you run by hand or
from a scheduler: it registers its graph type with a running knowledge client,
enumerates the account's resources and the relationships among them, sends what
it found as one collection, and exits.

It reads. It creates nothing, changes nothing and deletes nothing in the account,
and it never reads a secret's value.

## Running it

```bash
export AWS_PROFILE=production                      # or any other source the AWS default chain reads
export KNOWLEDGE_CLIENT_URL=http://127.0.0.1:15023
export KNOWLEDGE_COLLECTOR_TOKEN=...               # the graph's token, from Fulminate Desktop
knowledge-collector-aws --graph-name 123456789012 --params '{"region": "eu-west-1"}'
```

| Flag | Variable | What it is |
|---|---|---|
| `--client-url URL` | `KNOWLEDGE_CLIENT_URL` | the knowledge client's address on this machine: a loopback address (127.0.0.0/8, ::1) or localhost, with no user or password (required) |
| `--token-file PATH` or `--token TOKEN` | `KNOWLEDGE_COLLECTOR_TOKEN` | the graph's token; `--token` is visible to other processes on the machine |
| `--graph-name NAME` | | the graph inside the type this collection is of, conventionally the AWS account id (required) |
| `--graph-type NAME` | | the graph type to register and collect into (default `aws`) |
| `--params JSON` or `--params-file PATH` | | the params below, as one JSON object |
| `--embeddable` | | register the graph as embeddable; this collector suggests it |
| `--settings-file PATH` | | register these settings (protobuf JSON) in place of the collector's own |
| `--print-settings` | | print the settings a run would register, and exit |
| `--version`, `--describe-summary`, `--help` | | print and exit |

The first run with no graph token registers the graph type and exits 2: the
token is provided once, by Fulminate Desktop's Collectors page. The exit status
is 0 when the collection was accepted, 1 when it was refused or the walk
failed, and 2 when a setting is missing or malformed, named on stderr.

## Credentials and the environment

Credentials come from the AWS default credential chain, which reads this
program's own environment and files exactly as the AWS CLI on the same machine
does: `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY` and `AWS_SESSION_TOKEN`;
`AWS_PROFILE` with the shared `~/.aws/config` and `~/.aws/credentials` files
(found through `HOME`, `USERPROFILE` on Windows, or `AWS_CONFIG_FILE` and
`AWS_SHARED_CREDENTIALS_FILE`); SSO sessions; `AWS_WEB_IDENTITY_TOKEN_FILE` and
`AWS_ROLE_ARN`; the container credential endpoint; and the instance metadata
service. The program takes no credential of its own on a flag or in a file.

The region is `params.region` when given, else `AWS_REGION`, `AWS_DEFAULT_REGION`
or the active profile's region. Every other setting the AWS SDK for Go v2 reads
from the environment applies too, among them `AWS_ENDPOINT_URL` and the
per-service `AWS_ENDPOINT_URL_<SERVICE>` overrides, `AWS_CA_BUNDLE`,
`AWS_USE_FIPS_ENDPOINT`, `AWS_USE_DUALSTACK_ENDPOINT` and `AWS_MAX_ATTEMPTS`, and
the standard proxy (`HTTPS_PROXY`, `NO_PROXY`) and trust-root (`SSL_CERT_FILE`,
`SSL_CERT_DIR`) variables.

## Params

`params` is optional, and a key the collector does not take is refused by name.

| Param | Type | What it selects |
|---|---|---|
| `region` | AWS region name, optional | the region to walk; default the credential chain's region |
| `account` | 12-digit account id, optional | a guard: the collect is refused when the credentials resolve to a different account, since this collector assumes no role |

```json
{"region": "eu-west-1", "account": "123456789012"}
```

## What it produces

One node type, `cloud-resource`. What KIND of resource a node is rides in its
`resource_type` metadata, which is what a query selects on: 53 values, from
`ec2-instance` and `s3-bucket` through `iam-role` to `apigw:httpapi`. Every node
carries `resource_type` and `account` metadata, and `region` when the resource
has one. Its `summary` is a one-line description written by the walk and its
`content` is the resource's detail as JSON.

**One resource type is not collected: `ses-receipt-rule`.** The AWS SDK v2 `sesv2`
package this collector is built on carries no receipt-rule operation at all;
receipt rules are only reachable through the v1 `ses` API, which this module does
not depend on. So SES identities are collected and SES receipt rules are not. The
gap is declared in the source rather than left as a discrepancy, and a test reds
if a future SDK gains the operation.

A node's id is the resource's real ARN wherever AWS returns one. Two id forms
are composed, because the API returns no ARN for them:

- `aws:cidr:<cidr>` — a sentinel standing for a CIDR block a security-group or
  network-ACL rule references, so both ends of an ALLOWS edge are nodes.
- `aws:dynamodb:pitr/<table>` — point-in-time recovery, which is a table setting
  rather than an API object.

33 edge relationships, among them `USES_SECURITY_GROUP`, `ASSUMES_ROLE`,
`ENCRYPTS_WITH`, `ALLOWS_INGRESS_FROM`, `TRUSTS` and `WORKLOAD_IDENTITY`.

Some edges point at things this account does not contain, deliberately: a rule
referencing another account's security group, a role trusting another account's
principal, an IRSA binding naming a Kubernetes ServiceAccount. Those are real
relationships, and the far end resolves when the other graph is collected.

The node and edge types are declared when the graph type is registered, and a
collection carrying a type outside them is refused by name. It declares no
context from other graphs.

## Failure

A missing or unusable credential fails the collect, naming every source the
default chain tried. Nothing is written.

A single service failing — one denied permission, one throttle that outlasts the
SDK's own retries — does NOT fail the collect. The collection is sent with what
was enumerated, marked incomplete, which is what stops the knowledge client
treating everything the failed service would have named as deleted. The failed
services are named in the collection's incomplete reason, which the program
also prints.

The same holds one level down. Several resource types need a second, per-resource
call: a load balancer's listeners, a domain's base-path mappings, an event rule's
targets, a task definition's images, a table's backup setting, a certificate's
validation. If one of those is denied while the service itself lists fine, the
walk keeps everything it read AND still marks the collection incomplete, naming
the operation. That matters more than it sounds: a complete collection replaces
the account's graph wholesale, so a read that failed quietly would not just be
missing for one collect, it would DELETE what the previous collect found.

The practical consequence for an IAM policy: a narrower policy costs you edges and
marks collections incomplete, rather than silently shrinking your graph.

An empty account is a complete walk, not a failed one.

## Building

```
cd cmd/collectors/aws && go build -o knowledge-collector-aws .
```
