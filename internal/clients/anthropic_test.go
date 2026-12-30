/*
Copyright 2026 The polarpoint.io authors.
*/

package clients

import (
	"reflect"
	"testing"
)

func TestProviderConfiguration(t *testing.T) {
	cases := map[string]struct {
		in      string
		want    map[string]any
		wantErr bool
	}{
		"APIKey": {
			in:   `{"organization_id":"o","api_key":"k\n"}`,
			want: map[string]any{keyOrganizationID: "o", "api_key": "k"},
		},
		"AuthTokenWithOptions": {
			in:   `{"organization_id":"o","auth_token":"t","workspace_id":"w","base_url":"https://example.test"}`,
			want: map[string]any{keyOrganizationID: "o", "auth_token": "t", "workspace_id": "w", "base_url": "https://example.test"},
		},
		"Profile": {
			in:   `{"platform":"anthropic","organization_id":"o","profile":"p"}`,
			want: map[string]any{"platform": "anthropic", keyOrganizationID: "o", "profile": "p"},
		},
		"CloudPlatformNeedsNoKey": {
			in:   `{"platform":"aws","aws_region":"us-west-2","aws_account_id":"123456789012","workspace_id":"w"}`,
			want: map[string]any{"platform": "aws", "aws_region": "us-west-2", "aws_account_id": "123456789012", "workspace_id": "w"},
		},
		"EmptyAndUnknownKeysDropped": {
			in:   `{"organization_id":"o","api_key":"k","base_url":"","other":"x"}`,
			want: map[string]any{keyOrganizationID: "o", "api_key": "k"},
		},
		"MissingOrganization": {in: `{"api_key":"k"}`, wantErr: true},
		"NoCredential":        {in: `{"organization_id":"o"}`, wantErr: true},
		"BlankCredential":     {in: `{"organization_id":"o","api_key":" "}`, wantErr: true},
		"TwoCredentials":      {in: `{"organization_id":"o","api_key":"k","auth_token":"t"}`, wantErr: true},
		"NotJSON":             {in: `api_key=k`, wantErr: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := providerConfiguration([]byte(tc.in))
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tc.wantErr)
			}
			if err == nil && !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
