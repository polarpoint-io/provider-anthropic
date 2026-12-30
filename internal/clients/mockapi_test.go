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
	"reflect"
	"slices"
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

// seed adds the objects that exist without anybody creating them.
func (m *mockAPI) seed() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects["organizations/compliance_settings"] = map[string]any{"state": union("disabled")}
	m.objects["organizations/claude_tag/slack_workspaces/slws_REPLACE_ME"] = map[string]any{
		"id": "slws_REPLACE_ME", "slack": map[string]any{"workspace_id": "T0123ABCD"},
		"settings": map[string]any{"enabled": false, "instructions": nil, "reply_mode": union("automatic")},
	}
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
	auth := r.Header.Get("Authorization")
	if auth != "Bearer test-token" && !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 ") {
		reply(w, http.StatusUnauthorized, apiError("authentication_error", "invalid bearer token"))
		return
	}
	path := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/anthropic"), "/v1/")
	if path == "models" {
		reply(w, http.StatusOK, map[string]any{"data": []any{}, "has_more": false})
		return
	}
	call := apiCall{method: r.Method, path: path}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			reply(w, http.StatusBadRequest, apiError("invalid_request_error", err.Error()))
			return
		}
		call.body = map[string]any{}
		for k, v := range r.MultipartForm.Value {
			call.body[k] = v[0]
		}
	} else if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
		if err := json.Unmarshal(raw, &call.body); err != nil {
			reply(w, http.StatusBadRequest, apiError("invalid_request_error", err.Error()))
			return
		}
	}
	if r.Method != http.MethodGet {
		// A copy, because the objects are changed later.
		m.writes = append(m.writes, apiCall{method: call.method, path: call.path, body: clone(call.body)})
	}

	if r.Method == http.MethodPost {
		if answer := m.act(path); answer != nil {
			reply(w, http.StatusOK, answer)
			return
		}
	}
	c, parent, isCollection := collectionAt(path)
	switch obj, ok := m.objects[path]; {
	case ok && r.Method == http.MethodGet:
		reply(w, http.StatusOK, obj)
	case ok && r.Method == http.MethodPost:
		merge(obj, call.body)
		obj["updated_at"] = "2026-12-30T01:00:00Z"
		complete(obj)
		reply(w, http.StatusOK, obj)
	case ok && r.Method == http.MethodDelete:
		delete(m.objects, path)
		reply(w, http.StatusOK, map[string]any{"id": obj["id"]})
	case r.Method == http.MethodPost && isCollection:
		reply(w, http.StatusOK, m.create(path, c, parent, call.body))
	case r.Method == http.MethodGet && isCollection:
		reply(w, http.StatusOK, map[string]any{"data": m.list(path), "has_more": false, "next_page": nil})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "organizations/telemetry_destinations/") && strings.HasSuffix(path, "/workspaces"):
		destination := m.objects[strings.TrimSuffix(path, "/workspaces")]
		data := []any{}
		if scope, ok := destination["workspaces"].(map[string]any); ok {
			ids, _ := scope["workspace_ids"].([]any)
			for _, id := range ids {
				data = append(data, map[string]any{"workspace_id": id})
			}
		}
		reply(w, http.StatusOK, map[string]any{"data": data, "has_more": false, "next_page": nil})
	default:
		reply(w, http.StatusNotFound, apiError("not_found_error", "not found"))
	}
}

// act does what the last part of path names to the object before it, and
// returns the answer. It returns nil if there is no such object or action.
func (m *mockAPI) act(path string) map[string]any {
	i := strings.LastIndex(path, "/")
	if i < 0 {
		return nil
	}
	obj, ok := m.objects[path[:i]]
	if !ok {
		return nil
	}
	switch path[i+1:] {
	case "archive":
		obj["archived_at"] = "2026-12-30T02:00:00Z"
	case "activate":
		obj["status"] = union("active")
	case "versions":
		m.next++
		id := fmt.Sprintf("skver_%d", m.next)
		obj["latest_version_id"] = id
		return map[string]any{"type": "skill_version", "id": id, "skill_id": obj["id"], "created_at": "2026-12-30T01:00:00Z"}
	default:
		return nil
	}
	return obj
}

// list returns the objects directly under path.
func (m *mockAPI) list(path string) []any {
	data := []any{}
	for _, p := range slices.Sorted(maps.Keys(m.objects)) {
		if name, ok := strings.CutPrefix(p, path+"/"); ok && !strings.Contains(name, "/") {
			data = append(data, m.objects[p])
		}
	}
	return data
}

