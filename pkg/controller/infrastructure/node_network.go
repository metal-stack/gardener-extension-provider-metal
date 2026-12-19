package infrastructure

import (
	"context"
	"fmt"
	"slices"

	"github.com/metal-stack/metal-lib/pkg/tag"

	metalapi "github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/metal"
	"github.com/metal-stack/gardener-extension-provider-metal/pkg/apis/metal/helper"
	metalclient "github.com/metal-stack/gardener-extension-provider-metal/pkg/metal/client"
	"github.com/metal-stack/metal-go/api/client/network"
	"github.com/metal-stack/metal-go/api/models"
)

// nodeNetwork is the private network of a shoot's nodes.
type nodeNetwork struct {
	// id is the network ID in metal-api. It is empty if the network could not be found,
	// which can only happen for node networks given in the shoot spec.
	id string
	// prefixes are the prefixes of the network that belong to the shoot's IP families, primary family first.
	prefixes []string
}

// ensureNodeNetwork finds the shoot's node network in metal-api or allocates it.
func ensureNodeNetwork(ctx context.Context, r *networkReconciler, status *metalapi.InfrastructureStatus) (*nodeNetwork, error) {
	resp, err := findOrAllocateNodeNetwork(ctx, r, status)
	if err != nil {
		return nil, err
	}

	if resp.id == "" {
		return resp, nil
	}

	ipFamilies := helper.ShootIPFamilies(r.cluster)
	prefixes := helper.FilterPrefixesByIPFamilies(resp.prefixes, ipFamilies)
	if len(prefixes) == 0 {
		return nil, fmt.Errorf("node network %s has no prefix for the shoot's ip families %v: %v", resp.id, ipFamilies, resp.prefixes)
	}

	// the node network in the shoot spec must stay the primary prefix
	if r.cluster.Shoot.Spec.Networking != nil && r.cluster.Shoot.Spec.Networking.Nodes != nil {
		specNodes := *r.cluster.Shoot.Spec.Networking.Nodes
		if i := slices.Index(prefixes, specNodes); i > 0 {
			prefixes = append([]string{specNodes}, slices.Delete(prefixes, i, i+1)...)
		}
	}

	return &nodeNetwork{id: resp.id, prefixes: prefixes}, nil
}

func findOrAllocateNodeNetwork(ctx context.Context, r *networkReconciler, status *metalapi.InfrastructureStatus) (*nodeNetwork, error) {
	if status != nil && status.NetworkID != nil {
		resp, err := r.mclient.Network().FindNetwork(network.NewFindNetworkParams().WithID(*status.NetworkID).WithContext(ctx), nil)
		if err != nil {
			return nil, fmt.Errorf("unable to find node network %s: %w", *status.NetworkID, err)
		}
		return fromResponse(resp.Payload), nil
	}

	if r.cluster.Shoot.Spec.Networking != nil && r.cluster.Shoot.Spec.Networking.Nodes != nil {
		nodeCIDR := *r.cluster.Shoot.Spec.Networking.Nodes

		privateNetwork, err := metalclient.GetPrivateNetworkFromNodeNetwork(ctx, r.mclient, r.infrastructureConfig.ProjectID, nodeCIDR)
		if err != nil {
			// the node network may have been given by the user and not exist (yet), keep the previous behavior of using it as is
			r.logger.Info("unable to find node network from shoot spec in metal-api, using it without network id", "nodeCIDR", nodeCIDR, "error", err.Error())
			return &nodeNetwork{prefixes: []string{nodeCIDR}}, nil
		}

		return fromResponse(privateNetwork), nil
	}

	if r.infrastructure.Status.NodesCIDR != nil {
		nodeCIDR := *r.infrastructure.Status.NodesCIDR

		resp, err := r.mclient.Network().FindNetworks(network.NewFindNetworksParams().WithBody(&models.V1NetworkFindRequest{
			Projectid:   r.infrastructureConfig.ProjectID,
			Partitionid: r.infrastructureConfig.PartitionID,
			Labels:      map[string]string{tag.ClusterID: r.clusterID},
		}).WithContext(ctx), nil)
		if err != nil {
			return nil, err
		}

		for _, n := range resp.Payload {
			if slices.Contains(n.Prefixes, nodeCIDR) {
				return fromResponse(n), nil
			}
		}

		return nil, fmt.Errorf("node network disappeared from cloud provider: %s", nodeCIDR)
	}

	resp, err := r.mclient.Network().AllocateNetwork(network.NewAllocateNetworkParams().WithBody(&models.V1NetworkAllocateRequest{
		Projectid:   r.infrastructureConfig.ProjectID,
		Partitionid: r.infrastructureConfig.PartitionID,
		Name:        r.cluster.Shoot.GetName(),
		Description: r.clusterID,
		Labels:      map[string]string{tag.ClusterID: r.clusterID},
	}).WithContext(ctx), nil)
	if err != nil {
		return nil, err
	}

	return fromResponse(resp.Payload), nil
}

func fromResponse(n *models.V1NetworkResponse) *nodeNetwork {
	var id string
	if n.ID != nil {
		id = *n.ID
	}
	return &nodeNetwork{id: id, prefixes: n.Prefixes}
}
