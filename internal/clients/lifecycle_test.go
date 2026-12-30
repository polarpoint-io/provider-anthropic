/*
Copyright 2026 The polarpoint.io authors.
*/

package clients

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/logging"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
	tjcontroller "github.com/crossplane/upjet/v2/pkg/controller"
	"github.com/crossplane/upjet/v2/pkg/metrics"
	ujresource "github.com/crossplane/upjet/v2/pkg/resource"

	apisnamespaced "github.com/polarpoint-io/provider-anthropic/apis/namespaced"
	agents "github.com/polarpoint-io/provider-anthropic/apis/namespaced/agents/v1alpha1"
	organization "github.com/polarpoint-io/provider-anthropic/apis/namespaced/organization/v1alpha1"
	"github.com/polarpoint-io/provider-anthropic/apis/namespaced/v1beta1"
	"github.com/polarpoint-io/provider-anthropic/config"
)

const (
	testNamespace = "team-a"

	// secretToken is the key of the secret that the rotation changes.
	secretToken = "token"
)

var (
	providerConfigRef = &xpv2.ProviderConfigReference{Kind: "ClusterProviderConfig", Name: "default"}
	testProvider      = config.GetProviderNamespaced()
)

// harness runs the external client that the controllers use, with the real
// setup function and Terraform provider, against a mock of the Anthropic API.
type harness struct {
	t     *testing.T
	api   *mockAPI
	kube  client.Client
	store *tjcontroller.OperationTrackerStore
	cfg   *ujconfig.Resource
}

func newHarness(t *testing.T, resource string) *harness {
	t.Helper()
	api := newMockAPI(t)
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{corev1.AddToScheme, apisnamespaced.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	h := &harness{
		t: t, api: api, cfg: testProvider.Resources[resource],
		kube: fake.NewClientBuilder().WithScheme(scheme).WithInterceptorFuncs(clusterScopedGet).Build(),
	}
	h.addProviderConfig("default", map[string]string{
		keyOrganizationID: testOrganization, keyAuthToken: "test-token", "base_url": api.URL,
	})
	h.restart()
	return h
}

// addProviderConfig creates a ClusterProviderConfig with its credentials.
func (h *harness) addProviderConfig(name string, credentials map[string]string) {
	h.t.Helper()
	raw, err := json.Marshal(credentials)
	if err != nil {
		h.t.Fatal(err)
	}
	pc := &v1beta1.ClusterProviderConfig{ObjectMeta: metav1.ObjectMeta{Name: name}}
	pc.Spec.Credentials.Source = xpv2.CredentialsSourceSecret
	pc.Spec.Credentials.SecretRef = &xpv2.SecretKeySelector{
		SecretReference: xpv2.SecretReference{Name: name, Namespace: "crossplane-system"}, Key: "credentials",
	}
	for _, o := range []client.Object{pc, secret("crossplane-system", name, map[string]string{"credentials": string(raw)})} {
		if err := h.kube.Create(context.Background(), o); err != nil {
			h.t.Fatal(err)
		}
	}
}

// clusterScopedGet drops the namespace when it gets a ClusterProviderConfig,
// as an API server does and the fake client does not.
var clusterScopedGet = interceptor.Funcs{
	Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
		if _, ok := obj.(*v1beta1.ClusterProviderConfig); ok {
			key.Namespace = ""
		}
		return c.Get(ctx, key, obj, opts...)
	},
}

func secret(namespace, name string, data map[string]string) *corev1.Secret {
	s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name}, Data: map[string][]byte{}}
	for k, v := range data {
		s.Data[k] = []byte(v)
	}
	return s
}

// restart forgets the Terraform state held in memory, like a new provider pod.
func (h *harness) restart() {
	h.store = tjcontroller.NewOperationStore(logging.NewNopLogger())
}

// observe connects and observes, and late-initializes as the reconciler does.
func (h *harness) observe(mg ujresource.Terraformed) (managed.ExternalClient, managed.ExternalObservation) {
	h.t.Helper()
	c := tjcontroller.NewTerraformPluginFrameworkConnector(h.kube, TerraformSetupBuilder(), h.cfg, h.store,
		tjcontroller.WithTerraformPluginFrameworkLogger(logging.NewNopLogger()),
		tjcontroller.WithTerraformPluginFrameworkMetricRecorder(metrics.NewMetricRecorder(mg.GetObjectKind().GroupVersionKind(), nil, 0)),
		tjcontroller.WithTerraformPluginFrameworkManagementPolicies(true))
	ext, err := c.Connect(context.Background(), mg)
	if err != nil {
		h.t.Fatalf("connect: %v", err)
	}
	o, err := ext.Observe(context.Background(), mg)
	if err != nil {
		h.t.Fatalf("observe: %v", err)
	}
	return ext, o
}

func (h *harness) create(mg ujresource.Terraformed) {
	h.t.Helper()
	ext, o := h.observe(mg)
	if o.ResourceExists {
		h.t.Fatal("exists before it was created")
	}
	if _, err := ext.Create(context.Background(), mg); err != nil {
		h.t.Fatalf("create: %v", err)
	}
	if meta.GetExternalName(mg) == "" {
		h.t.Fatal("create did not set the external name")
	}
}

