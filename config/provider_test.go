/*
Copyright 2026 The polarpoint.io authors.
*/

package config

import (
	"encoding/json"
	"slices"
	"testing"

	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// superseded lists the resources that the Terraform provider also offers under
// a stable name. This provider only offers the stable one.
var superseded = []string{
	"anthropic_beta_skill",
	"anthropic_beta_telemetry_destination",
	"anthropic_beta_rbac_group",
	"anthropic_beta_rbac_group_member",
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
			for _, in := range []bool{named, slices.Contains(superseded, name)} {
				if in {
					n++
				}
			}
			if n != 1 {
				t.Errorf("%s must be in exactly one of ExternalNameConfigs and superseded, but is in %d", name, n)
			}
		}
	}
	if want := len(ExternalNameConfigs) + len(superseded); seen != want {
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

// TestSkillTakesNoFilesFromDisk guards the provider's pod: the Terraform
// provider reads the file that source names and uploads it.
func TestSkillTakesNoFilesFromDisk(t *testing.T) {
	for name, p := range map[string]*ujconfig.Provider{"Cluster": GetProvider(), "Namespaced": GetProviderNamespaced()} {
		file := p.Resources["anthropic_skill"].TerraformResource.Schema["file"].Elem.(*schema.Resource)
		if _, ok := file.Schema["content"]; !ok {
			t.Errorf("%s: file has no content: the test looks in the wrong place", name)
		}
		if _, ok := file.Schema["source"]; ok {
			t.Errorf("%s: file.source is exposed", name)
		}
	}
}

// TestEveryResourceIsSynchronous keeps creates from losing the new ID.
func TestEveryResourceIsSynchronous(t *testing.T) {
	for _, p := range []*ujconfig.Provider{GetProvider(), GetProviderNamespaced()} {
		for name, r := range p.Resources {
			if r.UseAsync {
				t.Errorf("%s in %s is asynchronous", name, p.RootGroup)
			}
		}
	}
}
