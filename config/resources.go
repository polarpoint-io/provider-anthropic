/*
Copyright 2026 The polarpoint.io authors.
*/

package config

import (
	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// references maps the fields that hold the ID of another object onto the
// Terraform resource that manages it, by the resource that has the field.
var references = map[string]map[string]string{
	"anthropic_beta_workspace": {
		"external_key_id": "anthropic_external_key",
		"inference_data_privacy.safeguards_storage.external.external_storage_id":  "anthropic_beta_external_storage",
		"inference_data_privacy.transcripts_storage.external.external_storage_id": "anthropic_beta_external_storage",
	},
	"anthropic_workspace":        {"external_key_id": "anthropic_external_key"},
	"anthropic_workspace_member": {"workspace_id": "anthropic_workspace"},
	"anthropic_workspace_service_account": {
		"workspace_id":       "anthropic_workspace",
		"service_account_id": "anthropic_service_account",
	},
	"anthropic_telemetry_destination": {
		"workspaces.include.workspace_ids": "anthropic_workspace",
		"workspaces.exclude.workspace_ids": "anthropic_workspace",
	},
	"anthropic_beta_spend_limit":  {"scope.workspace.workspace_id": "anthropic_workspace"},
	"anthropic_rbac_group_member": {"rbac_group_id": "anthropic_rbac_group"},
	"anthropic_federation_rule": {
		"issuer_id":    "anthropic_federation_issuer",
		"workspace_id": "anthropic_workspace",
		"target.service_account.service_account_id": "anthropic_service_account",
	},
	"anthropic_federation_rule_workspace": {
		"federation_rule_id": "anthropic_federation_rule",
		"workspace_id":       "anthropic_workspace",
	},
	"anthropic_beta_agent": {
		"skills.custom.skill_id":                 "anthropic_skill",
		"multiagent.coordinator.agents.agent.id": "anthropic_beta_agent",
		"multiagent.multiagent_20261001.subagents.enabled.predefined_agents.agent.id": "anthropic_beta_agent",
		"multiagent.multiagent_20261001.workflows.enabled.predefined_agents.agent.id": "anthropic_beta_agent",
	},
	"anthropic_beta_vault_credential": {"vault_id": "anthropic_beta_vault"},
	"anthropic_beta_memory":           {"memory_store_id": "anthropic_beta_memory_store"},
	"anthropic_beta_deployment": {
		"agent.agent.id":                         "anthropic_beta_agent",
		"environment_id":                         "anthropic_beta_environment",
		"vault_ids":                              "anthropic_beta_vault",
		"resources.memory_store.memory_store_id": "anthropic_beta_memory_store",
	},
	"anthropic_beta_tunnel_certificate":         {"tunnel_id": "anthropic_beta_tunnel"},
	"anthropic_beta_bedrock_agent":              {"multiagent.coordinator.agents.agent.id": "anthropic_beta_bedrock_agent"},
	"anthropic_beta_bedrock_memory":             {"memory_store_id": "anthropic_beta_bedrock_memory_store"},
	"anthropic_beta_claude_tag_slack_workspace": {"settings.environment_id": "anthropic_beta_environment"},
	"anthropic_beta_claude_tag_slack_channel":   {"settings.environment_id": "anthropic_beta_environment"},
	"anthropic_beta_claude_tag_bundle_target": {
		"slack_workspace_id": "anthropic_beta_claude_tag_slack_workspace",
		"slack_channel_id":   "anthropic_beta_claude_tag_slack_channel",
	},
}

func configureReferences(p *ujconfig.Provider) {
	for name, fields := range references {
		p.AddResourceConfigurator(name, func(r *ujconfig.Resource) {
			for field, target := range fields {
				r.References[field] = ujconfig.Reference{TerraformName: target}
			}
		})
	}
}

// configureSkill takes away file.source. It names a file on the disk that the
// Terraform provider runs on, which here is the provider's own pod: anybody who
// can create a Skill could publish the pod's credentials with it.
func configureSkill(p *ujconfig.Provider) {
	p.AddResourceConfigurator("anthropic_skill", func(r *ujconfig.Resource) {
		if file, ok := r.TerraformResource.Schema["file"].Elem.(*schema.Resource); ok {
			delete(file.Schema, "source")
		}
	})
}

// Synchronous makes the controllers wait for the API, which answers at once.
// Upjet's default is to create in the background and to keep the new ID in
// memory until the next reconcile. One that overlaps with the create can lose
// the ID, and the provider then creates the object a second time.
func Synchronous() ujconfig.ResourceOption {
	return func(r *ujconfig.Resource) { r.UseAsync = false }
}
