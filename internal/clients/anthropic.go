package clients

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/anthropics/terraform-provider-anthropic/xpprovider"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"github.com/pkg/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	ujresource "github.com/crossplane/upjet/v2/pkg/resource"
	"github.com/crossplane/upjet/v2/pkg/terraform"

	clusterv1beta1 "github.com/polarpoint-io/provider-anthropic/apis/cluster/v1beta1"
	namespacedv1beta1 "github.com/polarpoint-io/provider-anthropic/apis/namespaced/v1beta1"
)

const (
	// error messages
	errNotTerraformed       = "managed resource is not a Terraformed resource"
	errNoProviderConfig     = "no providerConfigRef provided"
	errGetProviderConfig    = "cannot get referenced ProviderConfig"
	errTrackUsage           = "cannot track ProviderConfig usage"
	errExtractCredentials   = "cannot extract credentials"
	errUnmarshalCredentials = "cannot unmarshal anthropic credentials as JSON"
	errMissingOrganization  = "anthropic credentials must contain a non-empty \"organization_id\""
	errOneCredential        = "anthropic credentials must contain exactly one of \"api_key\", \"auth_token\" and \"profile\""
)

// The keys recognised in the credentials secret mirror the argument names of
// the anthropics/anthropic Terraform provider, so a credentials secret is a
// direct translation of a Terraform provider block.
const (
	keyPlatform       = "platform"
	keyOrganizationID = "organization_id"
	keyAPIKey         = "api_key"
	keyAuthToken      = "auth_token"
	keyProfile        = "profile"

	platformAnthropic = "anthropic"
)

var configurationKeys = []string{
	keyPlatform, keyOrganizationID, keyAPIKey, keyAuthToken, keyProfile,
	"workspace_id", "base_url",
	"aws_region", "aws_account_id", "aws_profile",
	"google_cloud_project", "google_cloud_location",
}

// TerraformSetupBuilder returns a terraform.SetupFn that configures the Anthropic
// Terraform provider, which runs inside this process, with the credentials of
// the ProviderConfig a managed resource refers to.
func TerraformSetupBuilder() terraform.SetupFn {
	return func(ctx context.Context, client client.Client, mg resource.Managed) (terraform.Setup, error) {
		ps := terraform.Setup{
			Version: xpprovider.Version,
		}

		tr, ok := mg.(ujresource.Terraformed)
		if !ok {
			return ps, errors.New(errNotTerraformed)
		}
		// Each reconcile configures its own instance, so credentials are never
		// shared between ProviderConfigs.
		p, err := withDeletionProtection(xpprovider.New(), tr)
		if err != nil {
			return ps, err
		}
		ps.FrameworkProvider = p

		pcSpec, err := resolveProviderConfig(ctx, client, mg)
		if err != nil {
			return terraform.Setup{}, errors.Wrap(err, "cannot resolve provider config")
		}

		data, err := resource.CommonCredentialExtractor(ctx, pcSpec.Credentials.Source, client, pcSpec.Credentials.CommonCredentialSelectors)
		if err != nil {
			return ps, errors.Wrap(err, errExtractCredentials)
		}
		cfg, err := providerConfiguration(data)
		if err != nil {
			return ps, err
		}
		ps.Configuration = cfg
		return ps, nil
	}
}

// providerConfiguration turns the JSON credentials document into the anthropic
// Terraform provider block.
func providerConfiguration(data []byte) (map[string]any, error) {
	creds := map[string]string{}
	if err := json.Unmarshal(data, &creds); err != nil {
		return nil, errors.Wrap(err, errUnmarshalCredentials)
	}
	cfg := map[string]any{}
	for _, k := range configurationKeys {
		if v := strings.TrimSpace(creds[k]); v != "" {
			cfg[k] = v
		}
	}
	if p, ok := cfg[keyPlatform]; ok && p != platformAnthropic {
		// The cloud platforms authenticate with the cloud's own credentials,
		// and the Terraform provider checks their arguments.
		return cfg, nil
	}
	if _, ok := cfg[keyOrganizationID]; !ok {
		return nil, errors.New(errMissingOrganization)
	}
	// Without one of these the Terraform provider would fall back to whatever
	// credential this process's environment holds.
	n := 0
	for _, k := range []string{keyAPIKey, keyAuthToken, keyProfile} {
		if _, ok := cfg[k]; ok {
			n++
		}
	}
	if n != 1 {
		return nil, errors.New(errOneCredential)
	}
	return cfg, nil
}

