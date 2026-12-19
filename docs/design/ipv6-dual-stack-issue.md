Title: Support IPv6-only and dual-stack shoot clusters

## Goal

Support shoots with `ipFamilies` `[IPv4, IPv6]` (dual-stack) and `[IPv6]` (IPv6-only), in addition to `[IPv4]`. `[IPv6, IPv4]` and IPv4 → dual-stack migration are out of scope.

Design: `docs/design/ipv6-dual-stack.md`

IPv6 is only enabled for a partition if its `CloudProfileConfig` entry lists the family under `ipFamilies` (default `[IPv4]`), so nothing changes for existing setups.

## Phase 1: Plumbing (no behaviour change for IPv4)

- [x] Design doc `docs/design/ipv6-dual-stack.md`
- [x] `CloudProfileConfig`: `ipFamilies` per partition (default `[IPv4]`), plus validation
- [x] Admission validator: reject
  - [x] `[IPv6, IPv4]`
  - [x] changes to `ipFamilies` on update
  - [x] families not enabled for the partition
  - [x] `spec.networking.nodes` on creation when `ipFamilies` is not `[IPv4]`
- [x] Mutator: set IPv4 pod/service CIDRs and `nodeCIDRMaskSize` only when IPv4 is in `ipFamilies`
- [x] Infrastructure: always write `Infrastructure.status.networking` (`nodes`, `pods`, `services`) and keep `status.nodesCIDR` set to the primary-family prefix
- [x] Infrastructure: add `networkID` to `InfrastructureStatus`. Worker, control plane and deletion use it, falling back to the prefix search
- [x] Charts/values: replace `nodeCIDR` with `nodeCIDRs: []string`
- [x] `shoot-info`: add `node-cidrs`, keep `node-cidr` as the primary-family prefix
- [x] Remove IPv4 hard-codings:
  - [x] `/32` → `/32` or `/128` per address (apiserver IPs, duros endpoints)
  - [x] `split ":"` / `strings.Cut` → `net.SplitHostPort` (duros endpoints, firewall DNS server)
  - [x] add `::/0` next to every `0.0.0.0/0` (network policies, duros-controller)
- [ ] Check on a test cluster whether the `NODE_NETWORK` mutations (`vpn-seed`, `vpn-seed-server`, `vpn-shoot`) are still needed, then remove them
- [ ] Manual test on a real partition: existing and new IPv4 shoots behave as before

## Phase 2: Dual-stack `[IPv4, IPv6]`

- [x] Network allocation: set `Addressfamily` explicitly for single-stack, leave it out for dual-stack, and check that the network has one prefix per family
- [x] Report the IPv6 ULA pod (`fd00:10:240::/48`) and service (`fd00:10:248::/112`) ranges in `Infrastructure.status.networking`. Make the ranges configurable in the controller config
- [x] Mutator: `nodeCIDRMaskSizeIPv6: 64`
- [x] Mutator, Cilium: `ipv6NativeRoutingCIDREnabled` and `enableIpv6Masquerade: true`
- [x] Mutator, Calico: set `ipv6.mode` to the same pool mode as IPv4 and `ipv6.sourceNATEnabled: true`
- [x] Reconcile check: firewall networks and `defaultExternalNetwork` have a prefix in every family of the shoot
- [ ] Manual test on a real partition

## Phase 3: IPv6-only `[IPv6]`

- [x] Mutator: put the IPv6 ULA pod and service ranges in the spec, configurable via `defaulter.podsCIDRIPv6` and `defaulter.servicesCIDRIPv6`
- [x] Skip all IPv4 defaults and values (Cilium IPv4 settings, Calico `ipv4` block, IPv4 CIDRs)
- [x] Validate the `ipv6` controller configuration when reconciling shoots that use IPv6
- [ ] Manual test on a real partition

## Upstream dependencies (not in this repo)

A partition can enable IPv6 in its `ipFamilies` only once these are in place:

- [ ] metal-api: partition parent networks have the required families and child prefix lengths
- [ ] firewall-controller / firewall-controller-manager: IPv6 rules, IPv6 egress SNAT, IPv6 rate limits
- [ ] metal-ccm: LoadBalancer IPs per family from a dual-stack external network
- [ ] metallb: IPv6 BGP peering and address pools
- [ ] duros: storage endpoints reachable over IPv6
- [ ] Shoot kube-apiserver and VPN reachable from IPv6-only nodes (over IPv6 or NAT64/DNS64 on the firewall)

## Later

- [ ] IPv6 and dual-stack scenarios in mini-lab
- [ ] IPv4 → dual-stack migration (`DualStackNodesMigrationReady`)
- [ ] Report `status.networking.egressCIDRs`
