//go:build envtest

/*
Copyright 2026 The polarpoint.io authors.
*/

package clients

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/yaml"
)

// TestProviderAgainstAPIServer runs the provider's binary against a real
// Kubernetes API server and the mock of the Anthropic API. It installs every
// CRD, applies the examples of both scopes in no particular order, waits until
// they are ready, and deletes them. The Bedrock examples are left out, because
// the binary would call AWS.
//
// It needs KUBEBUILDER_ASSETS; run it with make test.envtest.
func TestProviderAgainstAPIServer(t *testing.T) {
	ctx := context.Background()
	env := &envtest.Environment{CRDDirectoryPaths: []string{"../../package/crds"}, ErrorIfCRDPathMissing: true}
	cfg, err := env.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = env.Stop() })
	admin, err := env.AddUser(envtest.User{Name: "provider", Groups: []string{"system:masters"}}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	kubeconfig, err := admin.KubeConfig()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	config, binary := filepath.Join(dir, "kubeconfig"), filepath.Join(dir, "provider")
	if err := os.WriteFile(config, kubeconfig, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(ctx, "go", "build", "-o", binary, "../../cmd/provider").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	api := newMockAPI(t)
	api.seed()
	kube, err := client.New(cfg, client.Options{Scheme: scheme.Scheme})
	if err != nil {
		t.Fatal(err)
	}
	if err := kube.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "crossplane-system"}}); err != nil {
		t.Fatal(err)
	}
	credentials, err := json.Marshal(map[string]string{keyOrganizationID: testOrganization, keyAuthToken: "test-token", "base_url": api.URL})
	if err != nil {
		t.Fatal(err)
	}
	if err := kube.Create(ctx, secret("crossplane-system", "anthropic-creds", map[string]string{"credentials": string(credentials)})); err != nil {
		t.Fatal(err)
	}

	var log bytes.Buffer
	provider := exec.CommandContext(ctx, binary, "--debug", "--certs-dir=", "--poll=5s", "--max-reconcile-rate=50", "--metrics-bind-address=0")
	provider.Env = append(os.Environ(), "KUBECONFIG="+config)
	provider.Stdout, provider.Stderr = &log, &log
	if err := provider.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- provider.Wait() }()
	t.Cleanup(func() {
		_ = provider.Process.Kill()
		<-exited
		if t.Failed() {
			t.Logf("the provider's log:\n%s", log.String())
		}
	})

	var resources []*unstructured.Unstructured
	for _, scope := range []string{"cluster", "namespaced"} {
		for _, o := range manifests(t, "../../examples/"+scope) {
			if strings.HasPrefix(o.GetObjectKind().GroupVersionKind().Group, "bedrock.") {
				continue
			}
			if err := kube.Create(ctx, o); err != nil && !apierrors.IsAlreadyExists(err) {
				t.Fatalf("create %s %s: %v", o.GetKind(), o.GetName(), err)
			}
			if _, managed, _ := unstructured.NestedMap(o.Object, "spec", "forProvider"); managed {
				resources = append(resources, o)
			}
		}
	}
	if len(resources) != 58 {
		t.Errorf("got %d managed resources, want 29 in each scope", len(resources))
	}

	eventually(t, resources, func(o *unstructured.Unstructured) string {
		if err := kube.Get(ctx, client.ObjectKeyFromObject(o), o); err != nil {
			return err.Error()
		}
		status := map[string]string{}
		conditions, _, _ := unstructured.NestedSlice(o.Object, "status", "conditions")
		for _, c := range conditions {
			c := c.(map[string]any)
			status[c["type"].(string)] = fmt.Sprint(c["status"], " ", c["reason"], " ", c["message"])
		}
		if strings.HasPrefix(status["Ready"], "True") && strings.HasPrefix(status["Synced"], "True") {
			return ""
		}
		return fmt.Sprint(status)
	})
	if t.Failed() {
		return
	}
	// Each scope makes one object of its own. More would be orphans.
	created := map[string]int{}
	for _, w := range api.takeWrites() {
		if c, _, ok := collectionAt(w.path); ok && w.method == http.MethodPost && c.prefix != "" {
			created[c.prefix]++
		}
	}
	for prefix, n := range created {
		want := 2
		if prefix == "wrkspc" {
			want = 4 // Workspace and BetaWorkspace
		}
		if n != want {
			t.Errorf("created %d objects of the kind %s, want %d", n, prefix, want)
		}
	}

	for _, o := range resources {
		// The API server drops the field where a kind does not have it.
		patch := client.RawPatch("application/merge-patch+json", []byte(`{"spec":{"forProvider":{"deletionProtection":false}}}`))
		if err := kube.Patch(ctx, o, patch); err != nil {
			t.Fatal(err)
		}
		if err := kube.Delete(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	eventually(t, resources, func(o *unstructured.Unstructured) string {
		err := kube.Get(ctx, client.ObjectKeyFromObject(o), o)
		if apierrors.IsNotFound(err) {
			return ""
		}
		return fmt.Sprint("still exists: ", o.Object["status"], err)
	})
	select {
	case err := <-exited:
		exited <- err
		t.Errorf("the provider exited: %v", err)
	default:
	}
}

// eventually waits until check returns "" for every object.
func eventually(t *testing.T, objects []*unstructured.Unstructured, check func(*unstructured.Unstructured) string) {
	t.Helper()
	left := map[string]string{}
	err := wait.PollUntilContextTimeout(context.Background(), time.Second, 90*time.Second, true, func(context.Context) (bool, error) {
		clear(left)
		for _, o := range objects {
			if problem := check(o); problem != "" {
				left[o.GroupVersionKind().Group+" "+o.GetKind()+" "+o.GetName()] = problem
			}
		}
		return len(left) == 0, nil
	})
	if err != nil {
		for name, problem := range left {
			t.Errorf("%s: %s", name, problem)
		}
	}
}

func manifests(t *testing.T, dir string) []*unstructured.Unstructured {
	t.Helper()
	var out []*unstructured.Unstructured
	err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".yaml" {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, doc := range strings.Split(string(raw), "\n---\n") {
			o := &unstructured.Unstructured{}
			if err := yaml.Unmarshal([]byte(doc), &o.Object); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			out = append(out, o)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
