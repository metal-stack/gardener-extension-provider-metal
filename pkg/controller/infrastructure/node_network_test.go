package infrastructure

import (
	"context"
	"testing"

	extensionscontroller "github.com/gardener/gardener/extensions/pkg/controller"
	gardencorev1beta1 "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	extensionsv1alpha1 "github.com/gardener/gardener/pkg/apis/extensions/v1alpha1"
	"github.com/go-logr/logr"
	"github.com/google/go-cmp/cmp"
	"github.com/metal-stack/metal-go/api/client/network"
	"github.com/metal-stack/metal-go/api/models"
	testclient "github.com/metal-stack/metal-go/test/client"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/config"
	metalapi "github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/metal"
)

func Test_ensureNodeNetwork(t *testing.T) {
	dualStackNetwork := &models.V1NetworkResponse{
		ID:       new("network-1"),
		Prefixes: []string{"2001:db8::/64", "10.0.0.0/22"},
	}

	tests := []struct {
		name       string
		ipFamilies []gardencorev1beta1.IPFamily
		specNodes  *string
		statusCIDR *string
		status     *metalapi.InfrastructureStatus
		mockFn     func(m *mock.Mock)
		want       *nodeNetwork
		wantErr    string
	}{
		{
			name: "allocates an IPv4 network for IPv4 shoots",
			mockFn: func(m *mock.Mock) {
				m.On("AllocateNetwork", allocateWithFamily("IPv4"), nil).Return(&network.AllocateNetworkCreated{Payload: dualStackNetwork}, nil)
			},
			want: &nodeNetwork{id: "network-1", prefixes: []string{"10.0.0.0/22"}},
		},
		{
			name:       "allocates an IPv6 network for IPv6 shoots",
			ipFamilies: []gardencorev1beta1.IPFamily{gardencorev1beta1.IPFamilyIPv6},
			mockFn: func(m *mock.Mock) {
				m.On("AllocateNetwork", allocateWithFamily("IPv6"), nil).Return(&network.AllocateNetworkCreated{Payload: dualStackNetwork}, nil)
			},
			want: &nodeNetwork{id: "network-1", prefixes: []string{"2001:db8::/64"}},
		},
		{
			name:       "allocates a dual-stack network without family and orders prefixes by ip families",
			ipFamilies: []gardencorev1beta1.IPFamily{gardencorev1beta1.IPFamilyIPv4, gardencorev1beta1.IPFamilyIPv6},
			mockFn: func(m *mock.Mock) {
				m.On("AllocateNetwork", allocateWithFamily(""), nil).Return(&network.AllocateNetworkCreated{Payload: dualStackNetwork}, nil)
			},
			want: &nodeNetwork{id: "network-1", prefixes: []string{"10.0.0.0/22", "2001:db8::/64"}},
		},
		{
			name:       "fails if a dual-stack network lacks a family",
			ipFamilies: []gardencorev1beta1.IPFamily{gardencorev1beta1.IPFamilyIPv4, gardencorev1beta1.IPFamilyIPv6},
			mockFn: func(m *mock.Mock) {
				m.On("AllocateNetwork", mock.Anything, nil).Return(&network.AllocateNetworkCreated{Payload: &models.V1NetworkResponse{
					ID:       new("network-1"),
					Prefixes: []string{"10.0.0.0/22"},
				}}, nil)
			},
			wantErr: "node network network-1 has no prefix for the shoot's ip families [IPv6]: [10.0.0.0/22]",
		},
		{
			name:   "uses the network id from the status",
			status: &metalapi.InfrastructureStatus{NetworkID: new("network-1")},
			mockFn: func(m *mock.Mock) {
				m.On("FindNetwork", mock.Anything, nil).Return(&network.FindNetworkOK{Payload: dualStackNetwork}, nil)
			},
			want: &nodeNetwork{id: "network-1", prefixes: []string{"10.0.0.0/22"}},
		},
		{
			name:      "finds the network of the node cidr in the shoot spec",
			specNodes: new("10.0.0.0/22"),
			mockFn: func(m *mock.Mock) {
				m.On("FindNetworks", mock.Anything, nil).Return(&network.FindNetworksOK{Payload: []*models.V1NetworkResponse{dualStackNetwork}}, nil)
			},
			want: &nodeNetwork{id: "network-1", prefixes: []string{"10.0.0.0/22"}},
		},
		{
			name:      "uses the node cidr in the shoot spec if no network is found",
			specNodes: new("10.0.0.0/22"),
			mockFn: func(m *mock.Mock) {
				m.On("FindNetworks", mock.Anything, nil).Return(&network.FindNetworksOK{}, nil)
			},
			want: &nodeNetwork{prefixes: []string{"10.0.0.0/22"}},
		},
		{
			name:       "finds the network of the node cidr in the infrastructure status",
			statusCIDR: new("10.0.0.0/22"),
			mockFn: func(m *mock.Mock) {
				m.On("FindNetworks", mock.Anything, nil).Return(&network.FindNetworksOK{Payload: []*models.V1NetworkResponse{dualStackNetwork}}, nil)
			},
			want: &nodeNetwork{id: "network-1", prefixes: []string{"10.0.0.0/22"}},
		},
		{
			name:       "fails if the network of the infrastructure status disappeared",
			statusCIDR: new("10.0.0.0/22"),
			mockFn: func(m *mock.Mock) {
				m.On("FindNetworks", mock.Anything, nil).Return(&network.FindNetworksOK{}, nil)
			},
			wantErr: "node network disappeared from cloud provider: 10.0.0.0/22",
		},
		{
			name: "fails if the network has no prefix of the shoot's ip families",
			mockFn: func(m *mock.Mock) {
				m.On("AllocateNetwork", mock.Anything, nil).Return(&network.AllocateNetworkCreated{Payload: &models.V1NetworkResponse{
					ID:       new("network-1"),
					Prefixes: []string{"2001:db8::/64"},
				}}, nil)
			},
			wantErr: "node network network-1 has no prefix for the shoot's ip families [IPv4]: [2001:db8::/64]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, mclient := testclient.NewMetalMockClient(t, &testclient.MetalMockFns{Network: tt.mockFn})

			r := &networkReconciler{
				logger: logr.Discard(),
				infrastructure: &extensionsv1alpha1.Infrastructure{
					Status: extensionsv1alpha1.InfrastructureStatus{NodesCIDR: tt.statusCIDR},
				},
				infrastructureConfig: &metalapi.InfrastructureConfig{ProjectID: "project", PartitionID: "partition"},
				cluster: &extensionscontroller.Cluster{
					Shoot: &gardencorev1beta1.Shoot{
						ObjectMeta: metav1.ObjectMeta{Name: "shoot"},
						Spec: gardencorev1beta1.ShootSpec{
							Networking: &gardencorev1beta1.Networking{
								IPFamilies: tt.ipFamilies,
								Nodes:      tt.specNodes,
							},
						},
					},
				},
				mclient:   mclient,
				clusterID: "cluster",
			}

			got, err := ensureNodeNetwork(context.Background(), r, tt.status)
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)

			if diff := cmp.Diff(tt.want, got, cmp.AllowUnexported(nodeNetwork{})); diff != "" {
				t.Errorf("diff (+got -want):\n %s", diff)
			}
		})
	}
}