// collection describes the objects that the API creates under a path. A * in
// the path stands for the ID of a parent.
type collection struct {
	// prefix is that of the ID the server makes up. Without one, the object is
	// a link that is known by the field called key.
	prefix, key string
	defaults    func(parent string) map[string]any
}

func fixed(v map[string]any) func(string) map[string]any {
	return func(string) map[string]any { return v }
}

// union is one variant of a discriminated union.
func union(kind string) map[string]any { return map[string]any{"type": kind} }

var actors = map[string]any{"created_by_actor_id": "user_1", "updated_by_actor_id": "user_1", "archived_by_actor_id": nil}

var workspaceDefaults = map[string]any{
	"display_color": "#6C5BB9", "compartment_id": "cmp_1",
	"external_key_id": nil, "user_profile_id": nil, "tags": map[string]any{},
	"data_residency": map[string]any{"workspace_geo": "us", "allowed_inference_geos": "unrestricted", "default_inference_geo": "global"},
}

var collections = map[string]collection{
	"organizations/workspaces": {prefix: "wrkspc", defaults: fixed(workspaceDefaults)},
	"organizations/workspaces/*/members": {key: "user_id", defaults: func(parent string) map[string]any {
		return map[string]any{"type": "workspace_member", "workspace_id": parent}
	}},
	"organizations/workspaces/*/service_accounts": {key: "service_account_id", defaults: func(parent string) map[string]any {
		return map[string]any{"workspace_id": parent, "created_by_actor_id": "user_1", "implicit": false}
	}},
	"organizations/service_accounts": {prefix: "svac", defaults: fixed(map[string]any{"description": nil, "organization_role": "developer"})},
	"organizations/external_keys": {prefix: "ek", defaults: fixed(map[string]any{
		"display_name": nil, "geo": "us", "provider_config": map[string]any{"region": "us-east-1"}, "attachment": union("unattached"),
	})},
	"organizations/external_storage": {prefix: "exst", defaults: fixed(map[string]any{
		"display_name": nil, "setup_template_version": "1", "status": union("pending"),
	})},
	"organizations/telemetry_destinations": {prefix: "tdst", defaults: fixed(map[string]any{
		"display_name": nil, "header_names": []any{}, "state": union("enabled"),
		"traces": map[string]any{"enabled": false, "content_mode": "none", "endpoint_url": nil, "max_content_bytes": nil},
	})},
	"organizations/spend_limits": {prefix: "splim", defaults: fixed(map[string]any{
		"period": "monthly", "currency": "USD", "is_enabled": true, "auto_raise": nil,
	})},
	"organizations/webhooks": {prefix: "whk", defaults: fixed(map[string]any{
		"name": "", "description": "", "state": "enabled", "disabled_reason": nil, "signing_secret": "whsec_1",
	})},
	"organizations/rbac_groups":           {prefix: "rbacgrp", defaults: fixed(map[string]any{"source_type": "manual", "role_ids": []any{}})},
	"organizations/rbac_groups/*/members": {key: "user_id", defaults: fixed(map[string]any{"email": "lead@example.com"})},
	"organizations/federation_issuers": {prefix: "fdis", defaults: fixed(map[string]any{
		"check_jti": true, "max_jwt_lifetime_seconds": 3600, "jwks": union("discovery"), "jwks_polling_disabled_at": nil, "poll_status": nil,
	})},
	"organizations/federation_rules": {prefix: "fdrl", defaults: fixed(map[string]any{
		"description": nil, "applies_to_all_workspaces": false, "token_lifetime_seconds": 3600, "issuer_name": "issuer", "workspace_ids": []any{},
	})},
	"organizations/federation_rules/*/workspaces": {key: "workspace_id", defaults: fixed(map[string]any{
		"created_by_actor_id": "user_1", "workspace_name": "workspace",
	})},
	"organizations/claude_tag/slack_channels": {prefix: "slch", defaults: fixed(map[string]any{
		"settings": map[string]any{"environment_id": nil, "guest_policy": nil, "model": nil, "reply_mode": union("automatic")},
	})},
	"organizations/claude_tag/bundles/*/targets": {prefix: "ctbt", defaults: fixed(map[string]any{})},

	"agents": {prefix: "agent", defaults: fixed(map[string]any{
		"type": "agent", "version": 1, "description": nil, "system": nil, "metadata": map[string]any{},
		"mcp_servers": []any{}, "skills": []any{}, "tools": []any{}, "multiagent": nil,
		"model": map[string]any{"effort": union("high"), "speed": "standard"},
	})},
	"environments": {prefix: "env", defaults: fixed(map[string]any{
		"type": "environment", "description": nil, "metadata": map[string]any{}, "scope": "organization",
		"config": map[string]any{
			"type":       "cloud",
			"networking": map[string]any{"type": "unrestricted", "allow_mcp_servers": false, "allow_package_managers": false},
			"packages": map[string]any{
				"type": "packages", "apt": []any{}, "cargo": []any{}, "gem": []any{}, "go": []any{}, "npm": []any{}, "pip": []any{},
			},
		},
	})},
	"vaults": {prefix: "vlt", defaults: fixed(map[string]any{"type": "vault", "metadata": map[string]any{}})},
	"vaults/*/credentials": {prefix: "vcrd", defaults: func(parent string) map[string]any {
		return map[string]any{"vault_id": parent, "display_name": nil, "metadata": map[string]any{}}
	}},
	"memory_stores": {prefix: "memstore", defaults: fixed(map[string]any{
		"type": "memory_store", "description": nil, "metadata": map[string]any{},
	})},
	"memory_stores/*/memories": {prefix: "mem", defaults: func(parent string) map[string]any {
		return map[string]any{"memory_store_id": parent, "memory_version_id": "memver_1", "content_sha256": "abc", "content_size_bytes": 3}
	}},
	"skills": {prefix: "skill", defaults: fixed(map[string]any{"type": "skill", "source": "custom", "latest_version_id": "skver_1"})},
	"deployments": {prefix: "depl", defaults: fixed(map[string]any{
		"type": "deployment", "status": "active", "description": nil, "metadata": map[string]any{}, "vault_ids": []any{},
		"budget": nil, "resources": []any{}, "schedule": nil, "async_tools": union("disabled"), "paused_reason": nil,
	})},
	"tunnels": {prefix: "tnl", defaults: fixed(map[string]any{"type": "tunnel", "display_name": nil, "domain": "t1.tunnels.example.com"})},
	"tunnels/*/certificates": {prefix: "tcrt", defaults: func(parent string) map[string]any {
		return map[string]any{"tunnel_id": parent, "fingerprint": "abc", "expires_at": "2027-12-30T00:00:00Z"}
	}},
}

