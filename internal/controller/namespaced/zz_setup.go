// SPDX-FileCopyrightText: 2024 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: Apache-2.0

package controller

import (
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/crossplane/upjet/v2/pkg/controller"

	agent "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/agents/agent"
	deployment "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/agents/deployment"
	environment "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/agents/environment"
	memory "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/agents/memory"
	memorystore "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/agents/memorystore"
	skill "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/agents/skill"
	tunnel "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/agents/tunnel"
	tunnelcertificate "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/agents/tunnelcertificate"
	vault "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/agents/vault"
	vaultcredential "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/agents/vaultcredential"
	bedrockagent "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/bedrock/bedrockagent"
	bedrockmemory "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/bedrock/bedrockmemory"
	bedrockmemorystore "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/bedrock/bedrockmemorystore"
	bundletarget "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/claudetag/bundletarget"
	slackchannel "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/claudetag/slackchannel"
	slackworkspace "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/claudetag/slackworkspace"
	federationissuer "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/federation/federationissuer"
	federationrule "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/federation/federationrule"
	federationruleworkspace "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/federation/federationruleworkspace"
	betaworkspace "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/organization/betaworkspace"
	compliancesettings "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/organization/compliancesettings"
	externalkey "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/organization/externalkey"
	externalstorage "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/organization/externalstorage"
	organizationwebhook "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/organization/organizationwebhook"
	rbacgroup "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/organization/rbacgroup"
	rbacgroupmember "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/organization/rbacgroupmember"
	serviceaccount "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/organization/serviceaccount"
	spendlimit "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/organization/spendlimit"
	telemetrydestination "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/organization/telemetrydestination"
	workspace "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/organization/workspace"
	workspacemember "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/organization/workspacemember"
	workspaceserviceaccount "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/organization/workspaceserviceaccount"
	providerconfig "github.com/polarpoint-io/provider-anthropic/internal/controller/namespaced/providerconfig"
)

// Setup creates all controllers with the supplied logger and adds them to
// the supplied manager.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	for _, setup := range []func(ctrl.Manager, controller.Options) error{
		agent.Setup,
		deployment.Setup,
		environment.Setup,
		memory.Setup,
		memorystore.Setup,
		skill.Setup,
		tunnel.Setup,
		tunnelcertificate.Setup,
		vault.Setup,
		vaultcredential.Setup,
		bedrockagent.Setup,
		bedrockmemory.Setup,
		bedrockmemorystore.Setup,
		bundletarget.Setup,
		slackchannel.Setup,
		slackworkspace.Setup,
		federationissuer.Setup,
		federationrule.Setup,
		federationruleworkspace.Setup,
		betaworkspace.Setup,
		compliancesettings.Setup,
		externalkey.Setup,
		externalstorage.Setup,
		organizationwebhook.Setup,
		rbacgroup.Setup,
		rbacgroupmember.Setup,
		serviceaccount.Setup,
		spendlimit.Setup,
		telemetrydestination.Setup,
		workspace.Setup,
		workspacemember.Setup,
		workspaceserviceaccount.Setup,
		providerconfig.Setup,
	} {
		if err := setup(mgr, o); err != nil {
			return err
		}
	}
	return nil
}

// SetupGated creates all controllers with the supplied logger and adds them to
// the supplied manager gated.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	for _, setup := range []func(ctrl.Manager, controller.Options) error{
		agent.SetupGated,
		deployment.SetupGated,
		environment.SetupGated,
		memory.SetupGated,
		memorystore.SetupGated,
		skill.SetupGated,
		tunnel.SetupGated,
		tunnelcertificate.SetupGated,
		vault.SetupGated,
		vaultcredential.SetupGated,
		bedrockagent.SetupGated,
		bedrockmemory.SetupGated,
		bedrockmemorystore.SetupGated,
		bundletarget.SetupGated,
		slackchannel.SetupGated,
		slackworkspace.SetupGated,
		federationissuer.SetupGated,
		federationrule.SetupGated,
		federationruleworkspace.SetupGated,
		betaworkspace.SetupGated,
		compliancesettings.SetupGated,
		externalkey.SetupGated,
		externalstorage.SetupGated,
		organizationwebhook.SetupGated,
		rbacgroup.SetupGated,
		rbacgroupmember.SetupGated,
		serviceaccount.SetupGated,
		spendlimit.SetupGated,
		telemetrydestination.SetupGated,
		workspace.SetupGated,
		workspacemember.SetupGated,
		workspaceserviceaccount.SetupGated,
		providerconfig.SetupGated,
	} {
		if err := setup(mgr, o); err != nil {
			return err
		}
	}
	return nil
}

// SetupWebhookWithManager registers conversion webhooks for all resource kinds in the group.
func SetupWebhookWithManager(mgr ctrl.Manager) error {
	for _, setup := range []func(ctrl.Manager) error{
		agent.SetupWebhookWithManager,
		deployment.SetupWebhookWithManager,
		environment.SetupWebhookWithManager,
		memory.SetupWebhookWithManager,
		memorystore.SetupWebhookWithManager,
		skill.SetupWebhookWithManager,
		tunnel.SetupWebhookWithManager,
		tunnelcertificate.SetupWebhookWithManager,
		vault.SetupWebhookWithManager,
		vaultcredential.SetupWebhookWithManager,
		bedrockagent.SetupWebhookWithManager,
		bedrockmemory.SetupWebhookWithManager,
		bedrockmemorystore.SetupWebhookWithManager,
		bundletarget.SetupWebhookWithManager,
		slackchannel.SetupWebhookWithManager,
		slackworkspace.SetupWebhookWithManager,
		federationissuer.SetupWebhookWithManager,
		federationrule.SetupWebhookWithManager,
		federationruleworkspace.SetupWebhookWithManager,
		betaworkspace.SetupWebhookWithManager,
		compliancesettings.SetupWebhookWithManager,
		externalkey.SetupWebhookWithManager,
		externalstorage.SetupWebhookWithManager,
		organizationwebhook.SetupWebhookWithManager,
		rbacgroup.SetupWebhookWithManager,
		rbacgroupmember.SetupWebhookWithManager,
		serviceaccount.SetupWebhookWithManager,
		spendlimit.SetupWebhookWithManager,
		telemetrydestination.SetupWebhookWithManager,
		workspace.SetupWebhookWithManager,
		workspacemember.SetupWebhookWithManager,
		workspaceserviceaccount.SetupWebhookWithManager,
		providerconfig.SetupWebhookWithManager,
	} {
		if err := setup(mgr); err != nil {
			return err
		}
	}
	return nil
}