func Test_networkingStatus(t *testing.T) {
	dualStack := []gardencorev1beta1.IPFamily{gardencorev1beta1.IPFamilyIPv4, gardencorev1beta1.IPFamilyIPv6}

	tests := []struct {
		name       string
		ipFamilies []gardencorev1beta1.IPFamily
		nodes      []string
		existing   *extensionsv1alpha1.InfrastructureStatusNetworking
		config     config.ControllerConfiguration
		want       *extensionsv1alpha1.InfrastructureStatusNetworking
	}{
		{
			name:  "IPv4 uses the spec",
			nodes: []string{"10.0.0.0/22"},
			want: &extensionsv1alpha1.InfrastructureStatusNetworking{
				Nodes:    []string{"10.0.0.0/22"},
				Pods:     []string{"10.240.0.0/13"},
				Services: []string{"10.248.0.0/18"},
			},
		},
		{
			name:       "dual-stack adds the default IPv6 networks",
			ipFamilies: dualStack,
			nodes:      []string{"10.0.0.0/22", "2001:db8::/64"},
			want: &extensionsv1alpha1.InfrastructureStatusNetworking{
				Nodes:    []string{"10.0.0.0/22", "2001:db8::/64"},
				Pods:     []string{"10.240.0.0/13", "fd00:10:240::/48"},
				Services: []string{"10.248.0.0/18", "fd00:10:248::/112"},
			},
		},
		{
			name:       "dual-stack uses the configured IPv6 networks",
			ipFamilies: dualStack,
			nodes:      []string{"10.0.0.0/22", "2001:db8::/64"},
			config: config.ControllerConfiguration{IPv6: &config.IPv6Configuration{
				PodsCIDR:     new("fd00:1::/48"),
				ServicesCIDR: new("fd00:2::/112"),
			}},
			want: &extensionsv1alpha1.InfrastructureStatusNetworking{
				Nodes:    []string{"10.0.0.0/22", "2001:db8::/64"},
				Pods:     []string{"10.240.0.0/13", "fd00:1::/48"},
				Services: []string{"10.248.0.0/18", "fd00:2::/112"},
			},
		},
		{
			name:       "dual-stack keeps the IPv6 networks of the existing status",
			ipFamilies: dualStack,
			nodes:      []string{"10.0.0.0/22", "2001:db8::/64"},
			existing: &extensionsv1alpha1.InfrastructureStatusNetworking{
				Pods:     []string{"10.240.0.0/13", "fd00:aa::/48"},
				Services: []string{"10.248.0.0/18", "fd00:bb::/112"},
			},
			config: config.ControllerConfiguration{IPv6: &config.IPv6Configuration{
				PodsCIDR:     new("fd00:1::/48"),
				ServicesCIDR: new("fd00:2::/112"),
			}},
			want: &extensionsv1alpha1.InfrastructureStatusNetworking{
				Nodes:    []string{"10.0.0.0/22", "2001:db8::/64"},
				Pods:     []string{"10.240.0.0/13", "fd00:aa::/48"},
				Services: []string{"10.248.0.0/18", "fd00:bb::/112"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cluster := &extensionscontroller.Cluster{
				Shoot: &gardencorev1beta1.Shoot{
					Spec: gardencorev1beta1.ShootSpec{
						Networking: &gardencorev1beta1.Networking{
							IPFamilies: tt.ipFamilies,
							Pods:       new("10.240.0.0/13"),
							Services:   new("10.248.0.0/18"),
						},
					},
				},
			}

			got := networkingStatus(tt.nodes, cluster, tt.existing, tt.config)
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("diff (+got -want):\n %s", diff)
			}
		})
	}
}

