/*
Copyright 2026 The polarpoint.io authors.
*/

package clients

import (
	"context"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer"
	"sigs.k8s.io/controller-runtime/pkg/client"

	ujresource "github.com/crossplane/upjet/v2/pkg/resource"

	apisnamespaced "github.com/polarpoint-io/provider-anthropic/apis/namespaced"
)

// kept are the resources whose delete leaves the object as it is, because the
// API cannot delete it.
var kept = []string{"anthropic_compliance_settings", "anthropic_beta_claude_tag_slack_workspace"}

// changes has a new value for one argument of each resource that can be changed.
// The API or the Terraform provider only creates and deletes the others.
var changes = map[string]map[string]any{
	"anthropic_workspace":                       {"name": "changed"},
	"anthropic_beta_workspace":                  {"name": "changed"},
	"anthropic_workspace_member":                {"workspace_role": "workspace_developer"},
	"anthropic_workspace_service_account":       {"workspace_role": "workspace_admin"},
	"anthropic_service_account":                 {"description": "changed"},
	"anthropic_external_key":                    {"display_name": "changed"},
	"anthropic_telemetry_destination":           {"display_name": "changed"},
	"anthropic_compliance_settings":             {"state": map[string]any{"enabled": nil, "disabled": map[string]any{}}},
	"anthropic_beta_spend_limit":                {"amount": "60000"},
	"anthropic_beta_organization_webhook":       {"name": "changed"},
	"anthropic_rbac_group":                      {"name": "changed"},
	"anthropic_federation_issuer":               {"name": "changed"},
	"anthropic_federation_rule":                 {"description": "changed"},
	"anthropic_beta_agent":                      {"description": "changed"},
	"anthropic_beta_environment":                {"description": "changed"},
	"anthropic_beta_vault":                      {"display_name": "changed"},
	"anthropic_beta_vault_credential":           {"display_name": "changed"},
	"anthropic_skill":                           {"file": []any{map[string]any{"path": "sql-style/SKILL.md", "content": "---\nname: sql-style\ndescription: changed\n---\n"}}},
	"anthropic_beta_memory_store":               {"description": "changed"},
	"anthropic_beta_memory":                     {"content": "changed"},
	"anthropic_beta_deployment":                 {"description": "changed"},
	"anthropic_beta_bedrock_agent":              {"description": "changed"},
	"anthropic_beta_bedrock_memory_store":       {"description": "changed"},
	"anthropic_beta_bedrock_memory":             {"content": "changed"},
	"anthropic_beta_claude_tag_slack_workspace": {"settings": map[string]any{"enabled": false}},
	"anthropic_beta_claude_tag_slack_channel":   {"settings": map[string]any{"enabled": false}},
}

