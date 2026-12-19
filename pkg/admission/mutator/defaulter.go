package mutator

import (
	"errors"
	"slices"
	"sort"
	"strings"

	"github.com/Masterminds/semver/v3"
	calicoextensionv1alpha1 "github.com/gardener/gardener-extension-networking-calico/pkg/apis/calico/v1alpha1"
	ciliumextensionv1alpha1 "github.com/gardener/gardener-extension-networking-cilium/pkg/apis/cilium/v1alpha1"
	gardenv1beta1 "github.com/gardener/gardener/pkg/apis/core/v1beta1"

	"github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/metal"
	"github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/metal/helper"
	metalv1alpha1 "github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/metal/v1alpha1"
	"github.com/metal-stack/metal-lib/pkg/pointer"

	"k8s.io/apimachinery/pkg/runtime"
)

type defaulter struct {
	c       *config
	decoder runtime.Decoder

	controlPlane *metal.MetalControlPlane
	partition    *metal.Partition
}

func (d *defaulter) defaultShoot(shoot *gardenv1beta1.Shoot) error {
	if shoot.Spec.Kubernetes.KubeControllerManager == nil {
		shoot.Spec.Kubernetes.KubeControllerManager = &gardenv1beta1.KubeControllerManagerConfig{}
	}

	if hasIPv4(shoot) && shoot.Spec.Kubernetes.KubeControllerManager.NodeCIDRMaskSize == nil {
		shoot.Spec.Kubernetes.KubeControllerManager.NodeCIDRMaskSize = new(d.c.nodeCIDRMaskSize())
	}

	if hasIPv6(shoot) && shoot.Spec.Kubernetes.KubeControllerManager.NodeCIDRMaskSizeIPv6 == nil {
		shoot.Spec.Kubernetes.KubeControllerManager.NodeCIDRMaskSizeIPv6 = new(d.c.nodeCIDRMaskSizeIPv6())
	}

	if shoot.Spec.Kubernetes.Kubelet == nil {
		shoot.Spec.Kubernetes.Kubelet = &gardenv1beta1.KubeletConfig{}
	}

	if shoot.Spec.Kubernetes.Kubelet.MaxPods == nil {
		shoot.Spec.Kubernetes.Kubelet.MaxPods = new(d.c.maxPods())
	}

	err := d.defaultInfrastructureConfig(shoot)
	if err != nil {
		return err
	}

	err = d.defaultNetworking(shoot)
	if err != nil {
		return err
	}

	return nil
}

func (d *defaulter) defaultInfrastructureConfig(shoot *gardenv1beta1.Shoot) error {
	infrastructureConfig := &metalv1alpha1.InfrastructureConfig{}
	err := helper.DecodeRawExtension(shoot.Spec.Provider.InfrastructureConfig, infrastructureConfig, d.decoder)
	if err != nil {
		return err
	}

	if infrastructureConfig.Firewall.Image == "" {
		infrastructureConfig.Firewall.Image = getLatestImage(d.controlPlane.FirewallImages)
	}

	if infrastructureConfig.Firewall.Size == "" && len(d.partition.FirewallTypes) > 0 {
		infrastructureConfig.Firewall.Size = d.partition.FirewallTypes[0]
	}

	shoot.Spec.Provider.InfrastructureConfig = &runtime.RawExtension{
		Object: infrastructureConfig,
	}

	return nil
}