func Test_checkFirewallNetworkIPFamilies(t *testing.T) {
	dualStack := []gardencorev1beta1.IPFamily{gardencorev1beta1.IPFamilyIPv4, gardencorev1beta1.IPFamilyIPv6}

	tests := []struct {
		name       string
		ipFamilies []gardencorev1beta1.IPFamily
		mockFn     func(m *mock.Mock)
		wantErr    string
	}{
		{
			name: "IPv4 shoots are not checked",
		},
		{
			name:       "dual-stack passes if the networks cover both families",
			ipFamilies: dualStack,
			mockFn: func(m *mock.Mock) {
				m.On("FindNetwork", mock.Anything, nil).Return(&network.FindNetworkOK{Payload: &models.V1NetworkResponse{Prefixes: []string{"185.1.2.0/24", "2001:db8:1::/48"}}}, nil)
			},
		},
		{
			name:       "dual-stack fails if no network has an IPv6 prefix",
			ipFamilies: dualStack,
			mockFn: func(m *mock.Mock) {
				m.On("FindNetwork", mock.Anything, nil).Return(&network.FindNetworkOK{Payload: &models.V1NetworkResponse{Prefixes: []string{"185.1.2.0/24"}}}, nil)
			},
			wantErr: "the firewall networks [internet] have no prefix for the shoot's ip families [IPv6]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, mclient := testclient.NewMetalMockClient(t, &testclient.MetalMockFns{Network: tt.mockFn})

			r := &networkReconciler{
				infrastructureConfig: &metalapi.InfrastructureConfig{Firewall: metalapi.Firewall{Networks: []string{"internet"}}},
				cluster: &extensionscontroller.Cluster{
					Shoot: &gardencorev1beta1.Shoot{
						Spec: gardencorev1beta1.ShootSpec{
							Networking: &gardencorev1beta1.Networking{IPFamilies: tt.ipFamilies},
						},
					},
				},
				mclient: mclient,
			}

			err := checkFirewallNetworkIPFamilies(context.Background(), r)
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func allocateWithFamily(family string) any {
	return mock.MatchedBy(func(params *network.AllocateNetworkParams) bool {
		return params.Body != nil && params.Body.Addressfamily == family
	})
}

func Test_networkingStatus_IPv6Only(t *testing.T) {
	cluster := &extensionscontroller.Cluster{
		Shoot: &gardencorev1beta1.Shoot{
			Spec: gardencorev1beta1.ShootSpec{
				Networking: &gardencorev1beta1.Networking{
					IPFamilies: []gardencorev1beta1.IPFamily{gardencorev1beta1.IPFamilyIPv6},
					Pods:       new("fd00:10:240::/48"),
					Services:   new("fd00:10:248::/112"),
				},
			},
		},
	}

	got := networkingStatus([]string{"2001:db8::/64"}, cluster, nil, config.ControllerConfiguration{})

	want := &extensionsv1alpha1.InfrastructureStatusNetworking{
		Nodes:    []string{"2001:db8::/64"},
		Pods:     []string{"fd00:10:240::/48"},
		Services: []string{"fd00:10:248::/112"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("diff (+got -want):\n %s", diff)
	}
}
