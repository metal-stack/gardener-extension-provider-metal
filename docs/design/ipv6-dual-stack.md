# IPv6 and Dual-Stack Shoot Clusters

Status: accepted, phases 1 to 3 implemented

## Context

Gardener lets shoots choose their IP families through `shoot.spec.networking.ipFamilies`. This extension currently assumes IPv4 everywhere:

- It never reads `ipFamilies`, and admission does not reject IPv6 or dual-stack shoots.
- The mutator injects IPv4 pod and service CIDRs into an IPv6-only shoot.
- `ensureNodeNetwork` keeps only `Prefixes[0]` of the allocated node network.
- The node network is handled as one CIDR string throughout: private network lookup, worker network cache, VPN `NODE_NETWORK`, chart value `nodeCIDR`, `shoot-info`.
- `Infrastructure.status.networking` is never written. Only the legacy `status.nodesCIDR` is set.
- Several places hard-code IPv4:
  - `/32` host masks
  - `strings.Split(…, ":")` to strip ports
  - `0.0.0.0/0` without `::/0`
  - Calico and Cilium defaults that are IPv4-only

metal-go v0.45.0 already supports dual-stack networks:

- `V1NetworkAllocateRequest` has `Addressfamily` and a per-family prefix `Length`.
- Networks have multiple `Prefixes`.
- If `Addressfamily` is omitted, the child network gets all families of its parent.

The Gardener version used here (v1.147) provides `Infrastructure.status.networking`, allows dual-stack shoot creation, and has `nodeCIDRMaskSizeIPv6` in the KCM config.

