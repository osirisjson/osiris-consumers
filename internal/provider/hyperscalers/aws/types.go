// This file maps the OSIRIS JSON resource types the OSIRIS JSON
// Producer for Amazon AWS emits to a report label and a draw.io AWS
// stencil. Stencils are referenced by name from draw.io's own bundled
// "aws4" library, never copied into this repository; names, sizes and
// category colors follow that library's own palette. A type not listed
// here is drawn as a plain box and reported under "Other resources",
// never dropped.
package aws

import (
	"encoding/json"

	"go.osirisjson.org/consumers/internal/document"
)

// draw.io aws4 palette colors by AWS service category.
const (
	colorCompute    = "#ED7100"
	colorNetwork    = "#8C4FFF"
	colorStorage    = "#7AA116"
	colorDatabase   = "#C925D1"
	colorSecurity   = "#DD344C"
	colorAppInt     = "#E7157B"
	colorAnalytics  = "#8C4FFF"
	colorManagement = "#E7157B"
)

// stencil is one aws4 shape. A service stencil is drawn inside the
// library's resourceIcon frame; any other is its own shape. w and h are
// the drawn size, in the shape's own aspect ratio; zero means square.
type stencil struct {
	name    string
	color   string
	service bool
	w, h    int
}

func svc(name, color string) stencil { return stencil{name: name, color: color, service: true} }
func shp(name, color string) stencil { return stencil{name: name, color: color} }
func sized(name, color string, w, h int) stencil {
	return stencil{name: name, color: color, w: w, h: h}
}

// column is one property the report shows for a type. unverified is the
// name under which the OSIRIS JSON Producer lists this setting in
// "unverified_settings" when it could not read it.
type column struct{ header, key, unverified string }

// typeInfo is what this package knows about one resource type.
type typeInfo struct {
	typ, label string
	icon       stencil // zero name: no confirmed stencil, plain box.
	columns    []column
}