// settled observes until late initialization is done, and fails unless the
// object then is up to date and nothing was written.
func (h *harness) settled(when string, mg ujresource.Terraformed) {
	h.t.Helper()
	for range 3 {
		_, o := h.observe(mg)
		if !o.ResourceExists {
			h.t.Fatalf("%s: does not exist", when)
		}
		if o.ResourceLateInitialized {
			continue
		}
		if !o.ResourceUpToDate {
			h.t.Fatalf("%s: not up to date: %s", when, o.Diff)
		}
		if w := h.api.takeWrites(); len(w) != 0 {
			h.t.Fatalf("%s: unexpected writes %v", when, w)
		}
		return
	}
	h.t.Fatalf("%s: still late-initializing", when)
}

func (h *harness) update(mg ujresource.Terraformed) apiCall {
	h.t.Helper()
	ext, o := h.observe(mg)
	if !o.ResourceExists || o.ResourceUpToDate {
		h.t.Fatalf("change not detected: %+v", o)
	}
	if _, err := ext.Update(context.Background(), mg); err != nil {
		h.t.Fatalf("update: %v", err)
	}
	return h.oneWrite()
}

func (h *harness) oneWrite() apiCall {
	h.t.Helper()
	w := h.api.takeWrites()
	if len(w) != 1 {
		h.t.Fatalf("got writes %v, want one", w)
	}
	return w[0]
}

func (h *harness) delete(mg ujresource.Terraformed) error {
	h.t.Helper()
	now := metav1.Now()
	mg.SetDeletionTimestamp(&now)
	ext, o := h.observe(mg)
	if !o.ResourceExists {
		h.t.Fatal("does not exist before it was deleted")
	}
	_, err := ext.Delete(context.Background(), mg)
	return err
}

func (h *harness) gone(mg ujresource.Terraformed) {
	h.t.Helper()
	if _, o := h.observe(mg); o.ResourceExists {
		h.t.Fatal("still exists after it was deleted")
	}
}

func objectMeta(name string) metav1.ObjectMeta {
	return metav1.ObjectMeta{Name: name, Namespace: testNamespace, UID: "uid-1"}
}

func ptr[T any](v T) *T { return &v }

func TestWorkspaceLifecycle(t *testing.T) {
	h := newHarness(t, "anthropic_workspace")
	mg := &organization.Workspace{ObjectMeta: objectMeta("research")}
	mg.SetGroupVersionKind(organization.Workspace_GroupVersionKind)
	mg.Spec.ProviderConfigReference = providerConfigRef
	mg.Spec.ForProvider.Name = ptr("research")

	h.create(mg)
	if w := h.oneWrite(); w.path != "organizations/workspaces" || w.body["name"] != "research" {
		t.Errorf("create sent %v", w)
	}
	h.settled("after create", mg)
	h.restart()
	h.settled("after a restart", mg)

	mg.Spec.ForProvider.Name = ptr("research-2")
	if w := h.update(mg); w.body["name"] != "research-2" {
		t.Errorf("update sent %v", w)
	}
	h.settled("after update", mg)
	testProtectedDelete(h, mg, &mg.Spec.ForProvider.DeletionProtection)
}

func TestServiceAccountLifecycle(t *testing.T) {
	h := newHarness(t, "anthropic_service_account")
	mg := &organization.ServiceAccount{ObjectMeta: objectMeta("ci")}
	mg.SetGroupVersionKind(organization.ServiceAccount_GroupVersionKind)
	mg.Spec.ProviderConfigReference = providerConfigRef
	mg.Spec.ForProvider.Name = ptr("research-ci")

	h.create(mg)
	if w := h.oneWrite(); w.path != "organizations/service_accounts" || w.body["name"] != "research-ci" {
		t.Errorf("create sent %v", w)
	}
	h.settled("after create", mg)
	h.restart()
	h.settled("after a restart", mg)

	mg.Spec.ForProvider.Description = ptr("Deploys agents")
	if w := h.update(mg); w.body["description"] != "Deploys agents" {
		t.Errorf("update sent %v", w)
	}
	h.settled("after update", mg)
	testProtectedDelete(h, mg, &mg.Spec.ForProvider.DeletionProtection)
}

// testProtectedDelete checks that a delete is refused until deletionProtection
// is false, even when that is only set after the delete.
func testProtectedDelete(h *harness, mg ujresource.Terraformed, flag **bool) {
	h.t.Helper()
	if err := h.delete(mg); err == nil {
		h.t.Fatal("a protected resource was deleted")
	}
	if w := h.api.takeWrites(); len(w) != 0 {
		h.t.Fatalf("a refused delete wrote %v", w)
	}
	*flag = ptr(false)
	if err := h.delete(mg); err != nil {
		h.t.Fatalf("delete: %v", err)
	}
	if w := h.oneWrite(); !strings.HasSuffix(w.path, "/archive") {
		h.t.Errorf("delete sent %v", w)
	}
	h.gone(mg)
}

