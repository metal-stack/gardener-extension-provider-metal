package validation

import (
	"fmt"

	"github.com/gardener/gardener/pkg/apis/core"
	apismetal "github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/metal"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/util/validation/field"
)

// ValidateNetworkingCreation validates the IP families of a new shoot against the partition it is placed in.
func ValidateNetworkingCreation(networking *core.Networking, partition *apismetal.Partition, fldPath *field.Path) field.ErrorList {
	allErrs := field.ErrorList{}

	ipFamilies := ipFamiliesOf(networking)
	ipFamiliesPath := fldPath.Child("ipFamilies")

	if len(ipFamilies) == 2 && ipFamilies[0] == core.IPFamilyIPv6 {
		allErrs = append(allErrs, field.Forbidden(ipFamiliesPath, "dual-stack with IPv6 as primary IP family is not supported"))
	}

	allowed := allowedIPFamilies(partition)
	for i, family := range ipFamilies {
		if !allowed[family] {
			allErrs = append(allErrs, field.Forbidden(ipFamiliesPath.Index(i), fmt.Sprintf("IP family %s is not enabled for the shoot's partition", family)))
		}
	}

	// gardener copies the first node prefix reported by the infrastructure into spec.networking.nodes
	// after the first reconciliation, so this is only checked on creation
	if networking != nil && networking.Nodes != nil && !core.IsIPv4SingleStack(ipFamilies) {
		allErrs = append(allErrs, field.Forbidden(fldPath.Child("nodes"), "node network cannot be specified for shoots with IP families other than [IPv4]"))
	}

	return allErrs
}

// ValidateNetworkingUpdate validates that the IP families of a shoot do not change.
func ValidateNetworkingUpdate(oldNetworking, newNetworking *core.Networking, fldPath *field.Path) field.ErrorList {
	allErrs := field.ErrorList{}

	oldFamilies := ipFamiliesOf(oldNetworking)
	newFamilies := ipFamiliesOf(newNetworking)

	if !equality.Semantic.DeepEqual(oldFamilies, newFamilies) {
		allErrs = append(allErrs, field.Forbidden(fldPath.Child("ipFamilies"), "changing the IP families of an existing shoot is not supported"))
	}

	return allErrs
}

func ipFamiliesOf(networking *core.Networking) []core.IPFamily {
	if networking == nil || len(networking.IPFamilies) == 0 {
		return []core.IPFamily{core.IPFamilyIPv4}
	}
	return networking.IPFamilies
}

func allowedIPFamilies(partition *apismetal.Partition) map[core.IPFamily]bool {
	allowed := map[core.IPFamily]bool{}
	if partition == nil || len(partition.IPFamilies) == 0 {
		allowed[core.IPFamilyIPv4] = true
		return allowed
	}
	for _, family := range partition.IPFamilies {
		allowed[core.IPFamily(family)] = true
	}
	return allowed
}
