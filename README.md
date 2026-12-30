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

It covers 3 of that provider's 36 resources so far. Each is published as a cluster-scoped CRD under
`*.anthropic.crossplane.io` and a namespaced CRD under `*.anthropic.m.crossplane.io`. The rest are
listed in [config/provider_test.go](config/provider_test.go).

| Group | Kind | Terraform resource | External name |
| --- | --- | --- | --- |
| `organization` | Workspace | `anthropic_workspace` | `wrkspc_...` |
| `organization` | ServiceAccount | `anthropic_service_account` | `svac_...` |
| `agents` | VaultCredential | `anthropic_beta_vault_credential` | `vcrd_...` |

To adopt an existing object, set `crossplane.io/external-name` to its ID. A VaultCredential also needs
its `vaultId`.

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
| Workspace | Admin API key, or a profile with the `org:admin` scope |
| ServiceAccount | Only a profile (or token) with the `org:admin` scope. The API refuses every API key. |
| VaultCredential | Workspace-scoped API key, or a profile with the `workspace:developer` scope |

So most setups need two ProviderConfigs. Anthropic documents the
[credentials for each resource](https://platform.claude.com/docs/en/cli-sdks-libraries/sdks/terraform/behavior#credentials-for-each-resource).
Profiles and the cloud platforms are passed through to the Terraform provider and are untested here.

```console
kubectl create secret generic anthropic-creds -n crossplane-system \
  --from-literal=credentials='{"organization_id":"'"$ORGANIZATION_ID"'","api_key":"'"$ANTHROPIC_ADMIN_KEY"'"}'
```

Namespaced managed resources use a `ClusterProviderConfig` or a namespaced `ProviderConfig` in the
`anthropic.m.crossplane.io` group. Cluster-scoped ones use a `ProviderConfig` in
`anthropic.crossplane.io`. [examples/](examples/) has manifests for all of them, and for every kind in
both scopes.

## Behaviour to know about

- **Deletion protection.** Workspace and ServiceAccount are protected unless `deletionProtection` is
  `false`. Deleting a protected resource is refused and reported on the resource. Set
  `deletionProtection: false`, before or after the delete, and it goes through. The Terraform provider
  would read the flag from state, which Crossplane no longer updates once a resource is being deleted,
  so this provider passes it the flag from `spec`
  ([deletion_protection.go](internal/clients/deletion_protection.go)).
- **Archived outside Crossplane.** An archived workspace or service account counts as gone, so the
  provider creates a new one with the same settings and a new ID.
- **Rotating secrets.** A VaultCredential reads its secrets from Kubernetes Secrets and never writes them
  to its spec or status. The API does not return them either, so a changed Secret goes unnoticed. Change
  the matching `...WoVersion` field, for example `tokenWoVersion`, to send the new value.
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
[config/external_name.go](config/external_name.go) and [config/overrides.go](config/overrides.go), and
to be taken off the `pending` list in [config/provider_test.go](config/provider_test.go), whose tests
fail until every resource is accounted for.

`internal/clients/lifecycle_test.go` runs each kind through create, a provider restart, update and delete
with the real reconcile client and Terraform provider, against a mock API.

```console
make run           # run against the current kubeconfig
make build         # build the binary, image and package
make local-deploy  # install into a kind cluster
```

End-to-end tests with uptest need a real organization. Put the credentials JSON in
`UPTEST_CLOUD_CREDENTIALS`, list the examples to run in `UPTEST_EXAMPLE_LIST`, then run `make e2e`.

## Report a bug

Open an [issue](https://github.com/polarpoint-io/provider-anthropic/issues).
