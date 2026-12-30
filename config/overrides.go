/*
Copyright 2026 The polarpoint.io authors.
*/

package config

import (
	"github.com/crossplane/upjet/v2/pkg/config"
)

// The short API groups this provider publishes, under anthropic.crossplane.io.
const (
	groupOrganization = "organization"
	groupAgents       = "agents"
)

// groupKindOverrides maps a Terraform resource name onto the short API group
// and kind its CRD should use. Kinds leave out the "beta_" of the Terraform
// name.
var groupKindOverrides = map[string]struct {
	group string
	kind  string
}{
	// organization.anthropic.crossplane.io
	"anthropic_workspace":       {group: groupOrganization, kind: "Workspace"},
	"anthropic_service_account": {group: groupOrganization, kind: "ServiceAccount"},

	// agents.anthropic.crossplane.io
	"anthropic_beta_vault_credential": {group: groupAgents, kind: "VaultCredential"},
}

// GroupKindOverrides returns a ResourceOption that applies the group and kind
// overrides in groupKindOverrides.
func GroupKindOverrides() config.ResourceOption {
	return func(r *config.Resource) {
		if o, ok := groupKindOverrides[r.Name]; ok {
			r.ShortGroup = o.group
			r.Kind = o.kind
		}
	}
}

// DropGeneratedExamples returns a ResourceOption that stops Upjet deriving
// example manifests from the Terraform docs. It renders single nested blocks as
// lists, which the CRDs reject, and mixes up reference labels. The manifests in
// examples/ cover every kind instead.
func DropGeneratedExamples() config.ResourceOption {
	return func(r *config.Resource) {
		if r.MetaResource != nil {
			r.MetaResource.Examples = nil
		}
	}
}
