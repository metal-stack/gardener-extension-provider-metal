package helper_test

import (
	"github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/config"
	. "github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/config/helper"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("IPv6 configuration", func() {
	It("should use the defaults", func() {
		Expect(IPv6PodsCIDR(config.ControllerConfiguration{})).To(Equal("fd00:10:240::/48"))
		Expect(IPv6ServicesCIDR(config.ControllerConfiguration{})).To(Equal("fd00:10:248::/112"))
		Expect(ValidateIPv6Configuration(config.ControllerConfiguration{})).To(Succeed())
	})

	It("should use configured networks", func() {
		c := config.ControllerConfiguration{IPv6: &config.IPv6Configuration{PodsCIDR: new("fd00:1::/48"), ServicesCIDR: new("fd00:2::/112")}}
		Expect(IPv6PodsCIDR(c)).To(Equal("fd00:1::/48"))
		Expect(IPv6ServicesCIDR(c)).To(Equal("fd00:2::/112"))
		Expect(ValidateIPv6Configuration(c)).To(Succeed())
	})

	It("should reject invalid and IPv4 networks", func() {
		Expect(ValidateIPv6Configuration(config.ControllerConfiguration{IPv6: &config.IPv6Configuration{PodsCIDR: new("invalid")}})).NotTo(Succeed())
		Expect(ValidateIPv6Configuration(config.ControllerConfiguration{IPv6: &config.IPv6Configuration{ServicesCIDR: new("10.0.0.0/16")}})).NotTo(Succeed())
	})
})
