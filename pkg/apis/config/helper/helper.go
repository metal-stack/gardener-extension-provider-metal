package helper

import (
	"fmt"
	"net/netip"

	"github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/config"
)

// FindImage takes a list of machine images, and the desired image name and version. It tries
// to find the image with the given name and version. If it cannot be found then an error
// is returned.
func FindImage(machineImages []config.MachineImage, imageName, version string) (string, error) {
	for _, machineImage := range machineImages {
		if machineImage.Name == imageName && machineImage.Version == version {
			return machineImage.Image, nil
		}
	}

	return "", fmt.Errorf("could not find an image for name %q in version %q", imageName, version)
}

const (
	// DefaultIPv6PodsCIDR is the IPv6 pod network of shoots if none is configured.
	DefaultIPv6PodsCIDR = "fd00:10:240::/48"
	// DefaultIPv6ServicesCIDR is the IPv6 service network of shoots if none is configured.
	DefaultIPv6ServicesCIDR = "fd00:10:248::/112"
)

// IPv6PodsCIDR returns the configured IPv6 pod network of shoots or the default.
func IPv6PodsCIDR(c config.ControllerConfiguration) string {
	if c.IPv6 != nil && c.IPv6.PodsCIDR != nil {
		return *c.IPv6.PodsCIDR
	}
	return DefaultIPv6PodsCIDR
}

// IPv6ServicesCIDR returns the configured IPv6 service network of shoots or the default.
func IPv6ServicesCIDR(c config.ControllerConfiguration) string {
	if c.IPv6 != nil && c.IPv6.ServicesCIDR != nil {
		return *c.IPv6.ServicesCIDR
	}
	return DefaultIPv6ServicesCIDR
}

// ValidateIPv6Configuration checks that the configured IPv6 networks of shoots are valid IPv6 prefixes.
func ValidateIPv6Configuration(c config.ControllerConfiguration) error {
	for name, cidr := range map[string]string{"podsCIDR": IPv6PodsCIDR(c), "servicesCIDR": IPv6ServicesCIDR(c)} {
		prefix, err := netip.ParsePrefix(cidr)
		if err != nil {
			return fmt.Errorf("invalid ipv6.%s %q in controller configuration: %w", name, cidr, err)
		}
		if !prefix.Addr().Is6() || prefix.Addr().Is4In6() {
			return fmt.Errorf("ipv6.%s %q in controller configuration is not an IPv6 prefix", name, cidr)
		}
	}
	return nil
}