// collectionAt returns the collection at path and the ID of its parent.
func collectionAt(path string) (collection, string, bool) {
	if c, ok := collections[path]; ok {
		return c, "", true
	}
	s := strings.Split(path, "/")
	if len(s) < 3 {
		return collection{}, "", false
	}
	parent := s[len(s)-2]
	s[len(s)-2] = "*"
	c, ok := collections[strings.Join(s, "/")]
	return c, parent, ok
}

// create adds an object with the server's defaults to the collection at path.
func (m *mockAPI) create(path string, c collection, parent string, body map[string]any) map[string]any {
	obj := map[string]any{"created_at": "2026-12-30T00:00:00Z", "updated_at": "2026-12-30T00:00:00Z", "archived_at": nil}
	merge(obj, actors)
	merge(obj, c.defaults(parent))
	if path == "organizations/spend_limits" {
		// There is one limit for each scope and period, and a second create changes it.
		for _, o := range m.list(path) {
			if o := o.(map[string]any); reflect.DeepEqual(o["scope"], body["scope"]) {
				merge(o, body)
				return o
			}
		}
	}
	id, linked := body[c.key].(string)
	if !linked {
		m.next++
		id = fmt.Sprintf("%s_%d", c.prefix, m.next)
		obj["id"] = id
	}
	merge(obj, body)
	complete(obj)
	m.objects[path+"/"+id] = obj
	return obj
}

// complete does what the API does to the fields it was sent: it fills in the
// defaults of list items, and drops the secrets, which it never returns.
func complete(obj map[string]any) {
	if headers, ok := obj["headers"].(map[string]any); ok {
		obj["header_names"] = slices.Sorted(maps.Keys(headers))
		delete(obj, "headers")
	}
	tools, _ := obj["tools"].([]any)
	for i, t := range tools {
		full := map[string]any{"configs": []any{}, "default_config": map[string]any{"enabled": true, "permission_policy": union("always_allow")}}
		merge(full, t.(map[string]any))
		tools[i] = full
	}
	skills, _ := obj["skills"].([]any)
	for i, s := range skills {
		full := map[string]any{"version": "latest"}
		merge(full, s.(map[string]any))
		skills[i] = full
	}
	if agent, ok := obj["agent"].(map[string]any); ok && agent["version"] == nil {
		agent["version"] = 1
	}
	redact(obj)
}

func clone(v map[string]any) map[string]any {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}

// merge copies src over dst.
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
