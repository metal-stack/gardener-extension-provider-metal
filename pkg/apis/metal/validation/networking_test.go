package validation_test

import (
	"github.com/gardener/gardener/pkg/apis/core"
	gardencorev1beta1 "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	apismetal "github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/metal"

	. "github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/metal/validation"
	"k8s.io/apimachinery/pkg/util/validation/field"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gstruct"
)

var _ = Describe("Networking validation", func() {
	var (
		path      = field.NewPath("spec", "networking")
		ipv4      = core.IPFamilyIPv4
		ipv6      = core.IPFamilyIPv6
		dualStack = &apismetal.Partition{IPFamilies: []gardencorev1beta1.IPFamily{gardencorev1beta1.IPFamilyIPv4, gardencorev1beta1.IPFamilyIPv6}}
	)

	Describe("#ValidateNetworkingCreation", func() {
		It("should allow IPv4 on a partition without ip families", func() {
			networking := &core.Networking{IPFamilies: []core.IPFamily{ipv4}, Nodes: new("10.0.0.0/22")}
			Expect(ValidateNetworkingCreation(networking, &apismetal.Partition{}, path)).To(BeEmpty())
		})

		It("should allow shoots without networking on a partition without ip families", func() {
			Expect(ValidateNetworkingCreation(nil, &apismetal.Partition{}, path)).To(BeEmpty())
		})

		It("should forbid IPv6 on a partition without ip families", func() {
			networking := &core.Networking{IPFamilies: []core.IPFamily{ipv6}}
			Expect(ValidateNetworkingCreation(networking, &apismetal.Partition{}, path)).To(ConsistOf(
				PointTo(MatchFields(IgnoreExtras, Fields{
					"Type":  Equal(field.ErrorTypeForbidden),
					"Field": Equal("spec.networking.ipFamilies[0]"),
				})),
			))
		})

		It("should forbid dual-stack on an IPv4-only partition", func() {
			networking := &core.Networking{IPFamilies: []core.IPFamily{ipv4, ipv6}}
			partition := &apismetal.Partition{IPFamilies: []gardencorev1beta1.IPFamily{gardencorev1beta1.IPFamilyIPv4}}
			Expect(ValidateNetworkingCreation(networking, partition, path)).To(ConsistOf(
				PointTo(MatchFields(IgnoreExtras, Fields{
					"Type":  Equal(field.ErrorTypeForbidden),
					"Field": Equal("spec.networking.ipFamilies[1]"),
				})),
			))
		})

		It("should allow dual-stack and IPv6 on a dual-stack partition", func() {
			Expect(ValidateNetworkingCreation(&core.Networking{IPFamilies: []core.IPFamily{ipv4, ipv6}}, dualStack, path)).To(BeEmpty())
			Expect(ValidateNetworkingCreation(&core.Networking{IPFamilies: []core.IPFamily{ipv6}}, dualStack, path)).To(BeEmpty())
		})

		It("should forbid IPv6 as primary family in dual-stack", func() {
			networking := &core.Networking{IPFamilies: []core.IPFamily{ipv6, ipv4}}
			Expect(ValidateNetworkingCreation(networking, dualStack, path)).To(ConsistOf(
				PointTo(MatchFields(IgnoreExtras, Fields{
					"Type":  Equal(field.ErrorTypeForbidden),
					"Field": Equal("spec.networking.ipFamilies"),
				})),
			))
		})

		It("should forbid a node network for non-IPv4 shoots", func() {
			networking := &core.Networking{IPFamilies: []core.IPFamily{ipv4, ipv6}, Nodes: new("10.0.0.0/22")}
			Expect(ValidateNetworkingCreation(networking, dualStack, path)).To(ConsistOf(
				PointTo(MatchFields(IgnoreExtras, Fields{
					"Type":  Equal(field.ErrorTypeForbidden),
					"Field": Equal("spec.networking.nodes"),
				})),
			))
		})
	})

	Describe("#ValidateNetworkingUpdate", func() {
		It("should allow unchanged ip families", func() {
			old := &core.Networking{IPFamilies: []core.IPFamily{ipv4, ipv6}}
			updated := &core.Networking{IPFamilies: []core.IPFamily{ipv4, ipv6}, Nodes: new("10.0.0.0/22")}
			Expect(ValidateNetworkingUpdate(old, updated, path)).To(BeEmpty())
		})

		It("should treat empty ip families as IPv4", func() {
			Expect(ValidateNetworkingUpdate(nil, &core.Networking{IPFamilies: []core.IPFamily{ipv4}}, path)).To(BeEmpty())
		})

		It("should forbid changing the ip families", func() {
			old := &core.Networking{IPFamilies: []core.IPFamily{ipv4}}
			updated := &core.Networking{IPFamilies: []core.IPFamily{ipv4, ipv6}}
			Expect(ValidateNetworkingUpdate(old, updated, path)).To(ConsistOf(
				PointTo(MatchFields(IgnoreExtras, Fields{
					"Type":  Equal(field.ErrorTypeForbidden),
					"Field": Equal("spec.networking.ipFamilies"),
				})),
			))
		})
	})
})
