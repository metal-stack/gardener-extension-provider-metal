package controlplane

import (
	"fmt"
	"net"
	"net/netip"
	"slices"

	gardencorev1beta1 "github.com/gardener/gardener/pkg/apis/core/v1beta1"

	"github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/metal/helper"
)

const (
	ipv4Any = "0.0.0.0/0"
	ipv6Any = "::/0"
)

// hostCIDR returns the host prefix of an ip address, /32 for IPv4 and /128 for IPv6.
func hostCIDR(ip string) (string, error) {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return "", err
	}
	addr = addr.Unmap()
	return netip.PrefixFrom(addr, addr.BitLen()).String(), nil
}

// endpointCIDR returns the host prefix of an endpoint that is either an ip address or an ip address with a port,
// e.g. 10.0.0.1:443 or [2001:db8::1]:443.
func endpointCIDR(endpoint string) (string, error) {
	if cidr, err := hostCIDR(endpoint); err == nil {
		return cidr, nil
	}

	host, _, err := net.SplitHostPort(endpoint)
	if err != nil {
		return "", fmt.Errorf("invalid endpoint %q: %w", endpoint, err)
	}

	cidr, err := hostCIDR(host)
	if err != nil {
		return "", fmt.Errorf("invalid endpoint %q: %w", endpoint, err)
	}

	return cidr, nil
}

// endpointCIDRs returns the host prefixes of the given endpoints.
func endpointCIDRs(endpoints []string) ([]string, error) {
	var cidrs []string
	for _, e := range endpoints {
		cidr, err := endpointCIDR(e)
		if err != nil {
			return nil, err
		}
		cidrs = append(cidrs, cidr)
	}
	return cidrs, nil
}

// anyCIDRs returns the prefixes matching all addresses of the given ip families.
func anyCIDRs(ipFamilies []gardencorev1beta1.IPFamily) []string {
	var cidrs []string
	if len(ipFamilies) == 0 || slices.Contains(ipFamilies, gardencorev1beta1.IPFamilyIPv4) {
		cidrs = append(cidrs, ipv4Any)
	}
	if slices.Contains(ipFamilies, gardencorev1beta1.IPFamilyIPv6) {
		cidrs = append(cidrs, ipv6Any)
	}
	return cidrs
}

// checkDefaultExternalNetworkIPFamilies checks that the default external network has a prefix in every ip family of the shoot,
// so the cloud-controller-manager can assign load balancer ips of every family. IPv4 shoots are not checked.
func checkDefaultExternalNetworkIPFamilies(nws networkMap, networkID string, ipFamilies []gardencorev1beta1.IPFamily) error {
	if networkID == "" || gardencorev1beta1.IsIPv4SingleStack(ipFamilies) {
		return nil
	}

	nw, ok := nws[networkID]
	if !ok {
		return fmt.Errorf("default external network %s does not exist in metal-api", networkID)
	}

	for _, family := range ipFamilies {
		if len(helper.FilterPrefixesByIPFamilies(nw.Prefixes, []gardencorev1beta1.IPFamily{family})) == 0 {
			return fmt.Errorf("default external network %s has no prefix for ip family %s: %v", networkID, family, nw.Prefixes)
		}
	}

	return nil
}
