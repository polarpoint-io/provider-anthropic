# provider-anthropic

> [!IMPORTANT]
> **Unofficial provider.** This is a community project. It is not made, approved, endorsed or
> supported by Anthropic PBC. "Anthropic" and "Claude" are trademarks of their owner and are used here
> only to describe what the provider manages. Contact Anthropic support only about the Claude Platform
> itself, not about this provider.

> [!WARNING]
> **Alpha, and not released yet.** Every kind is `v1alpha1` and has only been run against a mock of the
> Anthropic API, not against a live organization. Deleting a workspace or a service account archives it
> permanently, so try this on an organization you can afford to clutter.

A [Crossplane](https://crossplane.io/) provider for the [Claude Platform](https://platform.claude.com),
generated with [Upjet](https://github.com/crossplane/upjet) from Anthropic's
[anthropics/anthropic](https://github.com/anthropics/terraform-provider-anthropic) Terraform provider,
v0.5.1.

It covers all 36 resources of that provider except four `beta_` ones that have a stable twin: `beta_skill`,
`beta_telemetry_destination`, `beta_rbac_group` and `beta_rbac_group_member`. Each kind is published as a
cluster-scoped CRD under `*.anthropic.crossplane.io` and a namespaced CRD under
`*.anthropic.m.crossplane.io`.

| Group | Kind | Terraform resource |
| --- | --- | --- |
| `organization` | Workspace | `anthropic_workspace` |
| `organization` | BetaWorkspace | `anthropic_beta_workspace` |
| `organization` | WorkspaceMember | `anthropic_workspace_member` |
| `organization` | WorkspaceServiceAccount | `anthropic_workspace_service_account` |
| `organization` | ServiceAccount | `anthropic_service_account` |
| `organization` | ExternalKey | `anthropic_external_key` |
| `organization` | ExternalStorage | `anthropic_beta_external_storage` |
| `organization` | TelemetryDestination | `anthropic_telemetry_destination` |
| `organization` | ComplianceSettings | `anthropic_compliance_settings` |
| `organization` | SpendLimit | `anthropic_beta_spend_limit` |
| `organization` | OrganizationWebhook | `anthropic_beta_organization_webhook` |
| `organization` | RBACGroup | `anthropic_rbac_group` |
| `organization` | RBACGroupMember | `anthropic_rbac_group_member` |
| `federation` | FederationIssuer | `anthropic_federation_issuer` |
| `federation` | FederationRule | `anthropic_federation_rule` |
| `federation` | FederationRuleWorkspace | `anthropic_federation_rule_workspace` |
| `agents` | Agent | `anthropic_beta_agent` |
| `agents` | Environment | `anthropic_beta_environment` |
| `agents` | Vault | `anthropic_beta_vault` |
| `agents` | VaultCredential | `anthropic_beta_vault_credential` |
| `agents` | Skill | `anthropic_skill` |
| `agents` | MemoryStore | `anthropic_beta_memory_store` |
| `agents` | Memory | `anthropic_beta_memory` |
| `agents` | Deployment | `anthropic_beta_deployment` |
| `agents` | Tunnel | `anthropic_beta_tunnel` |
| `agents` | TunnelCertificate | `anthropic_beta_tunnel_certificate` |
| `bedrock` | BedrockAgent | `anthropic_beta_bedrock_agent` |
| `bedrock` | BedrockMemoryStore | `anthropic_beta_bedrock_memory_store` |
| `bedrock` | BedrockMemory | `anthropic_beta_bedrock_memory` |
| `claudetag` | SlackWorkspace | `anthropic_beta_claude_tag_slack_workspace` |
| `claudetag` | SlackChannel | `anthropic_beta_claude_tag_slack_channel` |
| `claudetag` | BundleTarget | `anthropic_beta_claude_tag_bundle_target` |

To adopt an existing object, set `crossplane.io/external-name` to its ID. A kind that belongs to a parent,
such as VaultCredential, Memory or TunnelCertificate, also needs the parent's ID in its spec. The ID of a
WorkspaceMember or RBACGroupMember is the user's, that of a WorkspaceServiceAccount the service account's,
and that of a FederationRuleWorkspace the workspace's.

## Install

It needs Crossplane v2.

```yaml
apiVersion: pkg.crossplane.io/v1
kind: Provider
metadata:
  name: provider-anthropic
spec:
  package: ghcr.io/polarpoint-io/provider-anthropic:v0.1.0
```

## Credentials

The provider reads its configuration from a JSON secret whose keys are the argument names of the
Terraform provider.

| Key | Meaning |
| --- | --- |
| `organization_id` | UUID of the organization. Required, except on a cloud platform. The provider stops if the credential belongs to another one. |
| `api_key` | An API key or Admin API key. |
| `auth_token` | A bearer token. These are short-lived, so this suits tests more than a controller. |
| `profile` | Name of a workload identity federation profile that is mounted into the provider's pod. |
| `workspace_id` | Workspace to act in, for a key that is not scoped to one. |
| `base_url` | API base URL. |
| `platform` | `anthropic` (default), `aws`, `google_cloud` or `bedrock`. |
| `aws_region`, `aws_account_id`, `aws_profile`, `google_cloud_project`, `google_cloud_location` | Settings of those platforms. |

On the default platform, set exactly one of `api_key`, `auth_token` and `profile`. No single credential
fits every kind:

| Kind | Accepts |
| --- | --- |
| Workspace, BetaWorkspace | Admin API key, or a profile with the `org:admin` scope. A BetaWorkspace's `inferenceDataPrivacy` needs the credential of a user or service account. |
| ServiceAccount and the `federation` kinds | Only a profile (or token) with the `org:admin` scope. The API refuses every API key. |
| Other `organization` kinds | An organization-level credential. See Anthropic's list below. |
| The `agents` kinds, except the next row | Workspace-scoped API key, or a profile with the `workspace:developer` scope |
| Tunnel, TunnelCertificate | Only a profile (or token) with the `workspace:manage_tunnels` or `org:admin` scope |
| The `claudetag` kinds | Admin API key of an Enterprise organization |
| The `bedrock` kinds | `platform: bedrock`, `aws_region`, `aws_account_id` and the AWS credentials of the pod |

So most setups need more than one ProviderConfig. Anthropic documents the
[credentials for each resource](https://platform.claude.com/docs/en/cli-sdks-libraries/sdks/terraform/behavior#credentials-for-each-resource).
Profiles are passed through to the Terraform provider and are untested here, and so are the cloud
platforms, except for `bedrock` against the mock.

> [!CAUTION]
> `profile` and the cloud platforms use credentials that are mounted into the provider's pod. Whoever may
> create a ProviderConfig, including a namespaced one, can then act with them. Leave that right to
> administrators if you mount any.

```console
kubectl create secret generic anthropic-creds -n crossplane-system \
  --from-literal=credentials='{"organization_id":"'"$ORGANIZATION_ID"'","api_key":"'"$ANTHROPIC_ADMIN_KEY"'"}'
```

Namespaced managed resources use a `ClusterProviderConfig` or a namespaced `ProviderConfig` in the
`anthropic.m.crossplane.io` group. Cluster-scoped ones use a `ProviderConfig` in
`anthropic.crossplane.io`. [examples/](examples/) has manifests for all of them, and for every kind in
both scopes.

## Behaviour to know about

- **Deletion protection.** Kinds with a `deletionProtection` field, such as Workspace, ServiceAccount,
  Agent and Vault, are protected unless it is `false`. Deleting a protected resource is refused and
  reported on the resource. Set `deletionProtection: false`, before or after the delete, and it goes
  through. The Terraform provider would read the flag from state, which Crossplane no longer updates once a
  resource is being deleted, so this provider passes it the flag from `spec`
  ([adapter.go](internal/clients/adapter.go)).
- **Deletes that archive.** The API archives workspaces, service accounts, federation issuers and rules,
  agents, deployments, tunnels and tunnel certificates. That is permanent.
- **Deletes that do nothing.** Deleting a ComplianceSettings or a SlackWorkspace leaves the settings as they
  are, because the API cannot delete them. Creating one overwrites the settings that exist.
- **SlackWorkspace needs its ID.** Connecting Slack creates the workspace, so set
  `crossplane.io/external-name` to its `slws_...` ID.
- **Workspace or BetaWorkspace.** The beta kind has more fields. Do not manage one workspace with both.
- **Skill files are inline.** The Terraform provider's `file.source` reads a file from the disk it runs on,
  which here is the provider's pod, so this provider leaves the field out.
- **Archived outside Crossplane.** An archived object counts as gone, so the provider creates a new
  one with the same settings and a new ID.
- **Rotating secrets.** Fields that end in `WoSecretRef`, for example on VaultCredential and
  TelemetryDestination, are read from Kubernetes Secrets and never written to spec or status. The API does
  not return them either, so a changed Secret goes unnoticed. Change the matching `...WoVersion` field, for
  example `tokenWoVersion`, to send the new value.
- **Immutable fields.** Where Terraform would replace an object, for example when a service account is
  renamed, the provider refuses the change. Delete the resource and create a new one.

## Development

The Terraform provider runs inside this provider's process through Upjet's Terraform Plugin Framework
support. The image has no Terraform CLI.

Upstream keeps its provider in a Go `internal` package, so `third_party/terraform-provider-anthropic`
holds a copy made by [hack/sync-terraform-provider.sh](hack/sync-terraform-provider.sh).

To move to a new release, change `TERRAFORM_PROVIDER_VERSION` in the Makefile and run:

```console
make submodules
make generate
go mod tidy
```

`make generate` fetches the provider schema and docs, refreshes the vendored copy, then runs the Upjet
pipeline, controller-gen and angryjet. New resources need an entry in
[config/external_name.go](config/external_name.go) and [config/overrides.go](config/overrides.go), their
references in [config/resources.go](config/resources.go), and an example in both scopes. The tests fail
until every resource is accounted for.

`internal/clients/all_kinds_test.go` runs every namespaced example through create, a provider restart, an
update and delete with the real reconcile client and Terraform provider, against a mock API.

```console
make run           # run against the current kubeconfig
make build         # build the binary, image and package
make test.envtest  # run the binary against a Kubernetes API server and the mock API
make local-deploy  # install into a kind cluster
```

End-to-end tests with uptest need a real organization. Put the credentials JSON in
`UPTEST_CLOUD_CREDENTIALS`, list the examples to run in `UPTEST_EXAMPLE_LIST`, then run `make e2e`.

## Report a bug

Open an [issue](https://github.com/polarpoint-io/provider-anthropic/issues).
