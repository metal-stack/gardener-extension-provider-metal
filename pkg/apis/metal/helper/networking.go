package helper

import (
	"net/netip"

	extensionscontroller "github.com/gardener/gardener/extensions/pkg/controller"
	gardencorev1beta1 "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	extensionsv1alpha1 "github.com/gardener/gardener/pkg/apis/extensions/v1alpha1"
)

// ShootIPFamilies returns the IP families of the cluster's shoot. Shoots without IP families are IPv4 single-stack.
func ShootIPFamilies(cluster *extensionscontroller.Cluster) []gardencorev1beta1.IPFamily {
	if cluster == nil || cluster.Shoot == nil || cluster.Shoot.Spec.Networking == nil || len(cluster.Shoot.Spec.Networking.IPFamilies) == 0 {
		return []gardencorev1beta1.IPFamily{gardencorev1beta1.IPFamilyIPv4}
	}
	return cluster.Shoot.Spec.Networking.IPFamilies
}

// IPFamilyOfPrefix returns the IP family of the given prefix.
func IPFamilyOfPrefix(prefix string) (gardencorev1beta1.IPFamily, bool) {
	p, err := netip.ParsePrefix(prefix)
	if err != nil {
		return "", false
	}
	if p.Addr().Is4() {
		return gardencorev1beta1.IPFamilyIPv4, true
	}
	return gardencorev1beta1.IPFamilyIPv6, true
}

// FilterPrefixesByIPFamilies returns the prefixes that belong to one of the given IP families,
// ordered like the IP families. Prefixes that cannot be parsed are dropped.
func FilterPrefixesByIPFamilies(prefixes []string, ipFamilies []gardencorev1beta1.IPFamily) []string {
	var result []string
	for _, family := range ipFamilies {
		for _, prefix := range prefixes {
			if f, ok := IPFamilyOfPrefix(prefix); ok && f == family {
				result = append(result, prefix)
			}
		}
	}
	return result
}

// GetNodeCIDRs returns all node network prefixes of the cluster, primary IP family first.
// It prefers the networking status of the infrastructure and falls back to GetNodeCIDR.
func GetNodeCIDRs(infrastructure *extensionsv1alpha1.Infrastructure, cluster *extensionscontroller.Cluster) ([]string, error) {
	if infrastructure != nil && infrastructure.Status.Networking != nil && len(infrastructure.Status.Networking.Nodes) > 0 {
		return infrastructure.Status.Networking.Nodes, nil
	}

	nodeCIDR, err := GetNodeCIDR(infrastructure, cluster)
	if err != nil {
		return nil, err
	}

	return []string{nodeCIDR}, nil
}
