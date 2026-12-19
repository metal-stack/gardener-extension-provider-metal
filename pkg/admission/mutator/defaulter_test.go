package mutator

import (
	"testing"

	calicoextensionv1alpha1 "github.com/gardener/gardener-extension-networking-calico/pkg/apis/calico/v1alpha1"
	ciliumextensionv1alpha1 "github.com/gardener/gardener-extension-networking-cilium/pkg/apis/cilium/v1alpha1"
	gardenv1beta1 "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer"

	"github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/metal"
	"github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/metal/helper"
	"github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/metal/install"
	metalv1alpha1 "github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/metal/v1alpha1"
)

func Test_defaulter_defaultShoot(t *testing.T) {
	scheme := runtime.NewScheme()
	install.Install(scheme)

	var (
		decoder          = serializer.NewCodecFactory(scheme).UniversalDecoder()
		examplePartition = &metal.Partition{
			FirewallTypes: []string{
				"n1-medium-x86",
				"foo",
			},
		}
		exampleControlPlane = &metal.MetalControlPlane{
			FirewallImages: []string{
				"firewall-2.0.2020121",
				"firewall-2.0.20210207",
				"firewall-2.0dasdf",
				"firewall-ubuntu-2.0.19700101",
				"firewall-ubuntu-2.0.20201126",
				"firewall-ubuntu-2.0.20201023",
				"firewall-ubuntu-2.0.20201214",
				"firewall-ubuntu-2.0.20210304",
				"firewall-ubuntu-2.0.20210131",
				"firewall-ubuntu-2.0.20210216",
				"firewall-ubuntu-2.0.20210207",
				"firewall-ubuntu-2.0.20210316",
			},
			Partitions: map[string]metal.Partition{
				"muc": *examplePartition,
			},
		}
		completeInfrastructureConfig = &metalv1alpha1.InfrastructureConfig{
			Firewall: metalv1alpha1.Firewall{
				Image: "firewall-ubuntu-2.0.19700101",
				Size:  "n1-medium-x86",
			},
		}
		completeCiliumSpec = &ciliumextensionv1alpha1.NetworkConfig{
			Debug: new(true),
			KubeProxy: &ciliumextensionv1alpha1.KubeProxy{
				ServiceHost: new("service-host"),
				ServicePort: new(int32(1)),
			},
			Hubble: &ciliumextensionv1alpha1.Hubble{
				Enabled: false,
			},
			TunnelMode: new(ciliumextensionv1alpha1.Geneve),
			Store:      new(ciliumextensionv1alpha1.Kubernetes),
			IPv6: &ciliumextensionv1alpha1.IPv6{
				Enabled: true,
			},
		}
		completeShootSpec = &gardenv1beta1.Shoot{
			Spec: gardenv1beta1.ShootSpec{
				Kubernetes: gardenv1beta1.Kubernetes{
					KubeControllerManager: &gardenv1beta1.KubeControllerManagerConfig{
						NodeCIDRMaskSize: new(int32(24)),
					},
					Kubelet: &gardenv1beta1.KubeletConfig{
						MaxPods: new(int32(200)),
					},
					KubeProxy: &gardenv1beta1.KubeProxyConfig{
						Enabled: new(true),
					},
				},
				Networking: &gardenv1beta1.Networking{
					Type:           new("cilium"),
					ProviderConfig: mustEncode(t, completeCiliumSpec),
					Pods:           new("10.240.0.0/14"),
					Services:       new("10.248.0.0/19"),
				},
				Provider: gardenv1beta1.Provider{
					InfrastructureConfig: mustEncode(t, completeInfrastructureConfig),
				},
			},
		}
	)

	tests := []struct {
		name  string
		shoot *gardenv1beta1.Shoot
		want  *gardenv1beta1.Shoot
	}{
		{
			name: "empty spec",
			shoot: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{},
			},
			want: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{
					Kubernetes: gardenv1beta1.Kubernetes{
						KubeControllerManager: &gardenv1beta1.KubeControllerManagerConfig{
							NodeCIDRMaskSize: new(int32(23)),
						},
						Kubelet: &gardenv1beta1.KubeletConfig{
							MaxPods: new(int32(250)),
						},
					},
					Provider: gardenv1beta1.Provider{
						InfrastructureConfig: &runtime.RawExtension{
							Object: &metalv1alpha1.InfrastructureConfig{
								Firewall: metalv1alpha1.Firewall{
									Image: "firewall-2.0.20210207",
									Size:  "n1-medium-x86",
								},
							},
						},
					},
				},
			},
		},
		{
			name:  "complete spec does not change",
			shoot: completeShootSpec.DeepCopy(),
			want:  completeShootSpec.DeepCopy(),
		},
		{
			name: "if networking config is present, provider config stays untouched",
			shoot: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{
					Kubernetes: gardenv1beta1.Kubernetes{
						KubeControllerManager: &gardenv1beta1.KubeControllerManagerConfig{
							NodeCIDRMaskSize: new(int32(24)),
						},
						Kubelet: &gardenv1beta1.KubeletConfig{
							MaxPods: new(int32(200)),
						},
					},
					Provider: gardenv1beta1.Provider{
						InfrastructureConfig: &runtime.RawExtension{
							Object: &metalv1alpha1.InfrastructureConfig{
								Firewall: metalv1alpha1.Firewall{
									Image: "firewall-2.0.20210207",
									Size:  "n1-medium-x86",
								},
							},
						},
					},
					Networking: &gardenv1beta1.Networking{
						Type: new("calico"),
						ProviderConfig: &runtime.RawExtension{
							Object: &calicoextensionv1alpha1.NetworkConfig{
								Backend: new(calicoextensionv1alpha1.Bird),
							},
						},
						Pods:     new("10.240.0.0/14"),
						Services: new("10.248.0.0/19"),
					},
				},
			},
			want: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{
					Kubernetes: gardenv1beta1.Kubernetes{
						KubeControllerManager: &gardenv1beta1.KubeControllerManagerConfig{
							NodeCIDRMaskSize: new(int32(24)),
						},
						Kubelet: &gardenv1beta1.KubeletConfig{
							MaxPods: new(int32(200)),
						},
					},
					Provider: gardenv1beta1.Provider{
						InfrastructureConfig: &runtime.RawExtension{
							Object: &metalv1alpha1.InfrastructureConfig{
								Firewall: metalv1alpha1.Firewall{
									Image: "firewall-2.0.20210207",
									Size:  "n1-medium-x86",
								},
							},
						},
					},
					Networking: &gardenv1beta1.Networking{
						Type:     new("calico"),
						Pods:     new("10.240.0.0/14"),
						Services: new("10.248.0.0/19"),
						ProviderConfig: &runtime.RawExtension{
							Object: &calicoextensionv1alpha1.NetworkConfig{
								Backend: new(calicoextensionv1alpha1.Bird),
							},
						},
					},
				},
			},
		},
		{
			name: "empty provider config will be defaulted",
			shoot: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{
					Kubernetes: gardenv1beta1.Kubernetes{
						KubeControllerManager: &gardenv1beta1.KubeControllerManagerConfig{
							NodeCIDRMaskSize: new(int32(24)),
						},
						Kubelet: &gardenv1beta1.KubeletConfig{
							MaxPods: new(int32(200)),
						},
					},
					Provider: gardenv1beta1.Provider{
						InfrastructureConfig: &runtime.RawExtension{
							Object: &metalv1alpha1.InfrastructureConfig{
								Firewall: metalv1alpha1.Firewall{
									Image: "firewall-2.0.20210207",
									Size:  "n1-medium-x86",
								},
							},
						},
						Workers: []gardenv1beta1.Worker{
							{},
						},
					},
				},
			},
			want: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{
					Kubernetes: gardenv1beta1.Kubernetes{
						KubeControllerManager: &gardenv1beta1.KubeControllerManagerConfig{
							NodeCIDRMaskSize: new(int32(24)),
						},
						Kubelet: &gardenv1beta1.KubeletConfig{
							MaxPods: new(int32(200)),
						},
						KubeProxy: &gardenv1beta1.KubeProxyConfig{
							Enabled: new(true),
						},
					},
					Provider: gardenv1beta1.Provider{
						InfrastructureConfig: &runtime.RawExtension{
							Object: &metalv1alpha1.InfrastructureConfig{
								Firewall: metalv1alpha1.Firewall{
									Image: "firewall-2.0.20210207",
									Size:  "n1-medium-x86",
								},
							},
						},
						Workers: []gardenv1beta1.Worker{
							{},
						},
					},
					Networking: &gardenv1beta1.Networking{
						Type:     new("calico"),
						Pods:     new("10.240.0.0/13"),
						Services: new("10.248.0.0/18"),
						ProviderConfig: &runtime.RawExtension{
							Object: &calicoextensionv1alpha1.NetworkConfig{
								Backend: new(calicoextensionv1alpha1.None),
								IPv4: &calicoextensionv1alpha1.IPv4{
									Mode: new(calicoextensionv1alpha1.Never),
								},
								Typha: &calicoextensionv1alpha1.Typha{
									Enabled: false,
								},
							},
						},
					},
				},
			},
		},
		{
			name: "cilium networking provider config will be defaulted",
			shoot: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{
					Kubernetes: gardenv1beta1.Kubernetes{
						KubeControllerManager: &gardenv1beta1.KubeControllerManagerConfig{
							NodeCIDRMaskSize: new(int32(24)),
						},
						Kubelet: &gardenv1beta1.KubeletConfig{
							MaxPods: new(int32(200)),
						},
					},
					Provider: gardenv1beta1.Provider{
						InfrastructureConfig: &runtime.RawExtension{
							Object: &metalv1alpha1.InfrastructureConfig{
								Firewall: metalv1alpha1.Firewall{
									Image: "firewall-2.0.20210207",
									Size:  "n1-medium-x86",
								},
							},
						},
						Workers: []gardenv1beta1.Worker{
							{},
						},
					},
					Networking: &gardenv1beta1.Networking{
						Type: new("cilium"),
					},
				},
			},
			want: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{
					Kubernetes: gardenv1beta1.Kubernetes{
						KubeControllerManager: &gardenv1beta1.KubeControllerManagerConfig{
							NodeCIDRMaskSize: new(int32(24)),
						},
						Kubelet: &gardenv1beta1.KubeletConfig{
							MaxPods: new(int32(200)),
						},
						KubeProxy: &gardenv1beta1.KubeProxyConfig{
							Enabled: new(false),
						},
					},
					Provider: gardenv1beta1.Provider{
						InfrastructureConfig: &runtime.RawExtension{
							Object: &metalv1alpha1.InfrastructureConfig{
								Firewall: metalv1alpha1.Firewall{
									Image: "firewall-2.0.20210207",
									Size:  "n1-medium-x86",
								},
							},
						},
						Workers: []gardenv1beta1.Worker{
							{},
						},
					},
					Networking: &gardenv1beta1.Networking{
						Type:     new("cilium"),
						Pods:     new("10.240.0.0/13"),
						Services: new("10.248.0.0/18"),
						ProviderConfig: &runtime.RawExtension{
							Object: &ciliumextensionv1alpha1.NetworkConfig{
								Hubble: &ciliumextensionv1alpha1.Hubble{
									Enabled: true,
								},
								TunnelMode:                   new(ciliumextensionv1alpha1.Disabled),
								MTU:                          new(1440),
								Devices:                      []string{"lan+", "lo"},
								DirectRoutingDevice:          new("lo"),
								LoadBalancingMode:            new(ciliumextensionv1alpha1.DSR),
								IPv4NativeRoutingCIDREnabled: new(true),
								BGPControlPlane:              &ciliumextensionv1alpha1.BGPControlPlane{Enabled: true},
							},
						},
					},
				},
			},
		},
		{
			name: "IPv6-only shoot gets IPv6 networks and no IPv4 defaults",
			shoot: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{
					Kubernetes: gardenv1beta1.Kubernetes{
						Kubelet: &gardenv1beta1.KubeletConfig{
							MaxPods: new(int32(200)),
						},
					},
					Provider: gardenv1beta1.Provider{
						InfrastructureConfig: mustEncode(t, completeInfrastructureConfig),
						Workers:              []gardenv1beta1.Worker{{}},
					},
					Networking: &gardenv1beta1.Networking{
						Type:           new("cilium"),
						ProviderConfig: mustEncode(t, completeCiliumSpec),
						IPFamilies:     []gardenv1beta1.IPFamily{gardenv1beta1.IPFamilyIPv6},
					},
				},
			},
			want: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{
					Kubernetes: gardenv1beta1.Kubernetes{
						KubeControllerManager: &gardenv1beta1.KubeControllerManagerConfig{
							NodeCIDRMaskSizeIPv6: new(int32(64)),
						},
						Kubelet: &gardenv1beta1.KubeletConfig{
							MaxPods: new(int32(200)),
						},
					},
					Provider: gardenv1beta1.Provider{
						InfrastructureConfig: &runtime.RawExtension{Object: completeInfrastructureConfig},
						Workers:              []gardenv1beta1.Worker{{}},
					},
					Networking: &gardenv1beta1.Networking{
						Type:           new("cilium"),
						ProviderConfig: mustEncode(t, completeCiliumSpec),
						Pods:           new("fd00:10:240::/48"),
						Services:       new("fd00:10:248::/112"),
						IPFamilies:     []gardenv1beta1.IPFamily{gardenv1beta1.IPFamilyIPv6},
					},
				},
			},
		},
		{
			name: "dual-stack shoot with cilium gets IPv6 defaults",
			shoot: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{
					Kubernetes: gardenv1beta1.Kubernetes{
						Kubelet: &gardenv1beta1.KubeletConfig{
							MaxPods: new(int32(200)),
						},
					},
					Provider: gardenv1beta1.Provider{
						InfrastructureConfig: mustEncode(t, completeInfrastructureConfig),
						Workers:              []gardenv1beta1.Worker{{}},
					},
					Networking: &gardenv1beta1.Networking{
						Type:       new("cilium"),
						IPFamilies: []gardenv1beta1.IPFamily{gardenv1beta1.IPFamilyIPv4, gardenv1beta1.IPFamilyIPv6},
					},
				},
			},
			want: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{
					Kubernetes: gardenv1beta1.Kubernetes{
						KubeControllerManager: &gardenv1beta1.KubeControllerManagerConfig{
							NodeCIDRMaskSize:     new(int32(23)),
							NodeCIDRMaskSizeIPv6: new(int32(64)),
						},
						Kubelet: &gardenv1beta1.KubeletConfig{
							MaxPods: new(int32(200)),
						},
						KubeProxy: &gardenv1beta1.KubeProxyConfig{
							Enabled: new(false),
						},
					},
					Provider: gardenv1beta1.Provider{
						InfrastructureConfig: &runtime.RawExtension{Object: completeInfrastructureConfig},
						Workers:              []gardenv1beta1.Worker{{}},
					},
					Networking: &gardenv1beta1.Networking{
						Type:       new("cilium"),
						IPFamilies: []gardenv1beta1.IPFamily{gardenv1beta1.IPFamilyIPv4, gardenv1beta1.IPFamilyIPv6},
						Pods:       new("10.240.0.0/13"),
						Services:   new("10.248.0.0/18"),
						ProviderConfig: &runtime.RawExtension{
							Object: &ciliumextensionv1alpha1.NetworkConfig{
								Hubble: &ciliumextensionv1alpha1.Hubble{
									Enabled: true,
								},
								TunnelMode:                   new(ciliumextensionv1alpha1.Disabled),
								MTU:                          new(1440),
								Devices:                      []string{"lan+", "lo"},
								DirectRoutingDevice:          new("lo"),
								LoadBalancingMode:            new(ciliumextensionv1alpha1.DSR),
								IPv4NativeRoutingCIDREnabled: new(true),
								IPv6NativeRoutingCIDREnabled: new(true),
								EnableIPv6Masquerade:         new(true),
								BGPControlPlane:              &ciliumextensionv1alpha1.BGPControlPlane{Enabled: true},
							},
						},
					},
				},
			},
		},
		{
			name: "dual-stack shoot with calico gets IPv6 defaults",
			shoot: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{
					Kubernetes: gardenv1beta1.Kubernetes{
						Kubelet: &gardenv1beta1.KubeletConfig{
							MaxPods: new(int32(200)),
						},
					},
					Provider: gardenv1beta1.Provider{
						InfrastructureConfig: mustEncode(t, completeInfrastructureConfig),
						Workers:              []gardenv1beta1.Worker{{}},
					},
					Networking: &gardenv1beta1.Networking{
						Type:       new("calico"),
						IPFamilies: []gardenv1beta1.IPFamily{gardenv1beta1.IPFamilyIPv4, gardenv1beta1.IPFamilyIPv6},
					},
				},
			},
			want: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{
					Kubernetes: gardenv1beta1.Kubernetes{
						KubeControllerManager: &gardenv1beta1.KubeControllerManagerConfig{
							NodeCIDRMaskSize:     new(int32(23)),
							NodeCIDRMaskSizeIPv6: new(int32(64)),
						},
						Kubelet: &gardenv1beta1.KubeletConfig{
							MaxPods: new(int32(200)),
						},
						KubeProxy: &gardenv1beta1.KubeProxyConfig{
							Enabled: new(true),
						},
					},
					Provider: gardenv1beta1.Provider{
						InfrastructureConfig: &runtime.RawExtension{Object: completeInfrastructureConfig},
						Workers:              []gardenv1beta1.Worker{{}},
					},
					Networking: &gardenv1beta1.Networking{
						Type:       new("calico"),
						IPFamilies: []gardenv1beta1.IPFamily{gardenv1beta1.IPFamilyIPv4, gardenv1beta1.IPFamilyIPv6},
						Pods:       new("10.240.0.0/13"),
						Services:   new("10.248.0.0/18"),
						ProviderConfig: &runtime.RawExtension{
							Object: &calicoextensionv1alpha1.NetworkConfig{
								Backend: new(calicoextensionv1alpha1.None),
								IPv4: &calicoextensionv1alpha1.IPv4{
									Mode: new(calicoextensionv1alpha1.Never),
								},
								IPv6: &calicoextensionv1alpha1.IPv6{
									Mode:             new(calicoextensionv1alpha1.Never),
									SourceNATEnabled: new(true),
								},
								Typha: &calicoextensionv1alpha1.Typha{
									Enabled: false,
								},
							},
						},
					},
				},
			},
		},
		{
			name: "IPv6-only shoot with cilium gets no IPv4 cilium defaults",
			shoot: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{
					Kubernetes: gardenv1beta1.Kubernetes{
						Kubelet: &gardenv1beta1.KubeletConfig{
							MaxPods: new(int32(200)),
						},
					},
					Provider: gardenv1beta1.Provider{
						InfrastructureConfig: mustEncode(t, completeInfrastructureConfig),
						Workers:              []gardenv1beta1.Worker{{}},
					},
					Networking: &gardenv1beta1.Networking{
						Type:       new("cilium"),
						IPFamilies: []gardenv1beta1.IPFamily{gardenv1beta1.IPFamilyIPv6},
					},
				},
			},
			want: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{
					Kubernetes: gardenv1beta1.Kubernetes{
						KubeControllerManager: &gardenv1beta1.KubeControllerManagerConfig{
							NodeCIDRMaskSizeIPv6: new(int32(64)),
						},
						Kubelet: &gardenv1beta1.KubeletConfig{
							MaxPods: new(int32(200)),
						},
						KubeProxy: &gardenv1beta1.KubeProxyConfig{
							Enabled: new(false),
						},
					},
					Provider: gardenv1beta1.Provider{
						InfrastructureConfig: &runtime.RawExtension{Object: completeInfrastructureConfig},
						Workers:              []gardenv1beta1.Worker{{}},
					},
					Networking: &gardenv1beta1.Networking{
						Type:       new("cilium"),
						IPFamilies: []gardenv1beta1.IPFamily{gardenv1beta1.IPFamilyIPv6},
						Pods:       new("fd00:10:240::/48"),
						Services:   new("fd00:10:248::/112"),
						ProviderConfig: &runtime.RawExtension{
							Object: &ciliumextensionv1alpha1.NetworkConfig{
								Hubble: &ciliumextensionv1alpha1.Hubble{
									Enabled: true,
								},
								TunnelMode:                   new(ciliumextensionv1alpha1.Disabled),
								MTU:                          new(1440),
								Devices:                      []string{"lan+", "lo"},
								DirectRoutingDevice:          new("lo"),
								LoadBalancingMode:            new(ciliumextensionv1alpha1.DSR),
								IPv6NativeRoutingCIDREnabled: new(true),
								EnableIPv6Masquerade:         new(true),
								BGPControlPlane:              &ciliumextensionv1alpha1.BGPControlPlane{Enabled: true},
							},
						},
					},
				},
			},
		},
		{
			name: "IPv6-only shoot with calico gets no ipv4 block",
			shoot: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{
					Kubernetes: gardenv1beta1.Kubernetes{
						Kubelet: &gardenv1beta1.KubeletConfig{
							MaxPods: new(int32(200)),
						},
					},
					Provider: gardenv1beta1.Provider{
						InfrastructureConfig: mustEncode(t, completeInfrastructureConfig),
						Workers:              []gardenv1beta1.Worker{{}},
					},
					Networking: &gardenv1beta1.Networking{
						Type:       new("calico"),
						IPFamilies: []gardenv1beta1.IPFamily{gardenv1beta1.IPFamilyIPv6},
					},
				},
			},
			want: &gardenv1beta1.Shoot{
				Spec: gardenv1beta1.ShootSpec{
					Kubernetes: gardenv1beta1.Kubernetes{
						KubeControllerManager: &gardenv1beta1.KubeControllerManagerConfig{
							NodeCIDRMaskSizeIPv6: new(int32(64)),
						},
						Kubelet: &gardenv1beta1.KubeletConfig{
							MaxPods: new(int32(200)),
						},
						KubeProxy: &gardenv1beta1.KubeProxyConfig{
							Enabled: new(true),
						},
					},
					Provider: gardenv1beta1.Provider{
						InfrastructureConfig: &runtime.RawExtension{Object: completeInfrastructureConfig},
						Workers:              []gardenv1beta1.Worker{{}},
					},
					Networking: &gardenv1beta1.Networking{
						Type:       new("calico"),
						IPFamilies: []gardenv1beta1.IPFamily{gardenv1beta1.IPFamilyIPv6},
						Pods:       new("fd00:10:240::/48"),
						Services:   new("fd00:10:248::/112"),
						ProviderConfig: &runtime.RawExtension{
							Object: &calicoextensionv1alpha1.NetworkConfig{
								Backend: new(calicoextensionv1alpha1.None),
								IPv6: &calicoextensionv1alpha1.IPv6{
									Mode:             new(calicoextensionv1alpha1.Never),
									SourceNATEnabled: new(true),
								},
								Typha: &calicoextensionv1alpha1.Typha{
									Enabled: false,
								},
							},
						},
					},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := &defaulter{
				decoder:      decoder,
				controlPlane: exampleControlPlane,
				partition:    examplePartition,
			}

			got := tt.shoot.DeepCopy()

			err := d.defaultShoot(got)

			require.NoError(t, err)

			if diff := cmp.Diff(tt.want, got, cmpopts.IgnoreFields(runtime.RawExtension{}, "Raw")); diff != "" {
				t.Errorf("diff (+got -want):\n %s", diff)
			}
		})
	}
}

func mustEncode(t *testing.T, from runtime.Object) *runtime.RawExtension {
	enc, err := helper.EncodeRawExtension(from)
	require.NoError(t, err)
	enc.Object = from
	return enc
}
