// This file is the Microsoft Azure resource-group selection policy
// ("azure-rg", version 2) for the provider-neutral internal/scope
// engine: which group a selector names, how a resource group is
// qualified by its subscription, and the context closure that adds
// every resource one connection away from a selected resource group.
//
// Step 1 follows every connection of every type, in both directions,
// from the selected resource group's own resources: rules C1, C3, C5,
// C6 and C7 name the relationships they recognize, and C8 catches every
// other connection (peering, BGP, load balancing, public IPs,
// dependencies, data flows, and anything else the snapshot records).
// Step 2 (C9) places every context resource the document attaches to a
// subnet in that subnet, step 3 (C2) adds the virtual network of every
// kept subnet and step 4 (C4) the policy associations of the seeds and
// kept subnets, so no resource is drawn outside the network it sits in.
// Apart from that placement a context resource is never expanded: none
// of its other connections is followed, so the selection stays one hop
// wide. Every rule follows the
// literal connections the document records; nothing is inferred from
// naming or from a native identifier.
package azure

import (
	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/scope"
)

// Scope policy identity.
const (
	ScopePolicyName    = "azure-rg"
	ScopePolicyVersion = 2
)

// regionGroupType is the region grouping the OSIRIS JSON Producer
// records; the resource-group and subscription group types are in
// report_model.go.
const regionGroupType = "container.region"

// ScopeRuleDescriptions describes each rule for the Selection
// presentation, keyed by rule identifier.
var ScopeRuleDescriptions = map[string]string{
	"C1": "network attachment of a selected resource to its subnet",
	"C2": "virtual network containing a kept subnet",
	"C3": "virtual machine and its network interfaces",
	"C4": "policy association (NSG, ASG, route table, NAT gateway) of a selected resource or kept subnet",
	"C5": "managed identity assigned to a selected resource",
	"C6": "private endpoint of a selected resource, or the endpoint's interface and target",
	"C7": "child resource contained by a selected parent",
	"C8": "any other direct connection to or from a selected resource",
	"C9": "subnet a context resource is attached to (for a private endpoint, through the interface it contains), so it is drawn in its network",
}

// ScopePolicy returns the azure-rg v2 policy for a document with
// metadata md and graph g. md supplies the tenant and subscription
// catalog used to qualify a resource group by its subscription name.
func ScopePolicy(g *graph.Graph, md document.Metadata) scope.Policy {
	catalog := decodeCatalog(md)
	return scope.Policy{
		Name:       ScopePolicyName,
		Version:    ScopePolicyVersion,
		GroupType:  resourceGroupType,
		TagPrefix:  "rg",
		Qualifiers: func(groupID string) []string { return rgQualifiers(g, catalog, groupID) },
		Steps:      scopeSteps,
		SupportingGroupTypes: []string{
			resourceGroupType,
			regionGroupType,
		},
	}
}

