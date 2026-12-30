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
	groupFederation   = "federation"
	groupAgents       = "agents"
	groupBedrock      = "bedrock"
	groupClaudeTag    = "claudetag"
)

// groupKindOverrides maps a Terraform resource name onto the short API group
// and kind its CRD should use. Kinds leave out the "beta_" of the Terraform
// name, except for BetaWorkspace, whose stable counterpart lacks some fields.
var groupKindOverrides = map[string]struct {
	group string
	kind  string
}{
	// organization.anthropic.crossplane.io
	"anthropic_workspace":                 {group: groupOrganization, kind: "Workspace"},
	"anthropic_beta_workspace":            {group: groupOrganization, kind: "BetaWorkspace"},
	"anthropic_workspace_member":          {group: groupOrganization, kind: "WorkspaceMember"},
	"anthropic_workspace_service_account": {group: groupOrganization, kind: "WorkspaceServiceAccount"},
	"anthropic_service_account":           {group: groupOrganization, kind: "ServiceAccount"},
	"anthropic_external_key":              {group: groupOrganization, kind: "ExternalKey"},
	"anthropic_beta_external_storage":     {group: groupOrganization, kind: "ExternalStorage"},
	"anthropic_telemetry_destination":     {group: groupOrganization, kind: "TelemetryDestination"},
	"anthropic_compliance_settings":       {group: groupOrganization, kind: "ComplianceSettings"},
	"anthropic_beta_spend_limit":          {group: groupOrganization, kind: "SpendLimit"},
	"anthropic_beta_organization_webhook": {group: groupOrganization, kind: "OrganizationWebhook"},
	"anthropic_rbac_group":                {group: groupOrganization, kind: "RBACGroup"},
	"anthropic_rbac_group_member":         {group: groupOrganization, kind: "RBACGroupMember"},

	// federation.anthropic.crossplane.io
	"anthropic_federation_issuer":         {group: groupFederation, kind: "FederationIssuer"},
	"anthropic_federation_rule":           {group: groupFederation, kind: "FederationRule"},
	"anthropic_federation_rule_workspace": {group: groupFederation, kind: "FederationRuleWorkspace"},

	// agents.anthropic.crossplane.io
	"anthropic_beta_agent":              {group: groupAgents, kind: "Agent"},
	"anthropic_beta_environment":        {group: groupAgents, kind: "Environment"},
	"anthropic_beta_vault":              {group: groupAgents, kind: "Vault"},
	"anthropic_beta_vault_credential":   {group: groupAgents, kind: "VaultCredential"},
	"anthropic_skill":                   {group: groupAgents, kind: "Skill"},
	"anthropic_beta_memory_store":       {group: groupAgents, kind: "MemoryStore"},
	"anthropic_beta_memory":             {group: groupAgents, kind: "Memory"},
	"anthropic_beta_deployment":         {group: groupAgents, kind: "Deployment"},
	"anthropic_beta_tunnel":             {group: groupAgents, kind: "Tunnel"},
	"anthropic_beta_tunnel_certificate": {group: groupAgents, kind: "TunnelCertificate"},

	// bedrock.anthropic.crossplane.io
	"anthropic_beta_bedrock_agent":        {group: groupBedrock, kind: "BedrockAgent"},
	"anthropic_beta_bedrock_memory_store": {group: groupBedrock, kind: "BedrockMemoryStore"},
	"anthropic_beta_bedrock_memory":       {group: groupBedrock, kind: "BedrockMemory"},

	// claudetag.anthropic.crossplane.io
	"anthropic_beta_claude_tag_slack_workspace": {group: groupClaudeTag, kind: "SlackWorkspace"},
	"anthropic_beta_claude_tag_slack_channel":   {group: groupClaudeTag, kind: "SlackChannel"},
	"anthropic_beta_claude_tag_bundle_target":   {group: groupClaudeTag, kind: "BundleTarget"},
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
