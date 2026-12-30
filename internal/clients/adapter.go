/*
Copyright 2026 The polarpoint.io authors.
*/

package clients

import (
	"context"
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	fwprovider "github.com/hashicorp/terraform-plugin-framework/provider"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/pkg/errors"

	ujresource "github.com/crossplane/upjet/v2/pkg/resource"
)

const argDeletionProtection = "deletion_protection"

// adaptedProvider gives the resources of the Terraform provider two things that
// Terraform has and Crossplane does not.
//
// The first is the deletion_protection flag of a resource that is being
// deleted. Many resources, such as workspaces, refuse to be deleted while it is
// true, which is the default. The Terraform provider reads the flag from the
// state, where an apply has stored it. Crossplane never updates a managed
// resource that is being deleted, so once somebody has deleted a protected one,
// setting spec.forProvider.deletionProtection to false would not reach the
// state and the managed resource could never go away.
//
// The second is the private state. The Terraform provider records there which
// platform a resource lives on, and takes a resource without that record to
// live on the Anthropic API. Upjet drops the private state, so every resource
// on Amazon Bedrock and the other platforms would be refused.
type adaptedProvider struct {
	fwprovider.Provider
	protected bool
	platform  string
}

// adapt wraps p for the managed resource tr and the provider configuration cfg.
// An unset deletion_protection means protected.
func adapt(p fwprovider.Provider, tr ujresource.Terraformed, cfg map[string]any) (fwprovider.Provider, error) {
	params, err := tr.GetMergedParameters(true)
	if err != nil {
		return nil, errors.Wrap(err, "cannot get parameters")
	}
	protected, ok := params[argDeletionProtection].(bool)
	platform, _ := cfg[keyPlatform].(string)
	return &adaptedProvider{Provider: p, protected: protected || !ok, platform: platform}, nil
}

// Resources implements provider.Provider.
func (p *adaptedProvider) Resources(ctx context.Context) []func() fwresource.Resource {
	upstream := p.Provider.Resources(ctx)
	out := make([]func() fwresource.Resource, len(upstream))
	for i, newResource := range upstream {
		out[i] = func() fwresource.Resource {
			r := newResource()
			// Every resource implements these. The assertion is covered by a
			// test, so a new upstream release cannot break it unnoticed.
			full, ok := r.(fullResource)
			if !ok {
				return r
			}
			schema := &fwresource.SchemaResponse{}
			r.Schema(ctx, fwresource.SchemaRequest{}, schema)
			_, protectable := schema.Schema.Attributes[argDeletionProtection]
			return &adaptedResource{fullResource: full, provider: p, protectable: protectable}
		}
	}
	return out
}

// fullResource lists the optional interfaces the framework looks for that the
// resources implement. Embedding it keeps them visible.
type fullResource interface {
	fwresource.ResourceWithConfigure
	fwresource.ResourceWithConfigValidators
	fwresource.ResourceWithImportState
	fwresource.ResourceWithModifyPlan
	fwresource.ResourceWithMoveState
	fwresource.ResourceWithUpgradeState
	fwresource.ResourceWithValidateConfig
}

type adaptedResource struct {
	fullResource
	provider    *adaptedProvider
	protectable bool
}

// record writes the platform into the private state, as the Terraform provider
// does when it creates a resource. The key and the format are its own.
func (r *adaptedResource) record(ctx context.Context, private interface {
	SetKey(ctx context.Context, key string, value []byte) diag.Diagnostics
}) diag.Diagnostics {
	if r.provider.platform == "" || r.provider.platform == platformAnthropic {
		return nil
	}
	raw, err := json.Marshal(map[string]string{"platform": r.provider.platform})
	if err != nil {
		return diag.Diagnostics{diag.NewErrorDiagnostic("Cannot record the platform", err.Error())}
	}
	return private.SetKey(ctx, "platform", raw)
}

// Read implements resource.Resource.
func (r *adaptedResource) Read(ctx context.Context, req fwresource.ReadRequest, resp *fwresource.ReadResponse) {
	if resp.Diagnostics.Append(r.record(ctx, req.Private)...); resp.Diagnostics.HasError() {
		return
	}
	r.fullResource.Read(ctx, req, resp)
}

// ModifyPlan implements resource.ResourceWithModifyPlan.
func (r *adaptedResource) ModifyPlan(ctx context.Context, req fwresource.ModifyPlanRequest, resp *fwresource.ModifyPlanResponse) {
	if resp.Diagnostics.Append(r.record(ctx, req.Private)...); resp.Diagnostics.HasError() {
		return
	}
	r.fullResource.ModifyPlan(ctx, req, resp)
}

// Update implements resource.Resource.
func (r *adaptedResource) Update(ctx context.Context, req fwresource.UpdateRequest, resp *fwresource.UpdateResponse) {
	if resp.Diagnostics.Append(r.record(ctx, req.Private)...); resp.Diagnostics.HasError() {
		return
	}
	r.fullResource.Update(ctx, req, resp)
}

// Delete implements resource.Resource.
func (r *adaptedResource) Delete(ctx context.Context, req fwresource.DeleteRequest, resp *fwresource.DeleteResponse) {
	resp.Diagnostics.Append(r.record(ctx, req.Private)...)
	if r.protectable {
		resp.Diagnostics.Append(req.State.SetAttribute(ctx, path.Root(argDeletionProtection), r.provider.protected)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	r.fullResource.Delete(ctx, req, resp)
}
