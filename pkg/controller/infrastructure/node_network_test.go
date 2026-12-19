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
			name: "allocates a new network and keeps only IPv4 prefixes for IPv4 shoots",
			mockFn: func(m *mock.Mock) {
				m.On("AllocateNetwork", mock.Anything, nil).Return(&network.AllocateNetworkCreated{Payload: dualStackNetwork}, nil)
			},
			want: &nodeNetwork{id: "network-1", prefixes: []string{"10.0.0.0/22"}},
		},
		{
			name:       "orders dual-stack prefixes by ip families",
			ipFamilies: []gardencorev1beta1.IPFamily{gardencorev1beta1.IPFamilyIPv4, gardencorev1beta1.IPFamilyIPv6},
			mockFn: func(m *mock.Mock) {
				m.On("AllocateNetwork", mock.Anything, nil).Return(&network.AllocateNetworkCreated{Payload: dualStackNetwork}, nil)
			},
			want: &nodeNetwork{id: "network-1", prefixes: []string{"10.0.0.0/22", "2001:db8::/64"}},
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
	cluster := &extensionscontroller.Cluster{
		Shoot: &gardencorev1beta1.Shoot{
			Spec: gardencorev1beta1.ShootSpec{
				Networking: &gardencorev1beta1.Networking{
					Pods:     new("10.240.0.0/13"),
					Services: new("10.248.0.0/18"),
				},
			},
		},
	}

	got := networkingStatus([]string{"10.0.0.0/22"}, cluster)

	want := &extensionsv1alpha1.InfrastructureStatusNetworking{
		Nodes:    []string{"10.0.0.0/22"},
		Pods:     []string{"10.240.0.0/13"},
		Services: []string{"10.248.0.0/18"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("diff (+got -want):\n %s", diff)
	}
}
