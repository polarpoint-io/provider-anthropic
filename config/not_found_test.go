/*
Copyright 2026 The polarpoint.io authors.
*/

package config

import (
	"context"
	"maps"
	"strings"
	"testing"

	"github.com/anthropics/terraform-provider-anthropic/xpprovider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// objectWith returns an object of type t whose attributes are null, except for
// the given strings.
func objectWith(t *testing.T, typ tftypes.Type, set map[string]string) *tfprotov6.DynamicValue {
	t.Helper()
	vals := map[string]tftypes.Value{}
	for name, at := range typ.(tftypes.Object).AttributeTypes {
		vals[name] = tftypes.NewValue(at, nil)
	}
	for name, v := range set {
		vals[name] = tftypes.NewValue(tftypes.String, v)
	}
	dv, err := tfprotov6.NewDynamicValue(typ, tftypes.NewValue(typ, vals))
	if err != nil {
		t.Fatal(err)
	}
	return &dv
}

// configuredServer returns the vendored provider, configured with attributes.
func configuredServer(t *testing.T, attributes map[string]string) (tfprotov6.ProviderServer, *tfprotov6.GetProviderSchemaResponse) {
	t.Helper()
	server := providerserver.NewProtocol6(xpprovider.New())()
	schema, err := server.GetProviderSchema(context.Background(), &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	conf, err := server.ConfigureProvider(context.Background(), &tfprotov6.ConfigureProviderRequest{
		Config: objectWith(t, schema.Provider.ValueType(), attributes),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range conf.Diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			t.Fatalf("cannot configure: %s: %s", d.Summary, d.Detail)
		}
	}
	return server, schema
}

// TestReadBeforeCreateIsNotFound runs the vendored provider against the state
// Upjet builds for a resource that has no external name yet. None of these
// reads gets as far as calling the API.
func TestReadBeforeCreateIsNotFound(t *testing.T) {
	ctx := context.Background()
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIAEXAMPLE")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "example")
	anthropic, schema := configuredServer(t, map[string]string{"organization_id": "unchecked", "auth_token": "t", "base_url": "http://127.0.0.1:1"})
	bedrock, _ := configuredServer(t, map[string]string{"platform": "bedrock", "aws_region": "us-east-1", "aws_account_id": "unchecked"})

	parents := map[string]map[string]string{
		"anthropic_beta_vault_credential":         {"vault_id": "vlt_1"},
		"anthropic_beta_memory":                   {"memory_store_id": "memstore_1"},
		"anthropic_beta_bedrock_memory":           {"memory_store_id": "memstore_1"},
		"anthropic_beta_tunnel_certificate":       {"tunnel_id": "tnl_1"},
		"anthropic_beta_claude_tag_bundle_target": {"bundle_id": "capp_1"},
	}
	for name, e := range ExternalNameConfigs {
		if e.IsNotFoundDiagnosticFn == nil {
			// These are read by the IDs in their arguments, or always exist.
			continue
		}
		state := map[string]string{"id": ""}
		maps.Copy(state, parents[name])
		server, private := anthropic, []byte(nil)
		if strings.HasPrefix(name, "anthropic_beta_bedrock_") {
			// The record of the platform that internal/clients adds.
			server, private = bedrock, []byte(`{"platform":"eyJwbGF0Zm9ybSI6ImJlZHJvY2sifQ=="}`)
		}
		t.Run(name, func(t *testing.T) {
			resp, err := server.ReadResource(ctx, &tfprotov6.ReadResourceRequest{
				TypeName:     name,
				CurrentState: objectWith(t, schema.ResourceSchemas[name].ValueType(), state),
				Private:      private,
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(resp.Diagnostics) == 0 {
				t.Fatal("upstream no longer reports an error here; its not-found fragments can go")
			}
			if !e.IsNotFoundDiagnosticFn(resp.Diagnostics) {
				t.Errorf("not recognised as not found: %s: %s", resp.Diagnostics[0].Summary, resp.Diagnostics[0].Detail)
			}
		})
	}
}

func TestIsNotFoundDiagnostic(t *testing.T) {
	fn := identifierFromProvider("missing required workspace_id parameter").IsNotFoundDiagnosticFn
	diag := func(detail string) *tfprotov6.Diagnostic {
		return &tfprotov6.Diagnostic{Severity: tfprotov6.DiagnosticSeverityError, Detail: detail}
	}
	for name, tc := range map[string]struct {
		diags []*tfprotov6.Diagnostic
		want  bool
	}{
		"None":        {want: false},
		"NoID":        {diags: []*tfprotov6.Diagnostic{diag("missing required workspace_id parameter")}, want: true},
		"Forbidden":   {diags: []*tfprotov6.Diagnostic{diag("403 Forbidden")}, want: false},
		"MixedErrors": {diags: []*tfprotov6.Diagnostic{diag("missing required workspace_id parameter"), diag("timeout")}, want: false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := fn(tc.diags); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