For comparison, [gardener-extension-provider-gcp](https://github.com/gardener/gardener-extension-provider-gcp) supports `[IPv4]` and `[IPv4, IPv6]`:

- It reads the family from `ipFamilies`.
- It reports provider-assigned IPv6 ranges through `Infrastructure.status.networking`.
- It rejects IPv6-only shoots.

## Decisions

### Scope

| `ipFamilies` | Supported |
|---|---|
| `[IPv4]` | yes, unchanged |
| `[IPv4, IPv6]` | yes |
| `[IPv6]` | yes |
| `[IPv6, IPv4]` | no, rejected by admission |

- `shoot.spec.networking.ipFamilies` is the only source of truth. No provider config field selects the family.
- Only new shoots are supported. Changing `ipFamilies` on an existing shoot is rejected. IPv4 → dual-stack migration (Gardener's `DualStackNodesMigrationReady` constraint) is future work.
- Both Calico and Cilium are supported.
- Only this extension is in scope. Upstream components must support IPv6 before a partition opts in (see [Upstream dependencies](#upstream-dependencies)).

### Opt-in per partition

A new field in `CloudProfileConfig` lists the families each partition supports:

```yaml
metalControlPlanes:
  prod:
    partitions:
      fra-equ01:
        ipFamilies: [IPv4, IPv6]   # defaults to [IPv4]
```

Admission accepts a shoot only if every family in its `ipFamilies` is listed for its partition. Existing setups are not affected.

### Admission

The validator rejects a shoot when:

- `ipFamilies` is `[IPv6, IPv4]`;
- `ipFamilies` changes on update;
- a family is not enabled for the partition;
- `spec.networking.nodes` is set on creation and `ipFamilies` is not `[IPv4]`. This is only checked on creation: after the first reconciliation, Gardener itself copies the first prefix of `Infrastructure.status.networking.nodes` into `spec.networking.nodes`.

The mutator works per family:

- **IPv4 present:** default pod and service CIDRs (`10.240.0.0/13`, `10.248.0.0/18`) and `nodeCIDRMaskSize`, as today.
- **IPv6-only:** set pods to `fd00:10:240::/48` and services to `fd00:10:248::/112` in the spec.
- **IPv6 present:** `nodeCIDRMaskSizeIPv6: 64`, giving each node a `/64` and room for 65,536 nodes.
- **Cilium, IPv6 present:**
  - `ipv6NativeRoutingCIDREnabled` gets the same configured value as the IPv4 setting.
  - `enableIpv6Masquerade` is set to `true`.
  - For IPv6-only, the IPv4-specific settings are not set.
- **Calico, IPv6 present:**
  - `ipv6.mode` gets the same configured pool mode as IPv4.
  - `ipv6.sourceNATEnabled` is set to `true`. Calico disables IPv6 masquerading by default, but the ULA pod ranges must be masqueraded on the node.
  - For IPv6-only, the `ipv4` block is not set.

The IPv6 default ranges and the IPv6 node mask size are configurable in the controller config.

### Pod and service ranges for IPv6

Pods and services use unique local addresses (ULA). Pod traffic is masqueraded on the node, as for IPv4 today, so the firewall only sees node addresses. No extra allocation in metal-api is needed.

- **IPv6-only:** the ranges are in the shoot spec, set by the mutator.
- **Dual-stack:** the spec holds the IPv4 ranges. The infrastructure actuator reports the IPv6 ranges in `Infrastructure.status.networking`, and Gardener copies them into `shoot.status.networking`. Once reported, the IPv6 ranges are taken from the existing status on every reconcile, so changing the controller config only affects new shoots.

The IPv6 ranges of dual-stack shoots are set in the controller config (`ipv6.podsCIDR`, `ipv6.servicesCIDR`) of the infrastructure controller, which rejects invalid values. The ranges of IPv6-only shoots are set by the admission mutator through `DEFAULTER_PODSCIDRIPV6` and `DEFAULTER_SERVICESCIDRIPV6` (`defaulter.podsCIDRIPv6` and `defaulter.servicesCIDRIPv6` in the admission chart), like the existing IPv4 defaults. Both default to the same ranges.

Routable IPv6 pod and service ranges allocated from metal-api could be added later as an opt-in.

### Infrastructure

- **Network allocation:**
  - `[IPv4]` → `Addressfamily=IPv4`.
  - `[IPv6]` → `Addressfamily=IPv6`.
  - Dual-stack → leave `Addressfamily` unset, then check that the network has exactly one prefix per family. If not, fail with a clear error.
- **Status:**
  - Always write `Infrastructure.status.networking`, IPv4 shoots included.
  - `nodes` lists every node-network prefix.
  - `pods` and `services` list the spec ranges plus the IPv6 ULA ranges for dual-stack.
  - `status.nodesCIDR` stays, set to the primary-family prefix.
- **Network ID:** add `networkID` to the `InfrastructureStatus` provider status. The worker, control plane and deletion code use it instead of searching metal-api by prefix. For shoots that do not have it yet, they fall back to the prefix search.
- **Reconcile checks:** every family of the shoot must have a prefix in at least one firewall network (`InfrastructureConfig.firewall.networks`) and in the CCM `defaultExternalNetwork`. Otherwise reconcile fails with a clear error. These checks run in the controllers, which already have a metal-api client. Admission does not get one.
- `status.networking.egressCIDRs` is not written. That is a separate improvement.

### Control plane, charts and webhooks

- The chart value `nodeCIDR` becomes `nodeCIDRs: []string`. Templates loop over it, for example the metallb BGP NetworkPolicy.
- `shoot-info` keeps `node-cidr`, set to the primary-family prefix, and adds `node-cidrs` with all prefixes separated by commas.
- `defaultExternalNetwork` stays a single network ID. For dual-stack it must be a dual-stack network. metal-ccm picks the family for each LoadBalancer service.
- The IPv4 hard-codings are replaced with code that works for both families:
  - a `/32` or `/128` host mask, chosen per address (apiserver IPs from `DNSRecord` values, duros endpoints);
  - `net.SplitHostPort` instead of splitting on `":"` (duros endpoints, firewall DNS server);
  - `::/0` next to every `0.0.0.0/0` (network policies, duros-controller).
- The `NODE_NETWORK` mutations are removed once a test cluster confirms they are no longer needed. Gardener now sets `SHOOT_NODE_NETWORKS` from `Infrastructure.status.networking.nodes`. There are three of them:
  - the `vpn-seed` container of kube-apiserver (`pkg/webhook/controlplane/ensurer.go`);
  - the `vpn-seed-server` container (`pkg/webhook/controlplane/ensurer.go`);
  - the `vpn-shoot` container, which reads `node-cidr` from the `shoot-info-node-cidr` ConfigMap (`pkg/webhook/shoot/mutator.go`).

  Until then they keep setting the primary-family node prefix, which is correct for every family.

## Phases

1. **Plumbing.** No behaviour change for IPv4 shoots.
   - The `ipFamilies` partition field in `CloudProfileConfig` and the admission rejections listed above.
   - Writing `status.networking` and `networkID`.
   - `nodeCIDRs` and the `node-cidrs` key.
   - The fixes for the IPv4 hard-codings.
   - Removing `NODE_NETWORK`.
   - This document.
2. **Dual-stack (`[IPv4, IPv6]`).**
   - Network allocation per family.
   - IPv6 ULA ranges in status.
   - CNI and `nodeCIDRMaskSizeIPv6` defaults.
   - The reconcile checks for firewall and external networks.
3. **IPv6-only (`[IPv6]`).**
   - Mutator defaults in the spec.
   - Skipping every IPv4 default and value.

## Testing

- Unit tests for admission, network allocation, status and chart values.
- Manual checks on a real partition for each phase.
- IPv6 and dual-stack mini-lab scenarios are planned for later.

## Upstream dependencies

These are outside this repository. A partition should only enable IPv6 in its `ipFamilies` once they are in place:

- **metal-api:** the partition's parent networks have the required families, with suitable child prefix lengths.
- **firewall-controller / firewall-controller-manager:** IPv6 rules, SNAT for IPv6 egress, IPv6 rate limits.
- **metal-ccm:** LoadBalancer IPs per family from a dual-stack external network.
- **metallb:** IPv6 BGP peering and IPv6 address pools.
- **duros:** storage endpoints reachable over IPv6.
- **Seed and shoot apiserver:** IPv6-only nodes can only reach the shoot's kube-apiserver and the VPN if they are reachable over IPv6, or through NAT64 and DNS64 on the firewall.

## Out of scope

- IPv4 → dual-stack migration and the reverse.
- `[IPv6, IPv4]` (IPv6 as primary family).
- Routable IPv6 pod and service ranges.
- `status.networking.egressCIDRs`.