// examples returns the objects in the namespaced example manifests.
func examples(t *testing.T) (map[string]ujresource.Terraformed, []client.Object) {
	t.Helper()
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{corev1.AddToScheme, apisnamespaced.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	decoder := serializer.NewCodecFactory(scheme, serializer.EnableStrict).UniversalDeserializer()
	resources, secrets := map[string]ujresource.Terraformed{}, []client.Object{}
	err := filepath.WalkDir("../../examples/namespaced", func(path string, d fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".yaml" || strings.Contains(path, "providerconfig") {
			return err
		}
		raw, err := os.ReadFile(path) //nolint:gosec // a manifest of this repository
		if err != nil {
			return err
		}
		for _, doc := range strings.Split(string(raw), "\n---\n") {
			obj, _, err := decoder.Decode([]byte(doc), nil, nil)
			if err != nil {
				return err
			}
			switch o := obj.(type) {
			case *corev1.Secret:
				o.Data = map[string][]byte{}
				for k, v := range o.StringData {
					o.Data[k] = []byte(v)
				}
				secrets = append(secrets, o)
			case ujresource.Terraformed:
				o.SetUID("uid-1")
				resources[o.GetTerraformResourceType()] = o
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return resources, secrets
}

// redirect sends the requests for AWS to the mock API.
type redirect struct {
	to   *url.URL
	next http.RoundTripper
}

func (r redirect) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.HasSuffix(req.URL.Host, ".amazonaws.com") {
		req = req.Clone(req.Context())
		req.URL.Scheme, req.URL.Host = r.to.Scheme, r.to.Host
	}
	return r.next.RoundTrip(req)
}

// TestExamplesLifecycle runs every example through create, a provider restart,
// an update and delete. An object that never settles would be updated on every poll.
func TestExamplesLifecycle(t *testing.T) {
	resources, _ := examples(t)
	for _, name := range slices.Sorted(maps.Keys(testProvider.Resources)) {
		t.Run(name, func(t *testing.T) {
			if resources[name] == nil {
				t.Fatal("no example")
			}
			h := newHarness(t, name)
			others, secrets := examples(t)
			mg := others[name]
			delete(others, name)
			for _, s := range secrets {
				if err := h.kube.Create(context.Background(), s); err != nil {
					t.Fatal(err)
				}
			}
			for _, o := range others {
				if meta.GetExternalName(o) == "" {
					meta.SetExternalName(o, "id-of-"+o.GetName())
				}
				if err := h.kube.Create(context.Background(), o); err != nil {
					t.Fatal(err)
				}
			}
			if strings.HasPrefix(name, "anthropic_beta_bedrock_") {
				useBedrock(h)
			}
			h.api.objects["organizations/compliance_settings"] = map[string]any{"state": union("disabled")}
			h.api.objects["organizations/claude_tag/slack_workspaces/slws_REPLACE_ME"] = map[string]any{
				"id": "slws_REPLACE_ME", "slack": map[string]any{"workspace_id": "T0123ABCD"},
				"settings": map[string]any{"enabled": false, "instructions": nil, "reply_mode": union("automatic")},
			}

			if r, ok := mg.(interface {
				ResolveReferences(context.Context, client.Reader) error
			}); ok {
				if err := r.ResolveReferences(context.Background(), h.kube); err != nil {
					t.Fatal(err)
				}
			}
			if slices.Contains(kept, name) {
				ext, o := h.observe(mg)
				if o.ResourceExists && o.ResourceUpToDate {
					t.Fatal("up to date before it was applied")
				}
				if err := apply(ext, o, mg); err != nil {
					t.Fatal(err)
				}
			} else {
				h.create(mg)
			}
			for _, w := range h.api.takeWrites() {
				t.Logf("%s %s %v", w.method, w.path, w.body)
			}
			h.settled("after create", mg)
			h.restart()
			h.settled("after a restart", mg)

			params, err := mg.GetParameters()
			if err != nil {
				t.Fatal(err)
			}
			if change, ok := changes[name]; ok {
				maps.Copy(params, change)
				if err := mg.SetParameters(params); err != nil {
					t.Fatal(err)
				}
				w := h.update(mg)
				t.Logf("%s %s %v", w.method, w.path, w.body)
				h.settled("after update", mg)
			}
			if _, ok := h.cfg.TerraformResource.Schema["deletion_protection"]; ok {
				if err := h.delete(mg); err == nil {
					t.Error("a protected resource was deleted")
				}
				params["deletion_protection"] = false
				if err := mg.SetParameters(params); err != nil {
					t.Fatal(err)
				}
			}
			if err := h.delete(mg); err != nil {
				t.Fatalf("delete: %v", err)
			}
			if slices.Contains(kept, name) {
				if w := h.api.takeWrites(); len(w) != 0 {
					t.Errorf("delete sent %v", w)
				}
				return
			}
			w := h.oneWrite()
			t.Logf("%s %s", w.method, w.path)
			h.gone(mg)
		})
	}
}

func apply(ext managed.ExternalClient, o managed.ExternalObservation, mg ujresource.Terraformed) error {
	if o.ResourceExists {
		_, err := ext.Update(context.Background(), mg)
		return err
	}
	_, err := ext.Create(context.Background(), mg)
	return err
}

// useBedrock adds the ProviderConfig of the Bedrock examples.
func useBedrock(h *harness) {
	h.t.Helper()
	to, err := url.Parse(h.api.URL)
	if err != nil {
		h.t.Fatal(err)
	}
	was := http.DefaultTransport
	http.DefaultTransport = redirect{to: to, next: was}
	h.t.Cleanup(func() { http.DefaultTransport = was })
	h.t.Setenv("AWS_ACCESS_KEY_ID", "AKIAEXAMPLE")
	h.t.Setenv("AWS_SECRET_ACCESS_KEY", "example")
	h.addProviderConfig("bedrock", map[string]string{keyPlatform: "bedrock", "aws_region": "us-east-1", "aws_account_id": "unchecked"})
}
