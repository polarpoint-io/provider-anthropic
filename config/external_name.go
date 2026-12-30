/*
Copyright 2026 The polarpoint.io authors.
*/

package config

import (
	"github.com/crossplane/upjet/v2/pkg/config"
)

// ExternalNameConfigs contains all external name configurations for this
// provider. The Terraform provider reports the ID of most objects as "id".
// Objects with a parent take the parent's ID as a separate argument.
var ExternalNameConfigs = map[string]config.ExternalName{
	// organization
	"anthropic_workspace":                 identifierFromProvider("missing required workspace_id parameter"),
	"anthropic_beta_workspace":            identifierFromProvider("missing required workspace_id parameter"),
	"anthropic_workspace_member":          config.IdentifierFromProvider,
	"anthropic_workspace_service_account": config.IdentifierFromProvider,
	"anthropic_service_account":           identifierFromProvider("missing required service_account_id parameter"),
	"anthropic_external_key":              identifierFromProvider("missing required external_key_id parameter"),
	"anthropic_beta_external_storage":     identifierFromProvider("missing required external_storage_id parameter"),
	"anthropic_telemetry_destination":     identifierFromProvider("missing required destination_id parameter"),
	"anthropic_compliance_settings":       complianceSettings(),
	"anthropic_beta_spend_limit":          identifierFromProvider("missing required spend_limit_id parameter"),
	"anthropic_beta_organization_webhook": identifierFromProvider("missing required webhook_endpoint_id parameter"),
	"anthropic_rbac_group":                identifierFromProvider("missing required rbac_group_id parameter"),
	"anthropic_rbac_group_member":         config.IdentifierFromProvider,

	// federation
	"anthropic_federation_issuer":         identifierFromProvider("missing required federation_issuer_id parameter"),
	"anthropic_federation_rule":           identifierFromProvider("missing required federation_rule_id parameter"),
	"anthropic_federation_rule_workspace": config.IdentifierFromProvider,

	// agents
	"anthropic_beta_agent":              identifierFromProvider("missing required agent_id parameter"),
	"anthropic_beta_environment":        identifierFromProvider("missing required environment_id parameter"),
	"anthropic_beta_vault":              identifierFromProvider("missing required vault_id parameter"),
	"anthropic_beta_vault_credential":   identifierFromProvider("missing required credential_id parameter"),
	"anthropic_skill":                   identifierFromProvider("missing required skill_id parameter"),
	"anthropic_beta_memory_store":       identifierFromProvider("missing required memory_store_id parameter"),
	"anthropic_beta_memory":             identifierFromProvider("missing required memory_id parameter"),
	"anthropic_beta_deployment":         identifierFromProvider("missing required deployment_id parameter"),
	"anthropic_beta_tunnel":             identifierFromProvider("missing required tunnel_id parameter"),
	"anthropic_beta_tunnel_certificate": identifierFromProvider("missing required certificate_id parameter"),

	// bedrock
	"anthropic_beta_bedrock_agent":        identifierFromProvider("missing required agent_id parameter"),
	"anthropic_beta_bedrock_memory_store": identifierFromProvider("missing required memory_store_id parameter"),
	"anthropic_beta_bedrock_memory":       identifierFromProvider("missing required memory_id parameter"),

	// claudetag
	"anthropic_beta_claude_tag_slack_workspace": slackWorkspace(),
	"anthropic_beta_claude_tag_slack_channel":   identifierFromProvider("missing required id parameter"),
	"anthropic_beta_claude_tag_bundle_target":   identifierFromProvider("missing required target_id parameter"),
}

// complianceSettings names the settings of the organization, which exist
// exactly once and have no ID.
func complianceSettings() config.ExternalName {
	e := config.IdentifierFromProvider
	e.GetExternalNameFn = func(map[string]any) (string, error) { return "compliance-settings", nil }
	return e
}

// slackWorkspace identifies a Slack workspace by the ID in the external name
// annotation. Connecting Slack creates it; the provider only manages its
// settings. The ID says nothing about the resource's name, so there is no
// default.
func slackWorkspace() config.ExternalName {
	e := config.ParameterAsIdentifier("id")
	e.DisableNameInitializer = true
	return e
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