func toSharedPCSpec(pc *clusterv1beta1.ProviderConfig) (*namespacedv1beta1.ProviderConfigSpec, error) {
	if pc == nil {
		return nil, nil
	}
	data, err := json.Marshal(pc.Spec)
	if err != nil {
		return nil, err
	}

	var mSpec namespacedv1beta1.ProviderConfigSpec
	err = json.Unmarshal(data, &mSpec)
	return &mSpec, err
}

func resolveProviderConfig(ctx context.Context, crClient client.Client, mg resource.Managed) (*namespacedv1beta1.ProviderConfigSpec, error) {
	switch managed := mg.(type) {
	case resource.LegacyManaged: //nolint:staticcheck // still handling cluster-scoped behavior
		return resolveLegacy(ctx, crClient, managed)
	case resource.ModernManaged:
		return resolveModern(ctx, crClient, managed)
	default:
		return nil, errors.New("resource is not a managed resource")
	}
}

func resolveLegacy(ctx context.Context, client client.Client, mg resource.LegacyManaged) (*namespacedv1beta1.ProviderConfigSpec, error) { //nolint:staticcheck // still handling cluster-scoped behavior
	configRef := mg.GetProviderConfigReference()
	if configRef == nil {
		return nil, errors.New(errNoProviderConfig)
	}
	pc := &clusterv1beta1.ProviderConfig{}
	if err := client.Get(ctx, types.NamespacedName{Name: configRef.Name}, pc); err != nil {
		return nil, errors.Wrap(err, errGetProviderConfig)
	}

	t := resource.NewLegacyProviderConfigUsageTracker(client, &clusterv1beta1.ProviderConfigUsage{})
	if err := t.Track(ctx, mg); err != nil {
		return nil, errors.Wrap(err, errTrackUsage)
	}

	return toSharedPCSpec(pc)
}

func resolveModern(ctx context.Context, crClient client.Client, mg resource.ModernManaged) (*namespacedv1beta1.ProviderConfigSpec, error) {
	configRef := mg.GetProviderConfigReference()
	if configRef == nil {
		return nil, errors.New(errNoProviderConfig)
	}

	pcRuntimeObj, err := crClient.Scheme().New(namespacedv1beta1.SchemeGroupVersion.WithKind(configRef.Kind))
	if err != nil {
		return nil, errors.Wrap(err, "unknown GVK for ProviderConfig")
	}
	pcObj, ok := pcRuntimeObj.(client.Object)
	if !ok {
		// This indicates a programming error, types are not properly generated
		return nil, errors.New(" is not an Object")
	}

	// Namespace will be ignored if the PC is a cluster-scoped type
	if err := crClient.Get(ctx, types.NamespacedName{Name: configRef.Name, Namespace: mg.GetNamespace()}, pcObj); err != nil {
		return nil, errors.Wrap(err, errGetProviderConfig)
	}

	var pcSpec namespacedv1beta1.ProviderConfigSpec
	pcu := &namespacedv1beta1.ProviderConfigUsage{}
	switch pc := pcObj.(type) {
	case *namespacedv1beta1.ProviderConfig:
		pcSpec = pc.Spec
		if pcSpec.Credentials.SecretRef != nil {
			pcSpec.Credentials.SecretRef.Namespace = mg.GetNamespace()
		}
	case *namespacedv1beta1.ClusterProviderConfig:
		pcSpec = pc.Spec
	default:
		return nil, errors.New("unknown provider config type")
	}
	t := resource.NewProviderConfigUsageTracker(crClient, pcu)
	if err := t.Track(ctx, mg); err != nil {
		return nil, errors.Wrap(err, errTrackUsage)
	}
	return &pcSpec, nil
}
