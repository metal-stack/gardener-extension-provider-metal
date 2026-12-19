package helper

import (
	"testing"

	extensionscontroller "github.com/gardener/gardener/extensions/pkg/controller"
	gardencorev1beta1 "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	extensionsv1alpha1 "github.com/gardener/gardener/pkg/apis/extensions/v1alpha1"
	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/require"
)

func TestFilterPrefixesByIPFamilies(t *testing.T) {
	prefixes := []string{"2001:db8::/64", "10.0.0.0/22", "invalid"}

	tests := []struct {
		name       string
		ipFamilies []gardencorev1beta1.IPFamily
		want       []string
	}{
		{name: "IPv4", ipFamilies: []gardencorev1beta1.IPFamily{gardencorev1beta1.IPFamilyIPv4}, want: []string{"10.0.0.0/22"}},
		{name: "IPv6", ipFamilies: []gardencorev1beta1.IPFamily{gardencorev1beta1.IPFamilyIPv6}, want: []string{"2001:db8::/64"}},
		{name: "dual-stack", ipFamilies: []gardencorev1beta1.IPFamily{gardencorev1beta1.IPFamilyIPv4, gardencorev1beta1.IPFamilyIPv6}, want: []string{"10.0.0.0/22", "2001:db8::/64"}},
		{name: "no families", ipFamilies: nil, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if diff := cmp.Diff(tt.want, FilterPrefixesByIPFamilies(prefixes, tt.ipFamilies)); diff != "" {
				t.Errorf("diff (+got -want):\n %s", diff)
			}
		})
	}
}

func TestShootIPFamilies(t *testing.T) {
	require.Equal(t, []gardencorev1beta1.IPFamily{gardencorev1beta1.IPFamilyIPv4}, ShootIPFamilies(nil))
	require.Equal(t, []gardencorev1beta1.IPFamily{gardencorev1beta1.IPFamilyIPv4}, ShootIPFamilies(&extensionscontroller.Cluster{Shoot: &gardencorev1beta1.Shoot{}}))

	dualStack := []gardencorev1beta1.IPFamily{gardencorev1beta1.IPFamilyIPv4, gardencorev1beta1.IPFamilyIPv6}
	cluster := &extensionscontroller.Cluster{Shoot: &gardencorev1beta1.Shoot{Spec: gardencorev1beta1.ShootSpec{Networking: &gardencorev1beta1.Networking{IPFamilies: dualStack}}}}
	require.Equal(t, dualStack, ShootIPFamilies(cluster))
}

func TestGetNodeCIDRs(t *testing.T) {
	cluster := &extensionscontroller.Cluster{Shoot: &gardencorev1beta1.Shoot{}}

	infra := &extensionsv1alpha1.Infrastructure{Status: extensionsv1alpha1.InfrastructureStatus{
		NodesCIDR: new("10.0.0.0/22"),
		Networking: &extensionsv1alpha1.InfrastructureStatusNetworking{
			Nodes: []string{"10.0.0.0/22", "2001:db8::/64"},
		},
	}}
	got, err := GetNodeCIDRs(infra, cluster)
	require.NoError(t, err)
	require.Equal(t, []string{"10.0.0.0/22", "2001:db8::/64"}, got)

	legacy := &extensionsv1alpha1.Infrastructure{Status: extensionsv1alpha1.InfrastructureStatus{NodesCIDR: new("10.0.0.0/22")}}
	got, err = GetNodeCIDRs(legacy, cluster)
	require.NoError(t, err)
	require.Equal(t, []string{"10.0.0.0/22"}, got)

	_, err = GetNodeCIDRs(&extensionsv1alpha1.Infrastructure{}, cluster)
	require.Error(t, err)
}
