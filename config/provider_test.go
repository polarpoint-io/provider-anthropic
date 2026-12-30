/*
Copyright 2026 The polarpoint.io authors.
*/

package config

import (
	"encoding/json"
	"slices"
	"testing"
)

// superseded lists the resources that the Terraform provider also offers under
// a stable name. This provider only offers the stable one.
var superseded = []string{
	"anthropic_beta_skill",
	"anthropic_beta_telemetry_destination",
	"anthropic_beta_rbac_group",
	"anthropic_beta_rbac_group_member",
}

// pending lists the resources that this provider does not offer yet.
var pending = []string{
	"anthropic_beta_agent",
	"anthropic_beta_bedrock_agent",
	"anthropic_beta_bedrock_memory",
	"anthropic_beta_bedrock_memory_store",
	"anthropic_beta_claude_tag_bundle_target",
	"anthropic_beta_claude_tag_slack_channel",
	"anthropic_beta_claude_tag_slack_workspace",
	"anthropic_beta_deployment",
	"anthropic_beta_environment",
	"anthropic_beta_external_storage",
	"anthropic_beta_memory",
	"anthropic_beta_memory_store",
	"anthropic_beta_organization_webhook",
	"anthropic_beta_spend_limit",
	"anthropic_beta_tunnel",
	"anthropic_beta_tunnel_certificate",
	"anthropic_beta_vault",
	"anthropic_beta_workspace",
	"anthropic_compliance_settings",
	"anthropic_external_key",
	"anthropic_federation_issuer",
	"anthropic_federation_rule",
	"anthropic_federation_rule_workspace",
	"anthropic_rbac_group",
	"anthropic_rbac_group_member",
	"anthropic_skill",
	"anthropic_telemetry_destination",
	"anthropic_workspace_member",
	"anthropic_workspace_service_account",
}

// TestEveryTerraformResourceIsAccountedFor fails when a new version of the
// Terraform provider adds or removes a resource, or when a table here is stale.
func TestEveryTerraformResourceIsAccountedFor(t *testing.T) {
	var doc struct {
		ProviderSchemas map[string]struct {
			ResourceSchemas map[string]json.RawMessage `json:"resource_schemas"`
		} `json:"provider_schemas"`
	}
	if err := json.Unmarshal([]byte(providerSchema), &doc); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, p := range doc.ProviderSchemas {
		for name := range p.ResourceSchemas {
			seen++
			_, named := ExternalNameConfigs[name]
			_, grouped := groupKindOverrides[name]
			if named != grouped {
				t.Errorf("%s: external name configured = %v, group and kind configured = %v", name, named, grouped)
			}
			n := 0
			for _, in := range []bool{named, slices.Contains(superseded, name), slices.Contains(pending, name)} {
				if in {
					n++
				}
			}
			if n != 1 {
				t.Errorf("%s must be in exactly one of ExternalNameConfigs, superseded and pending, but is in %d", name, n)
			}
		}
	}
	if want := len(ExternalNameConfigs) + len(superseded) + len(pending); seen != want {
		t.Errorf("schema has %d resources, the tables have %d", seen, want)
	}
}

func TestConfiguredResourcesAreGenerated(t *testing.T) {
	for scope, got := range map[string]int{
		"cluster":    len(GetProvider().Resources),
		"namespaced": len(GetProviderNamespaced().Resources),
	} {
		if got != len(ExternalNameConfigs) {
			t.Errorf("%s: %d resources, want %d", scope, got, len(ExternalNameConfigs))
		}
	}
}