// typeTable lists every known type in report order.
var typeTable = []typeInfo{
	{"network.vpc", "VPCs", svc("vpc", colorNetwork), []column{
		{"CIDR", "cidr_block", ""}, {"Default", "is_default", ""}, {"DNS support", "enable_dns_support", ""},
		{"DNS hostnames", "enable_dns_hostnames", ""}, {"Owner", "owner_id", ""}}},
	{"network.subnet", "Subnets", stencil{}, []column{
		{"CIDR", "cidr_block", ""}, {"VPC", "vpc_id", ""}, {"Available IPs", "available_ips", ""}}},
	{"osiris.aws.routetable", "Route tables", sized("route_table", colorNetwork, 48, 47), []column{
		{"VPC", "vpc_id", ""}, {"Main", "is_main", ""}, {"Routes", "route_count", ""}, {"Explicit subnets", "associated_subnets", ""}}},
	{"network.interface", "Network interfaces", shp("elastic_network_interface", colorNetwork), []column{
		{"Interface type", "interface_type", ""}, {"Private IP", "private_ip", ""}, {"Subnet", "subnet_id", ""}, {"VPC", "vpc_id", ""}}},
	{"network.security.group", "Security groups", stencil{}, nil},
	{"osiris.aws.nacl", "Network ACLs", shp("network_access_control_list", colorNetwork), nil},
	{"osiris.aws.gateway.internet", "Internet gateways", shp("internet_gateway", colorNetwork), nil},
	{"osiris.aws.gateway.egressonly", "Egress-only gateways", stencil{}, nil},
	{"osiris.aws.gateway.nat", "NAT gateways", shp("nat_gateway", colorNetwork), nil},
	{"osiris.aws.elasticip", "Elastic IPs", sized("elastic_ip_address", colorCompute, 48, 20), nil},
	{"osiris.aws.transitgateway", "Transit gateways", svc("transit_gateway", colorNetwork), []column{
		{"Amazon ASN", "amazon_side_asn", ""}, {"DNS support", "dns_support", ""}, {"Owner", "owner_id", ""}, {"Owner account", "owner_account_id", ""}}},
	{"osiris.aws.transitgateway.attachment", "Transit gateway attachments", shp("transit_gateway_attachment", colorNetwork), []column{
		{"Transit gateway", "transit_gateway_id", ""}, {"Resource type", "resource_type", ""},
		{"Resource", "resource_id", ""}, {"Resource owner", "resource_owner_id", ""}}},
	{"osiris.aws.transitgateway.routetable", "Transit gateway route tables", stencil{}, nil},
	{"osiris.aws.vpc.peering", "VPC peerings", shp("peering", colorNetwork), nil},
	{"osiris.aws.vpc.endpoint", "VPC endpoints", shp("endpoints", colorNetwork), nil},
	{"osiris.aws.vpc.endpointservice", "VPC endpoint services", svc("vpc_privatelink", colorNetwork), nil},
	{"osiris.aws.gateway.vpn", "VPN gateways", shp("vpn_gateway", colorNetwork), nil},
	{"osiris.aws.gateway.customer", "Customer gateways", shp("customer_gateway", colorNetwork), nil},
	{"osiris.aws.vpn.connection", "VPN connections", sized("vpn_connection", colorNetwork, 43, 48), nil},
	{"osiris.aws.directconnect", "Direct Connect connections", svc("direct_connect", colorNetwork), nil},
	{"osiris.aws.directconnect.gateway", "Direct Connect gateways", svc("direct_connect", colorNetwork), nil},
	{"osiris.aws.directconnect.vif", "Direct Connect interfaces", svc("direct_connect", colorNetwork), nil},
	{"osiris.aws.directconnect.lag", "Direct Connect LAGs", svc("direct_connect", colorNetwork), nil},
	{"network.loadbalancer", "Load balancers", svc("elastic_load_balancing", colorNetwork), nil},
	{"osiris.aws.elbv2.listener", "Load balancer listeners", stencil{}, nil},
	{"osiris.aws.targetgroup", "Target groups", stencil{}, nil},
	{"network.firewall", "Network firewalls", svc("network_firewall", colorSecurity), nil},
	{"osiris.aws.route53.zone", "Route 53 hosted zones", sized("hosted_zone", colorNetwork, 48, 47), nil},
	{"osiris.aws.resolver.endpoint", "Resolver endpoints", shp("route_53_resolver", colorNetwork), nil},
	{"osiris.aws.resolver.rule", "Resolver rules", shp("route_53_resolver", colorNetwork), nil},
	{"osiris.aws.globalaccelerator", "Global accelerators", svc("global_accelerator", colorNetwork), nil},
	{"osiris.aws.cloudfront.distribution", "CloudFront distributions", svc("cloudfront", colorNetwork), nil},
	{"osiris.aws.apigateway.restapi", "API Gateway REST APIs", svc("api_gateway", colorNetwork), nil},
	{"osiris.aws.apigatewayv2.api", "API Gateway v2 APIs", svc("api_gateway", colorNetwork), nil},
	{"osiris.aws.dhcpoptions", "DHCP option sets", stencil{}, nil},
	{"osiris.aws.prefixlist", "Prefix lists", stencil{}, nil},
	{"osiris.aws.flowlog", "Flow logs", shp("flow_logs", colorNetwork), nil},
	{"osiris.aws.availabilityzone", "Availability zones", stencil{}, nil},
	{"compute.vm", "EC2 instances", sized("instance2", colorCompute, 48, 48), []column{
		{"Instance type", "instance_type", ""}, {"Private IP", "private_ip", ""}, {"Image", "image_id", ""},
		{"IMDSv2", "imds_v2_enforcement", ""}, {"Metadata endpoint", "metadata_http_endpoint", ""},
		{"Subnet", "subnet_id", ""}, {"VPC", "vpc_id", ""}}},
	{"osiris.aws.asg", "Auto Scaling groups", svc("auto_scaling2", colorCompute), nil},
	{"osiris.aws.eks.cluster", "EKS clusters", svc("eks", colorCompute), nil},
	{"osiris.aws.eks.nodegroup", "EKS node groups", svc("eks", colorCompute), nil},
	{"osiris.aws.ecs.cluster", "ECS clusters", svc("ecs", colorCompute), nil},
	{"application.service", "ECS services", svc("ecs", colorCompute), nil},
	{"compute.function.serverless", "Lambda functions", svc("lambda", colorCompute), nil},
	{"storage.bucket", "S3 buckets", sized("bucket", colorStorage, 46, 48), []column{
		{"Versioning", "versioning", "versioning"}, {"Encryption", "encryption_algorithm", "encryption"},
		{"Block public access", "block_public_access", "block_public_access"}, {"Unverified settings", "unverified_settings", ""}}},
	{"storage.volume", "EBS volumes", sized("volume", colorStorage, 38, 48), nil},
	{"storage.filesystem", "EFS file systems", svc("elastic_file_system", colorStorage), nil},
	{"osiris.aws.fsx.filesystem", "FSx file systems", svc("fsx", colorStorage), nil},
	{"osiris.aws.backup.vault", "Backup vaults", shp("backup_vault", colorStorage), nil},
	{"application.database", "Databases", svc("rds", colorDatabase), nil},
	{"application.cache", "ElastiCache groups", svc("elasticache", colorDatabase), nil},
	{"osiris.aws.docdb.cluster", "DocumentDB clusters", svc("documentdb_with_mongodb_compatibility", colorDatabase), nil},
	{"osiris.aws.neptune.cluster", "Neptune clusters", svc("neptune", colorDatabase), nil},
	{"osiris.aws.memorydb.cluster", "MemoryDB clusters", svc("memorydb_for_redis", colorDatabase), nil},
	{"osiris.aws.redshift.cluster", "Redshift clusters", svc("redshift", colorAnalytics), nil},
	{"osiris.aws.opensearch.domain", "OpenSearch domains", svc("elasticsearch_service", colorAnalytics), nil},
	{"osiris.aws.rds.subnetgroup", "RDS subnet groups", stencil{}, nil},
	{"osiris.aws.elasticache.subnetgroup", "ElastiCache subnet groups", stencil{}, nil},
	{"osiris.aws.docdb.subnetgroup", "DocumentDB subnet groups", stencil{}, nil},
	{"osiris.aws.neptune.subnetgroup", "Neptune subnet groups", stencil{}, nil},
	{"osiris.aws.redshift.subnetgroup", "Redshift subnet groups", stencil{}, nil},
	{"osiris.aws.memorydb.subnetgroup", "MemoryDB subnet groups", stencil{}, nil},
	{"application.queue", "SQS queues", svc("sqs", colorAppInt), nil},
	{"osiris.aws.sns.topic", "SNS topics", svc("sns", colorAppInt), nil},
	{"osiris.aws.eventbridge.bus", "EventBridge buses", svc("eventbridge", colorAppInt), nil},
	{"osiris.aws.stepfunctions.statemachine", "Step Functions", svc("step_functions", colorAppInt), nil},
	{"application.eventstream", "Kinesis streams", svc("kinesis_data_streams", colorAnalytics), nil},
	{"osiris.aws.msk.cluster", "MSK clusters", svc("managed_streaming_for_kafka", colorAnalytics), nil},
	{"osiris.aws.kms.key", "KMS keys", svc("key_management_service", colorSecurity), nil},
	{"osiris.aws.secretsmanager.secret", "Secrets", svc("secrets_manager", colorSecurity), nil},
	{"osiris.aws.waf.webacl", "WAF web ACLs", svc("waf", colorSecurity), nil},
	{"osiris.aws.acm.certificate", "ACM certificates", svc("certificate_manager_3", colorSecurity), nil},
	{"osiris.aws.ram.resourceshare", "RAM resource shares", svc("resource_access_manager", colorSecurity), nil},
	{"osiris.aws.iam.role", "IAM roles", sized("role", colorSecurity, 48, 27), nil},
	{"osiris.aws.iam.instanceprofile", "IAM instance profiles", svc("identity_and_access_management", colorSecurity), nil},
	{"osiris.aws.iam.oidcprovider", "IAM OIDC providers", svc("identity_and_access_management", colorSecurity), nil},
	{"osiris.aws.iam.samlprovider", "IAM SAML providers", svc("identity_and_access_management", colorSecurity), nil},
	{"osiris.aws.ecr.repository", "ECR repositories", svc("ecr", colorCompute), nil},
	{"osiris.aws.cloudwatch.loggroup", "CloudWatch log groups", svc("cloudwatch_2", colorManagement), nil},
}

