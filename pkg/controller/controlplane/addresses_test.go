package controlplane

import (
	"testing"

	gardencorev1beta1 "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	"github.com/stretchr/testify/require"
)

func Test_hostCIDR(t *testing.T) {
	tests := []struct {
		ip      string
		want    string
		wantErr bool
	}{
		{ip: "10.0.0.1", want: "10.0.0.1/32"},
		{ip: "2001:db8::1", want: "2001:db8::1/128"},
		{ip: "::ffff:10.0.0.1", want: "10.0.0.1/32"},
		{ip: "api.example.com", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.ip, func(t *testing.T) {
			got, err := hostCIDR(tt.ip)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func Test_endpointCIDR(t *testing.T) {
	tests := []struct {
		endpoint string
		want     string
		wantErr  bool
	}{
		{endpoint: "10.0.0.1", want: "10.0.0.1/32"},
		{endpoint: "10.0.0.1:443", want: "10.0.0.1/32"},
		{endpoint: "2001:db8::1", want: "2001:db8::1/128"},
		{endpoint: "[2001:db8::1]:443", want: "2001:db8::1/128"},
		{endpoint: "storage.example.com:443", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.endpoint, func(t *testing.T) {
			got, err := endpointCIDR(tt.endpoint)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func Test_anyCIDRs(t *testing.T) {
	ipv4 := gardencorev1beta1.IPFamilyIPv4
	ipv6 := gardencorev1beta1.IPFamilyIPv6

	require.Equal(t, []string{"0.0.0.0/0"}, anyCIDRs(nil))
	require.Equal(t, []string{"0.0.0.0/0"}, anyCIDRs([]gardencorev1beta1.IPFamily{ipv4}))
	require.Equal(t, []string{"::/0"}, anyCIDRs([]gardencorev1beta1.IPFamily{ipv6}))
	require.Equal(t, []string{"0.0.0.0/0", "::/0"}, anyCIDRs([]gardencorev1beta1.IPFamily{ipv4, ipv6}))
}

func Test_checkDefaultExternalNetworkIPFamilies(t *testing.T) {
	ipv4 := gardencorev1beta1.IPFamilyIPv4
	ipv6 := gardencorev1beta1.IPFamilyIPv6
	dualStack := []gardencorev1beta1.IPFamily{ipv4, ipv6}

	nws := networkMap{
		"internet":    {Prefixes: []string{"185.1.2.0/24", "2001:db8:1::/48"}},
		"internet-v4": {Prefixes: []string{"185.1.2.0/24"}},
	}

	require.NoError(t, checkDefaultExternalNetworkIPFamilies(nws, "internet-v4", []gardencorev1beta1.IPFamily{ipv4}))
	require.NoError(t, checkDefaultExternalNetworkIPFamilies(nws, "", dualStack))
	require.NoError(t, checkDefaultExternalNetworkIPFamilies(nws, "internet", dualStack))
	require.EqualError(t, checkDefaultExternalNetworkIPFamilies(nws, "internet-v4", dualStack), "default external network internet-v4 has no prefix for ip family IPv6: [185.1.2.0/24]")
	require.EqualError(t, checkDefaultExternalNetworkIPFamilies(nws, "unknown", dualStack), "default external network unknown does not exist in metal-api")
}
