Title: Support IPv6-only and dual-stack shoot clusters

## Goal

Support shoots with `ipFamilies` `[IPv4, IPv6]` (dual-stack) and `[IPv6]` (IPv6-only), in addition to `[IPv4]`. `[IPv6, IPv4]` and IPv4 → dual-stack migration are out of scope.

Design: `docs/design/ipv6-dual-stack.md`

IPv6 is only enabled for a partition if its `CloudProfileConfig` entry lists the family under `ipFamilies` (default `[IPv4]`), so nothing changes for existing setups.

## Phase 1: Plumbing (no behaviour change for IPv4)

- [ ] Design doc `docs/design/ipv6-dual-stack.md`
- [ ] `CloudProfileConfig`: `ipFamilies` per partition (default `[IPv4]`), plus validation
- [ ] Admission validator: reject
  - [ ] `[IPv6, IPv4]`
  - [ ] changes to `ipFamilies` on update
  - [ ] families not enabled for the partition
  - [ ] `spec.networking.nodes` when `ipFamilies` is not `[IPv4]`
- [ ] Mutator: set IPv4 pod/service CIDRs and `nodeCIDRMaskSize` only when IPv4 is in `ipFamilies`
- [ ] Infrastructure: always write `Infrastructure.status.networking` (`nodes`, `pods`, `services`) and keep `status.nodesCIDR` set to the primary-family prefix
- [ ] Infrastructure: add `networkID` to `InfrastructureStatus`. Worker, control plane and deletion use it, falling back to the prefix search
- [ ] Charts/values: replace `nodeCIDR` with `nodeCIDRs: []string`
- [ ] `shoot-info`: add `node-cidrs`, keep `node-cidr` as the primary-family prefix
- [ ] Remove IPv4 hard-codings:
  - [ ] `/32` → `/32` or `/128` per address (apiserver IPs, duros endpoints)
  - [ ] `split ":"` / `strings.Cut` → `net.SplitHostPort` (duros endpoints, firewall DNS server)
  - [ ] add `::/0` next to every `0.0.0.0/0` (network policies, duros-controller)
- [ ] Check on a test cluster that the `vpn-seed` container and its `NODE_NETWORK` variable are gone, then remove the webhook mutation

## Phase 2: Dual-stack `[IPv4, IPv6]`

- [ ] Network allocation: set `Addressfamily` explicitly for single-stack, leave it out for dual-stack, and check that the network has one prefix per family
- [ ] Report the IPv6 ULA pod (`fd00:10:240::/48`) and service (`fd00:10:248::/112`) ranges in `Infrastructure.status.networking`. Make the ranges configurable in the controller config
- [ ] Mutator: `nodeCIDRMaskSizeIPv6: 64`
- [ ] Mutator, Cilium: `ipv6NativeRoutingCIDREnabled` and `enableIpv6Masquerade: true`
- [ ] Mutator, Calico: set `ipv6.mode` to the same pool mode as IPv4
- [ ] Reconcile check: firewall networks and `defaultExternalNetwork` have a prefix in every family of the shoot
- [ ] Manual test on a real partition

## Phase 3: IPv6-only `[IPv6]`

- [ ] Mutator: put the IPv6 ULA pod and service ranges in the spec
- [ ] Skip all IPv4 defaults and values (Cilium IPv4 settings, Calico `ipv4` block, IPv4 CIDRs)
- [ ] Manual test on a real partition

## Upstream dependencies (not in this repo)

A partition can enable IPv6 in its `ipFamilies` only once these are in place:

- [ ] metal-api: partition parent networks have the required families and child prefix lengths
- [ ] firewall-controller / firewall-controller-manager: IPv6 rules, IPv6 egress SNAT, IPv6 rate limits
- [ ] metal-ccm: LoadBalancer IPs per family from a dual-stack external network
- [ ] metallb: IPv6 BGP peering and address pools
- [ ] duros: storage endpoints reachable over IPv6

## Later

- [ ] IPv6 and dual-stack scenarios in mini-lab
- [ ] IPv4 → dual-stack migration (`DualStackNodesMigrationReady`)
- [ ] Report `status.networking.egressCIDRs`