// knownTypes indexes typeTable by type.
var knownTypes = func() map[string]typeInfo {
	out := make(map[string]typeInfo, len(typeTable))
	for _, t := range typeTable {
		out[t.typ] = t
	}
	return out
}()

// nativeTypeIcon overrides a type's stencil for one AWS resource type:
// one OSIRIS JSON type covers more than one AWS service.
var nativeTypeIcon = map[string]stencil{
	"AWS::DynamoDB::Table":                    svc("dynamodb", colorDatabase),
	"AWS::ElasticLoadBalancing::LoadBalancer": shp("classic_load_balancer", colorNetwork),
}

// loadBalancerIcon maps a v2 load balancer's own "type" property.
var loadBalancerIcon = map[string]stencil{
	"application": shp("application_load_balancer", colorNetwork),
	"network":     shp("network_load_balancer", colorNetwork),
	"gateway":     shp("gateway_load_balancer", colorNetwork),
}

// iconFor returns r's stencil, and whether one is known.
func iconFor(r *document.Resource) (stencil, bool) {
	if s, ok := nativeTypeIcon[r.Provider.Type]; ok {
		return s, true
	}
	if r.Type == "network.loadbalancer" {
		kind, _ := property(properties(r.Properties), "type")
		if s, ok := loadBalancerIcon[kind]; ok {
			return s, true
		}
	}
	s := knownTypes[r.Type].icon
	return s, s.name != ""
}

