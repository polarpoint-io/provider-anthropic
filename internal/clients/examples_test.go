/*
Copyright 2026 The polarpoint.io authors.
*/

package clients

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer"

	apiscluster "github.com/polarpoint-io/provider-anthropic/apis/cluster"
	apisnamespaced "github.com/polarpoint-io/provider-anthropic/apis/namespaced"
)

// TestExamplesDecode rejects unknown fields and kinds in the example manifests.
func TestExamplesDecode(t *testing.T) {
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{corev1.AddToScheme, apiscluster.AddToScheme, apisnamespaced.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	decoder := serializer.NewCodecFactory(scheme, serializer.EnableStrict).UniversalDeserializer()
	for _, dir := range []string{"../../examples/cluster", "../../examples/namespaced"} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), ".") {
				return err
			}
			raw, err := os.ReadFile(path) //nolint:gosec // a manifest of this repository
			if err != nil {
				return err
			}
			for _, doc := range strings.Split(string(raw), "\n---\n") {
				if _, _, err := decoder.Decode([]byte(doc), nil, nil); err != nil {
					t.Errorf("%s: %v", path, err)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