// rgQualifiers returns the subscription values that may qualify the
// resource group groupID in SUBSCRIPTION/NAME, display value first: the
// parent subscription group's name and identifier, then the catalog
// name and identifier of the subscription its members record. Values
// are deduplicated; an absent one is skipped, never invented.
func rgQualifiers(g *graph.Graph, c azureCatalog, groupID string) []string {
	var parentName, parentID string
	for _, p := range g.ParentOfGroups[groupID] {
		if grp := g.Groups[p]; grp != nil && grp.Type == subscriptionType {
			parentName, parentID = grp.Name, grp.ID
			break
		}
	}
	subID := ""
	for _, m := range g.GroupMembers[groupID] {
		res := g.Resources[m]
		if res == nil {
			continue
		}
		if s := subscriptionOf(res.Provider); s != "" {
			subID = s
			if res.Type == rgResourceType {
				break
			}
		}
	}
	catalogName, _ := c.subscriptionName(subID)
	var out []string
	seen := map[string]bool{}
	for _, v := range []string{parentName, catalogName, subID, parentID} {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// c1Sources are the resource types whose "network" connection to a
// subnet is an attachment (rule C1).
var c1Sources = []string{
	"network.interface",
	"network.endpoint",
	"network.loadbalancer",
	"network.gateway",
	"osiris.azure.bastion",
	"osiris.azure.routeserver",
	"application.service",
	"application.cache",
	"application.database",
	"compute.cluster",
	"osiris.azure.aks.nodepool",
	"osiris.azure.sqlmi",
	"osiris.azure.apim",
	"osiris.azure.containerapp.environment",
}

// c7Parents are the resource types whose "contains" children are kept
// with them (rule C7).
var c7Parents = []string{
	"osiris.azure.sqlserver",
	"osiris.azure.sqlmi",
	"compute.cluster",
	"osiris.azure.appserviceplan",
	"osiris.azure.containerapp.environment",
	"osiris.azure.emailservice",
	"application.service",
}

const (
	subnetType   = "network.subnet"
	vnetType     = "network.vpc"
	nicType      = "network.interface"
	endpointType = "network.endpoint"
	vmType       = "compute.vm"
)

// scopeSteps is the one-hop closure: step 1 looks only at the seeds,
// step 2 at every kept resource that can attach to a subnet, step 3 at
// every kept subnet, step 4 at the seeds and every kept subnet. C4 keys
// on the association's connection type, never on the endpoint type: a
// NAT gateway and an ExpressRoute gateway are both network.gateway, and
// only the association adds one.
var scopeSteps = []scope.Step{
	{
		Seeds: true,
		Rules: []scope.Rule{
			{ID: "C1", Name: "attachment", ConnType: "network", Anchor: scope.Source,
				AnchorTypes: c1Sources, AddTypes: []string{subnetType}},
			{ID: "C3", Name: "compute", ConnType: "contains", Anchor: scope.Source,
				AnchorTypes: []string{vmType}, AddTypes: []string{nicType}},
			{ID: "C3", Name: "compute", ConnType: "contains", Anchor: scope.Target,
				AnchorTypes: []string{nicType}, AddTypes: []string{vmType}},
			{ID: "C5", Name: "identity", ConnType: "osiris.azure.identity.assignment", Anchor: scope.Source,
				AddTypes: []string{"osiris.azure.managedidentity"}},
			{ID: "C6", Name: "private access", ConnType: "network", Anchor: scope.Source,
				AnchorTypes: []string{endpointType}, AddExcludeTypes: []string{subnetType}},
			{ID: "C6", Name: "private access", ConnType: "network", Anchor: scope.Target,
				AnchorExcludeTypes: []string{subnetType}, AddTypes: []string{endpointType}},
			{ID: "C7", Name: "child containment", ConnType: "contains", Anchor: scope.Source,
				AnchorTypes: c7Parents},
			// One hop over every other connection type, both directions,
			// for the connections none of the rules above matched.
			{ID: "C8", Name: "direct connection", Anchor: scope.Source, Fallback: true},
			{ID: "C8", Name: "direct connection", Anchor: scope.Target, Fallback: true},
		},
	},
	{
		// Placement, not reach: a private endpoint reaches its subnet through
		// the network interface it contains (OSIRIS JSON Producer 0.6.0 and
		// later), so a context private endpoint first brings that interface;
		// the next step then brings the interface's subnet.
		KeptTypes:   []string{endpointType},
		ContextOnly: true,
		Rules: []scope.Rule{
			{ID: "C9", Name: "placement", ConnType: "contains", Anchor: scope.Source,
				AnchorTypes: []string{endpointType}, AddTypes: []string{nicType}},
		},
	},
	{
		// Placement, not reach: a context resource the document
		// attaches to a subnet brings that subnet (and, in the next
		// step, its virtual network), so it is never drawn outside the
		// network it sits in. Nothing else of the context resource is
		// followed.
		KeptTypes:   c1Sources,
		ContextOnly: true,
		Rules: []scope.Rule{
			{ID: "C9", Name: "placement", ConnType: "network", Anchor: scope.Source,
				AnchorTypes: c1Sources, AddTypes: []string{subnetType}},
		},
	},
	{
		KeptTypes: []string{subnetType},
		Rules: []scope.Rule{
			{ID: "C2", Name: "network parent", ConnType: "contains", Anchor: scope.Target,
				AnchorTypes: []string{subnetType}, AddTypes: []string{vnetType}},
			// OSIRIS JSON Producers before 0.6.0 recorded subnet -> VNet; the
			// same relationship, as the topology renderer already accepts.
			{ID: "C2", Name: "network parent", ConnType: "contains", Anchor: scope.Source,
				AnchorTypes: []string{subnetType}, AddTypes: []string{vnetType}},
		},
	},
	{
		Seeds:     true,
		KeptTypes: []string{subnetType},
		Rules: []scope.Rule{
			{ID: "C4", Name: "policy association", ConnType: "osiris.azure.nsg.association", Anchor: scope.Source,
				AnchorTypes: []string{subnetType, nicType, "compute.cluster"}},
			{ID: "C4", Name: "policy association", ConnType: "osiris.azure.asg.association", Anchor: scope.Source,
				AnchorTypes: []string{nicType}},
			{ID: "C4", Name: "policy association", ConnType: "osiris.azure.routetable.association", Anchor: scope.Source,
				AnchorTypes: []string{subnetType}},
			{ID: "C4", Name: "policy association", ConnType: "osiris.azure.natgateway.association", Anchor: scope.Source,
				AnchorTypes: []string{subnetType}},
		},
	},
}

// HasResourceGroups reports whether g has at least one group a
// resource-group selector can name.
func HasResourceGroups(g *graph.Graph) bool {
	for _, id := range g.GroupIDs {
		if grp := g.Groups[id]; grp != nil && grp.Type == resourceGroupType {
			return true
		}
	}
	return false
}