const iconSize = 48

func (s stencil) size() (w, h int) {
	if s.w == 0 {
		return iconSize, iconSize
	}
	return s.w, s.h
}

func (s stencil) style() string {
	base := "sketch=0;outlineConnect=0;fontColor=#232F3E;gradientColor=none;fillColor=" + s.color +
		";dashed=0;verticalLabelPosition=bottom;verticalAlign=top;align=center;html=1;fontSize=9;aspect=fixed;" +
		"whiteSpace=wrap;labelWidth=120;labelBackgroundColor=default;"
	if s.service {
		return base + "strokeColor=#ffffff;shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4." + s.name + ";"
	}
	return base + "strokeColor=none;shape=mxgraph.aws4." + s.name + ";"
}

// labelProperties are the properties shown under an icon's name.
var labelProperties = map[string][]string{
	"compute.vm":                {"instance_type", "private_ip"},
	"network.interface":         {"private_ip"},
	"osiris.aws.transitgateway": {"amazon_side_asn"},
}

// cellValue is the report cell for one property: its value,
// "(unverified)" when the OSIRIS JSON Producer lists it among the
// settings it could not read, or "(absent)".
func cellValue(props map[string]json.RawMessage, c column) string {
	if v, ok := property(props, c.key); ok {
		return v
	}
	if c.unverified != "" {
		var list []string
		_ = json.Unmarshal(props["unverified_settings"], &list)
		for _, u := range list {
			if u == c.unverified {
				return "(unverified)"
			}
		}
	}
	return absent
}