func (d *defaulter) defaultNetworking(shoot *gardenv1beta1.Shoot) error {
	if len(shoot.Spec.Provider.Workers) == 0 {
		// this is the workerless shoot case, don't default a network configuration
		return nil
	}

	if shoot.Spec.Networking == nil {
		shoot.Spec.Networking = &gardenv1beta1.Networking{}
	}

	if pointer.SafeDeref(shoot.Spec.Networking.Type) == "" {
		shoot.Spec.Networking.Type = new(d.c.networkType())
	}

	// the spec holds the networks of the primary ip family, the secondary ip family of dual-stack shoots
	// is reported by the infrastructure controller
	podsCIDR, servicesCIDR := d.c.podsCIDR(), d.c.servicesCIDR()
	if !hasIPv4(shoot) {
		podsCIDR, servicesCIDR = d.c.podsCIDRIPv6(), d.c.servicesCIDRIPv6()
	}

	if shoot.Spec.Networking.Pods == nil {
		shoot.Spec.Networking.Pods = new(podsCIDR)
	}

	if shoot.Spec.Networking.Services == nil {
		shoot.Spec.Networking.Services = new(servicesCIDR)
	}

	// we only default networking config if there is no provider config given
	if shoot.Spec.Networking.ProviderConfig != nil || pointer.SafeDeref(shoot.Spec.Networking.ProviderConfig).Raw != nil {
		return nil
	}

	switch pointer.SafeDeref(shoot.Spec.Networking.Type) {
	case "calico":
		err := d.defaultCalicoConfig(shoot)
		if err != nil {
			return err
		}
	case "cilium":
		err := d.defaultCiliumConfig(shoot)
		if err != nil {
			return err
		}
	}

	return nil
}

func (d *defaulter) defaultCalicoConfig(shoot *gardenv1beta1.Shoot) error {
	networkConfig := &calicoextensionv1alpha1.NetworkConfig{}
	err := helper.DecodeRawExtension(shoot.Spec.Networking.ProviderConfig, networkConfig, d.decoder)
	if err != nil {
		return err
	}

	if shoot.Spec.Kubernetes.KubeProxy == nil {
		shoot.Spec.Kubernetes.KubeProxy = &gardenv1beta1.KubeProxyConfig{}
	}

	if shoot.Spec.Kubernetes.KubeProxy.Enabled == nil {
		shoot.Spec.Kubernetes.KubeProxy.Enabled = new(d.c.calicoKubeProxyEnabled())
	}

	if networkConfig.Backend == nil {
		networkConfig.Backend = new(d.c.calicoBackend())
	}

	if hasIPv4(shoot) {
		if networkConfig.IPv4 == nil {
			networkConfig.IPv4 = &calicoextensionv1alpha1.IPv4{}
		}

		if networkConfig.IPv4.Mode == nil {
			networkConfig.IPv4.Mode = new(d.c.calicoPoolMode())
		}
	}

	if hasIPv6(shoot) {
		if networkConfig.IPv6 == nil {
			networkConfig.IPv6 = &calicoextensionv1alpha1.IPv6{}
		}

		if networkConfig.IPv6.Mode == nil {
			networkConfig.IPv6.Mode = new(d.c.calicoPoolMode())
		}

		// pods use unique local addresses, which must be masqueraded when leaving the node
		if networkConfig.IPv6.SourceNATEnabled == nil {
			networkConfig.IPv6.SourceNATEnabled = new(true)
		}
	}

	if networkConfig.Typha == nil {
		networkConfig.Typha = &calicoextensionv1alpha1.Typha{
			Enabled: d.c.calicoTyphaEnabled(),
		}
	}

	shoot.Spec.Networking.ProviderConfig = &runtime.RawExtension{
		Object: networkConfig,
	}

	return nil
}

