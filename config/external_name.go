/*
Copyright 2026 The polarpoint.io authors.
*/

package config

import (
	"github.com/crossplane/upjet/v2/pkg/config"
)

// ExternalNameConfigs contains all external name configurations for this
// provider. The API assigns every ID, and the Terraform provider reports it as
// "id".
var ExternalNameConfigs = map[string]config.ExternalName{
	// organization
	// Workspace ID: wrkspc_01JwQvzr7rXLA5AGx3HKfFUJ
	"anthropic_workspace": identifierFromProvider("missing required workspace_id parameter"),
	// Service account ID: svac_01AbCdEf23GhIj
	"anthropic_service_account": identifierFromProvider("missing required service_account_id parameter"),

	// agents
	// Credential ID: vcrd_01AbCdEf23GhIj. The vault is a separate argument.
	"anthropic_beta_vault_credential": identifierFromProvider("missing required credential_id parameter"),
}

// ExternalNameConfigurations applies all external name configs listed in the
// table ExternalNameConfigs.
func ExternalNameConfigurations() config.ResourceOption {
	return func(r *config.Resource) {
		if e, ok := ExternalNameConfigs[r.Name]; ok {
			r.ExternalName = e
		}
	}
}

// ExternalNameConfigured returns the list of all resources whose external name
// is configured manually.
func ExternalNameConfigured() []string {
	l := make([]string, 0, len(ExternalNameConfigs))
	for name := range ExternalNameConfigs {
		// $ is added to match the exact string since the format is regex.
		l = append(l, name+"$")
	}
	return l
}
