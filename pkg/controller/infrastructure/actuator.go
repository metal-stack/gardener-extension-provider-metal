package infrastructure

import (
	"context"
	"fmt"

	extensionscontroller "github.com/gardener/gardener/extensions/pkg/controller"
	"github.com/gardener/gardener/extensions/pkg/controller/infrastructure"
	"github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/config"
	confighelper "github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/config/helper"
	metalapi "github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/metal"
	"github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/metal/helper"
	metalv1alpha1 "github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/metal/v1alpha1"

	gardencorev1beta1 "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	extensionsv1alpha1 "github.com/gardener/gardener/pkg/apis/extensions/v1alpha1"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer"
	"k8s.io/client-go/rest"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/manager"
)

type actuator struct {
	restConfig       *rest.Config
	client           client.Client
	decoder          runtime.Decoder
	controllerConfig config.ControllerConfiguration
}

// NewActuator creates a new Actuator that updates the status of the handled Infrastructure resources.
func NewActuator(mgr manager.Manager, controllerConfig config.ControllerConfiguration) infrastructure.Actuator {
	return &actuator{
		client:           mgr.GetClient(),
		decoder:          serializer.NewCodecFactory(mgr.GetScheme()).UniversalDecoder(),
		restConfig:       mgr.GetConfig(),
		controllerConfig: controllerConfig,
	}
}

func decodeInfrastructure(infrastructure *extensionsv1alpha1.Infrastructure, decoder runtime.Decoder) (*metalapi.InfrastructureConfig, *metalapi.InfrastructureStatus, error) {
	infrastructureConfig, err := helper.InfrastructureConfigFromInfrastructure(infrastructure)
	if err != nil {
		return nil, nil, err
	}

	infrastructureStatus := &metalapi.InfrastructureStatus{}
	if infrastructure.Status.ProviderStatus != nil {
		if _, _, err := decoder.Decode(infrastructure.Status.ProviderStatus.Raw, nil, infrastructureStatus); err != nil {
			return nil, nil, fmt.Errorf("could not decode infrastructure status: %w", err)
		}
	}

	return infrastructureConfig, infrastructureStatus, nil
}

func updateProviderStatus(ctx context.Context, c client.Client, infrastructure *extensionsv1alpha1.Infrastructure, providerStatus *metalapi.InfrastructureStatus, nodeCIDRs []string, cluster *extensionscontroller.Cluster, controllerConfig config.ControllerConfiguration) error {
	patch := client.MergeFrom(infrastructure.DeepCopy())
	infrastructure.Status.ProviderStatus = &runtime.RawExtension{Object: &metalv1alpha1.InfrastructureStatus{
		APIVersion: metalv1alpha1.SchemeGroupVersion.String(),
		Kind:       "InfrastructureStatus",
		Firewall: metalv1alpha1.FirewallStatus{
			MachineID: providerStatus.Firewall.MachineID,
		},
		NetworkID: providerStatus.NetworkID,
	}}
	infrastructure.Status.NodesCIDR = &nodeCIDRs[0]
	infrastructure.Status.Networking = networkingStatus(nodeCIDRs, cluster, infrastructure.Status.Networking, controllerConfig)
	return c.Status().Patch(ctx, infrastructure, patch)
}

// networkingStatus returns the networking status of the infrastructure.
// Pod and service networks of IP families that the shoot spec cannot hold (the secondary family of dual-stack shoots)
// are taken from the existing status, so they never change, or from the controller configuration for new shoots.
func networkingStatus(nodeCIDRs []string, cluster *extensionscontroller.Cluster, existing *extensionsv1alpha1.InfrastructureStatusNetworking, controllerConfig config.ControllerConfiguration) *extensionsv1alpha1.InfrastructureStatusNetworking {
	status := &extensionsv1alpha1.InfrastructureStatusNetworking{
		Nodes: nodeCIDRs,
	}

	var specPods, specServices *string
	if networking := cluster.Shoot.Spec.Networking; networking != nil {
		specPods = networking.Pods
		specServices = networking.Services
	}

	var existingPods, existingServices []string
	if existing != nil {
		existingPods = existing.Pods
		existingServices = existing.Services
	}

	ipFamilies := helper.ShootIPFamilies(cluster)
	status.Pods = networksByIPFamily(ipFamilies, specPods, existingPods, confighelper.IPv6PodsCIDR(controllerConfig))
	status.Services = networksByIPFamily(ipFamilies, specServices, existingServices, confighelper.IPv6ServicesCIDR(controllerConfig))

	return status
}

// networksByIPFamily returns one network per ip family, ordered by the ip families.
// The network of the shoot spec is used for its family, other families use the existing status or, for IPv6, the default.
func networksByIPFamily(ipFamilies []gardencorev1beta1.IPFamily, spec *string, existing []string, ipv6Default string) []string {
	var result []string
	for _, family := range ipFamilies {
		if spec != nil {
			if f, ok := helper.IPFamilyOfPrefix(*spec); ok && f == family {
				result = append(result, *spec)
				continue
			}
		}

		if fromStatus := helper.FilterPrefixesByIPFamilies(existing, []gardencorev1beta1.IPFamily{family}); len(fromStatus) > 0 {
			result = append(result, fromStatus[0])
			continue
		}

		if family == gardencorev1beta1.IPFamilyIPv6 {
			result = append(result, ipv6Default)
		}
	}
	return result
}