func (d *defaulter) defaultCiliumConfig(shoot *gardenv1beta1.Shoot) error {
	networkConfig := &ciliumextensionv1alpha1.NetworkConfig{}
	err := helper.DecodeRawExtension(shoot.Spec.Networking.ProviderConfig, networkConfig, d.decoder)
	if err != nil {
		return err
	}

	if shoot.Spec.Kubernetes.KubeProxy == nil {
		shoot.Spec.Kubernetes.KubeProxy = &gardenv1beta1.KubeProxyConfig{}
	}

	if shoot.Spec.Kubernetes.KubeProxy.Enabled == nil {
		shoot.Spec.Kubernetes.KubeProxy.Enabled = new(d.c.ciliumKubeProxyEnabled())
	}

	if networkConfig.Hubble == nil {
		networkConfig.Hubble = &ciliumextensionv1alpha1.Hubble{
			Enabled: d.c.ciliumHubbleEnabled(),
		}
	}

	if networkConfig.TunnelMode == nil {
		networkConfig.TunnelMode = new(d.c.ciliumTunnel())
	}

	if networkConfig.Devices == nil {
		networkConfig.Devices = d.c.ciliumDevices()
	}

	if networkConfig.DirectRoutingDevice == nil {
		networkConfig.DirectRoutingDevice = new(d.c.ciliumDirectRoutingDevice())
	}

	if networkConfig.BGPControlPlane == nil {
		networkConfig.BGPControlPlane = &ciliumextensionv1alpha1.BGPControlPlane{
			Enabled: d.c.bgpControlPlaneEnabled(),
		}
	}

	if hasIPv4(shoot) && networkConfig.IPv4NativeRoutingCIDREnabled == nil {
		networkConfig.IPv4NativeRoutingCIDREnabled = new(d.c.ciliumIPv4NativeRoutingCIDREnabled())
	}

	if hasIPv6(shoot) {
		if networkConfig.IPv6NativeRoutingCIDREnabled == nil {
			networkConfig.IPv6NativeRoutingCIDREnabled = new(d.c.ciliumIPv4NativeRoutingCIDREnabled())
		}

		// pods use unique local addresses, which must be masqueraded when leaving the node
		if networkConfig.EnableIPv6Masquerade == nil {
			networkConfig.EnableIPv6Masquerade = new(true)
		}
	}

	if networkConfig.LoadBalancingMode == nil {
		networkConfig.LoadBalancingMode = new(d.c.ciliumLoadBalancingMode())
	}

	if networkConfig.MTU == nil {
		networkConfig.MTU = new(d.c.ciliumMTU())
	}

	shoot.Spec.Networking.ProviderConfig = &runtime.RawExtension{
		Object: networkConfig,
	}
	return nil
}

func getLatestImage(images []string) string {
	if len(images) < 1 {
		return ""
	}

	sort.SliceStable(images, func(i, j int) bool {
		osI, vI, err := getOsAndSemverFromImage(images[i])
		if err != nil {
			return false
		}

		osJ, vJ, err := getOsAndSemverFromImage(images[j])
		if err != nil {
			return false
		}

		c := strings.Compare(osI, osJ)
		if c == 0 {
			return vI.GreaterThan(vJ)
		}
		return c <= 0
	})

	return images[0]
}

func getOsAndSemverFromImage(id string) (string, *semver.Version, error) {
	imageParts := strings.Split(id, "-")
	if len(imageParts) < 2 {
		return "", nil, errors.New("image does not contain a version")
	}

	parts := len(imageParts) - 1
	os := strings.Join(imageParts[:parts], "-")
	version := strings.Join(imageParts[parts:], "")
	v, err := semver.NewVersion(version)
	if err != nil {
		return "", nil, err
	}
	return os, v, nil
}

// hasIPv4 returns true if the shoot uses IPv4, either single-stack or dual-stack.
// Shoots without ip families are treated as IPv4 single-stack.
func hasIPv4(shoot *gardenv1beta1.Shoot) bool {
	if shoot.Spec.Networking == nil || len(shoot.Spec.Networking.IPFamilies) == 0 {
		return true
	}
	return slices.Contains(shoot.Spec.Networking.IPFamilies, gardenv1beta1.IPFamilyIPv4)
}

// hasIPv6 returns true if the shoot uses IPv6, either single-stack or dual-stack.
func hasIPv6(shoot *gardenv1beta1.Shoot) bool {
	if shoot.Spec.Networking == nil {
		return false
	}
	return slices.Contains(shoot.Spec.Networking.IPFamilies, gardenv1beta1.IPFamilyIPv6)
}