// credentialCase is one way to authenticate, with its secrets by the name that
// the API gives them.
type credentialCase struct {
	auth    agents.AuthParameters
	secrets map[string]string
	bump    func(*agents.AuthParameters)
}

func credentialCases() map[string]credentialCase {
	ref := func(key string) *xpv2.LocalSecretKeySelector {
		return &xpv2.LocalSecretKeySelector{LocalSecretReference: xpv2.LocalSecretReference{Name: "mcp"}, Key: key}
	}
	return map[string]credentialCase{
		"StaticBearer": {
			auth: agents.AuthParameters{StaticBearer: &agents.StaticBearerParameters{
				McpServerURLSecretRef: ref("url"), TokenWoSecretRef: ref(secretToken), TokenWoVersion: ptr(1.0),
			}},
			secrets: map[string]string{secretToken: secretToken},
			bump:    func(a *agents.AuthParameters) { a.StaticBearer.TokenWoVersion = ptr(2.0) },
		},
		"EnvironmentVariable": {
			auth: agents.AuthParameters{EnvironmentVariable: &agents.EnvironmentVariableParameters{
				SecretName: ptr("API_TOKEN"), SecretValueWoSecretRef: ref(secretToken), SecretValueWoVersion: ptr(1.0),
				Networking: &agents.EnvironmentVariableNetworkingParameters{Limited: &agents.NetworkingLimitedParameters{AllowedHosts: []*string{ptr("api.example.com")}}},
			}},
			secrets: map[string]string{"secret_value": secretToken},
			bump:    func(a *agents.AuthParameters) { a.EnvironmentVariable.SecretValueWoVersion = ptr(2.0) },
		},
		"OAuth": {
			auth: agents.AuthParameters{McpOauth: &agents.McpOauthParameters{
				McpServerURLSecretRef: ref("url"), AccessTokenWoSecretRef: ref(secretToken), AccessTokenWoVersion: ptr(1.0),
				Refresh: &agents.RefreshParameters{
					ClientID: ptr("client"), RefreshTokenWoSecretRef: *ref("refresh"), TokenEndpointSecretRef: *ref("endpoint"),
					TokenEndpointAuth: &agents.TokenEndpointAuthParameters{ClientSecretBasic: &agents.ClientSecretBasicParameters{
						ClientSecretWoSecretRef: ref("client"),
					}},
				},
			}},
			secrets: map[string]string{"access_token": secretToken, "refresh_token": "refresh", "client_secret": "client"},
			bump:    func(a *agents.AuthParameters) { a.McpOauth.AccessTokenWoVersion = ptr(2.0) },
		},
	}
}

func TestVaultCredentialLifecycle(t *testing.T) {
	for name, tc := range credentialCases() {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, "anthropic_beta_vault_credential")
			values := map[string]string{
				"url": "https://mcp.example.com/sse", "endpoint": "https://auth.example.com/token",
				secretToken: "hush-token-1", "refresh": "hush-refresh", "client": "hush-client",
			}
			s := secret(testNamespace, "mcp", values)
			if err := h.kube.Create(context.Background(), s); err != nil {
				t.Fatal(err)
			}
			mg := &agents.VaultCredential{ObjectMeta: objectMeta("mcp")}
			mg.SetGroupVersionKind(agents.VaultCredential_GroupVersionKind)
			mg.Spec.ProviderConfigReference = providerConfigRef
			mg.Spec.ForProvider.VaultID = ptr("vlt_1")
			mg.Spec.ForProvider.Auth = &tc.auth

			h.create(mg)
			w := h.oneWrite()
			if w.path != "vaults/vlt_1/credentials" {
				t.Errorf("created at %s", w.path)
			}
			for field, key := range tc.secrets {
				if got := find(w.body, field); got != values[key] {
					t.Errorf("create sent %s = %v, want %q", field, got, values[key])
				}
			}
			h.settled("after create", mg)
			h.restart()
			h.settled("after a restart", mg)

			// A new secret is only sent once its version changes.
			s.Data[secretToken] = []byte("hush-token-2")
			if err := h.kube.Update(context.Background(), s); err != nil {
				t.Fatal(err)
			}
			h.settled("after the secret changed", mg)
			tc.bump(mg.Spec.ForProvider.Auth)
			w = h.update(mg)
			for field, key := range tc.secrets {
				if key == secretToken {
					if got := find(w.body, field); got != "hush-token-2" {
						t.Errorf("rotation sent %s = %v", field, got)
					}
				}
			}
			h.settled("after rotation", mg)

			raw, err := json.Marshal(mg)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), "hush-") {
				t.Errorf("a secret leaked into the managed resource: %s", raw)
			}
			if err := h.delete(mg); err != nil {
				t.Fatalf("delete: %v", err)
			}
			if w := h.oneWrite(); w.method != "DELETE" {
				t.Errorf("delete sent %v", w)
			}
			h.gone(mg)
		})
	}
}

// find returns the first value of key at any depth of v.
func find(v map[string]any, key string) any {
	if got, ok := v[key]; ok {
		return got
	}
	for _, c := range v {
		if c, ok := c.(map[string]any); ok {
			if got := find(c, key); got != nil {
				return got
			}
		}
	}
	return nil
}
