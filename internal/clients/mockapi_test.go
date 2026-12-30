/*
Copyright 2026 The polarpoint.io authors.
*/

package clients

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const testOrganization = "00000000-0000-0000-0000-000000000001"

type apiCall struct {
	method, path string
	body         map[string]any
}

// mockAPI imitates the parts of the Anthropic API that the tests use. Its
// answers follow the API reference; it has never been compared with the real
// API.
type mockAPI struct {
	*httptest.Server

	mu      sync.Mutex
	objects map[string]map[string]any // by path
	writes  []apiCall
	next    int
}

func newMockAPI(t *testing.T) *mockAPI {
	t.Helper()
	m := &mockAPI{objects: map[string]map[string]any{}}
	m.Server = httptest.NewServer(http.HandlerFunc(m.serve))
	t.Cleanup(m.Close)
	return m
}

// takeWrites returns the calls that were not reads since the last takeWrites.
func (m *mockAPI) takeWrites() []apiCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.writes
	m.writes = nil
	return w
}

func (m *mockAPI) serve(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w.Header().Set("anthropic-organization-id", testOrganization)
	w.Header().Set("Content-Type", "application/json")
	if r.Header.Get("Authorization") != "Bearer test-token" {
		reply(w, http.StatusUnauthorized, apiError("authentication_error", "invalid bearer token"))
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/v1/")
	if path == "models" {
		reply(w, http.StatusOK, map[string]any{"data": []any{}, "has_more": false})
		return
	}
	call := apiCall{method: r.Method, path: path}
	if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
		if err := json.Unmarshal(raw, &call.body); err != nil {
			reply(w, http.StatusBadRequest, apiError("invalid_request_error", err.Error()))
			return
		}
	}
	if r.Method != http.MethodGet {
		m.writes = append(m.writes, call)
	}

	if obj, ok := m.objects[path]; ok {
		switch r.Method {
		case http.MethodGet:
			reply(w, http.StatusOK, obj)
		case http.MethodPost:
			merge(obj, call.body)
			obj["updated_at"] = "2026-12-30T01:00:00Z"
			redact(obj)
			reply(w, http.StatusOK, obj)
		case http.MethodDelete:
			delete(m.objects, path)
			reply(w, http.StatusOK, map[string]any{"id": obj["id"]})
		}
		return
	}
	if obj, ok := m.objects[strings.TrimSuffix(path, "/archive")]; ok && r.Method == http.MethodPost {
		obj["archived_at"] = "2026-12-30T02:00:00Z"
		reply(w, http.StatusOK, obj)
		return
	}
	if obj := m.create(path, call.body); obj != nil && r.Method == http.MethodPost {
		m.objects[path+"/"+obj["id"].(string)] = obj
		reply(w, http.StatusOK, obj)
		return
	}
	reply(w, http.StatusNotFound, apiError("not_found_error", "not found"))
}

// create returns a new object of the collection at path with the server's
// defaults, or nil if there is no such collection.
func (m *mockAPI) create(path string, body map[string]any) map[string]any {
	obj := map[string]any{"created_at": "2026-12-30T00:00:00Z", "archived_at": nil}
	prefix := ""
	switch {
	case path == "organizations/workspaces":
		prefix = "wrkspc"
		maps.Copy(obj, map[string]any{
			"display_color": "#6C5BB9", "compartment_id": "cmp_1",
			"external_key_id": nil, "user_profile_id": nil, "tags": map[string]any{},
			"data_residency": map[string]any{"workspace_geo": "us", "allowed_inference_geos": "unrestricted", "default_inference_geo": "global"},
		})
	case path == "organizations/service_accounts":
		prefix = "svac"
		maps.Copy(obj, map[string]any{
			"description": nil, "organization_role": "developer",
			"created_by_actor_id": "user_1", "updated_by_actor_id": "user_1", "archived_by_actor_id": nil,
			"updated_at": "2026-12-30T00:00:00Z",
		})
	case strings.HasPrefix(path, "vaults/") && strings.HasSuffix(path, "/credentials"):
		prefix = "vcrd"
		maps.Copy(obj, map[string]any{
			"vault_id":     strings.Split(path, "/")[1],
			"display_name": nil, "metadata": map[string]any{}, "updated_at": "2026-12-30T00:00:00Z",
		})
	default:
		return nil
	}
	m.next++
	obj["id"] = fmt.Sprintf("%s_%d", prefix, m.next)
	merge(obj, body)
	redact(obj)
	return obj
}

// merge copies src over dst. The two share no maps afterwards, so that redact
// leaves the recorded request alone.
func merge(dst, src map[string]any) {
	for k, v := range src {
		if from, ok := v.(map[string]any); ok {
			to, ok := dst[k].(map[string]any)
			if !ok {
				to = map[string]any{}
				dst[k] = to
			}
			merge(to, from)
			continue
		}
		dst[k] = v
	}
}

// redact drops the secrets, which the API never returns.
func redact(v map[string]any) {
	for _, k := range []string{secretToken, "access_token", "refresh_token", "client_secret", "secret_value"} {
		delete(v, k)
	}
	for _, c := range v {
		if c, ok := c.(map[string]any); ok {
			redact(c)
		}
	}
}

func apiError(kind, message string) map[string]any {
	return map[string]any{"type": "error", "error": map[string]any{"type": kind, "message": message}}
}

func reply(w http.ResponseWriter, status int, body map[string]any) {
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		panic(err)
	}
}
