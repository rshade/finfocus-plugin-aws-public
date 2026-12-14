package plugin

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// awsNativeOverride renames or re-services one aws-native token. Set exactly
// one field.
type awsNativeOverride struct {
	// classic is the aws token the native type prices as, for a module or type
	// renamed in classic.
	classic string
	// service is returned directly for a token that has no classic twin.
	service string
}

// awsNativeOverrides lists the aws-native tokens whose generic rewrite names the
// wrong classic token, or that have no classic twin at all.
var awsNativeOverrides = map[string]awsNativeOverride{
	"aws-native:cloudwatch:Alarm":   {classic: "aws:cloudwatch/metricAlarm:MetricAlarm", service: ""},
	"aws-native:logs:LogGroup":      {classic: "aws:cloudwatch/logGroup:LogGroup", service: ""},
	"aws-native:lambda:WebFunction": {classic: "", service: serviceLambdaWebFunction},
}

// awsNativeDeclines lists the aws-native tokens that stay unsupported even though
// their rewrite would reach a priced service. The classic service-prefix fallback
// in normalizeResourceType prices any ec2, lambda, rds, cloudwatch, elasticache,
// dynamodb or efs subtype as that service, so these would be priced as the wrong
// resource. Add an entry only with a test that proves the decision.
var awsNativeDeclines = map[string]struct{}{
	"aws-native:cloudwatch:AccessGrant":                                     {},
	"aws-native:cloudwatch:AccessProfile":                                   {},
	"aws-native:cloudwatch:AlarmMuteRule":                                   {},
	"aws-native:cloudwatch:Alert":                                           {},
	"aws-native:cloudwatch:CompositeAlarm":                                  {},
	"aws-native:cloudwatch:Dashboard":                                       {},
	"aws-native:cloudwatch:Domain":                                          {},
	"aws-native:cloudwatch:DomainAccessGrantForOrganization":                {},
	"aws-native:cloudwatch:DomainForOrganization":                           {},
	"aws-native:cloudwatch:Experiment":                                      {},
	"aws-native:cloudwatch:InsightRule":                                     {},
	"aws-native:cloudwatch:Integration":                                     {},
	"aws-native:cloudwatch:LogAlarm":                                        {},
	"aws-native:cloudwatch:MetricDataQueryDefinition":                       {},
	"aws-native:cloudwatch:MetricStream":                                    {},
	"aws-native:cloudwatch:OTelEnrichment":                                  {},
	"aws-native:cloudwatch:OmniDashboard":                                   {},
	"aws-native:cloudwatch:ResourceMetricsConfiguration":                    {},
	"aws-native:cloudwatch:Space":                                           {},
	"aws-native:cloudwatch:View":                                            {},
	"aws-native:dynamodb:Backup":                                            {},
	"aws-native:dynamodb:GlobalTable":                                       {},
	"aws-native:dynamodb:Table":                                             {},
	"aws-native:ec2:ApplicationStatusCheck":                                 {},
	"aws-native:ec2:CapacityManagerDataExport":                              {},
	"aws-native:ec2:CapacityReservation":                                    {},
	"aws-native:ec2:CapacityReservationFleet":                               {},
	"aws-native:ec2:CarrierGateway":                                         {},
	"aws-native:ec2:ClientVpnAuthorizationRule":                             {},
	"aws-native:ec2:ClientVpnEndpoint":                                      {},
	"aws-native:ec2:ClientVpnRoute":                                         {},
	"aws-native:ec2:ClientVpnTargetNetworkAssociation":                      {},
	"aws-native:ec2:CustomerGateway":                                        {},
	"aws-native:ec2:DhcpOptions":                                            {},
	"aws-native:ec2:Ec2Fleet":                                               {},
	"aws-native:ec2:EgressOnlyInternetGateway":                              {},
	"aws-native:ec2:EnclaveCertificateIamRoleAssociation":                   {},
	"aws-native:ec2:FcaPolicy":                                              {},
	"aws-native:ec2:FcaPolicyAssociation":                                   {},
	"aws-native:ec2:FlowLog":                                                {},
	"aws-native:ec2:FpgaImage":                                              {},
	"aws-native:ec2:GatewayRouteTableAssociation":                           {},
	"aws-native:ec2:Host":                                                   {},
	"aws-native:ec2:IPv4Pool":                                               {},
	"aws-native:ec2:InstanceConnectEndpoint":                                {},
	"aws-native:ec2:InstanceEventWindow":                                    {},
	"aws-native:ec2:IpPoolRouteTableAssociation":                            {},
	"aws-native:ec2:Ipam":                                                   {},
	"aws-native:ec2:IpamAllocation":                                         {},
	"aws-native:ec2:IpamExternalResourceVerificationToken":                  {},
	"aws-native:ec2:IpamInternetRegistryAssociation":                        {},
	"aws-native:ec2:IpamPool":                                               {},
	"aws-native:ec2:IpamPoolCidr":                                           {},
	"aws-native:ec2:IpamPrefixListResolver":                                 {},
	"aws-native:ec2:IpamPrefixListResolverTarget":                           {},
	"aws-native:ec2:IpamResourceDiscovery":                                  {},
	"aws-native:ec2:IpamResourceDiscoveryAssociation":                       {},
	"aws-native:ec2:IpamScope":                                              {},
	"aws-native:ec2:KeyPair":                                                {},
	"aws-native:ec2:LocalGatewayRoute":                                      {},
	"aws-native:ec2:LocalGatewayRouteTable":                                 {},
	"aws-native:ec2:LocalGatewayRouteTableVirtualInterfaceGroupAssociation": {},
	"aws-native:ec2:LocalGatewayRouteTableVpcAssociation":                   {},
	"aws-native:ec2:LocalGatewayVirtualInterface":                           {},
	"aws-native:ec2:LocalGatewayVirtualInterfaceGroup":                      {},
	"aws-native:ec2:NetworkAcl":                                             {},
	"aws-native:ec2:NetworkInsightsAccessScope":                             {},
	"aws-native:ec2:NetworkInsightsAccessScopeAnalysis":                     {},
	"aws-native:ec2:NetworkInsightsAnalysis":                                {},
	"aws-native:ec2:NetworkInsightsPath":                                    {},
	"aws-native:ec2:NetworkInterface":                                       {},
	"aws-native:ec2:NetworkInterfaceAttachment":                             {},
	"aws-native:ec2:NetworkPerformanceMetricSubscription":                   {},
	"aws-native:ec2:PlacementGroup":                                         {},
	"aws-native:ec2:PrefixList":                                             {},
	"aws-native:ec2:RouteServer":                                            {},
	"aws-native:ec2:RouteServerAssociation":                                 {},
	"aws-native:ec2:RouteServerEndpoint":                                    {},
	"aws-native:ec2:RouteServerPeer":                                        {},
	"aws-native:ec2:RouteServerPropagation":                                 {},
	"aws-native:ec2:SecondaryNetwork":                                       {},
	"aws-native:ec2:SecurityGroupEgress":                                    {},
	"aws-native:ec2:SecurityGroupIngress":                                   {},
	"aws-native:ec2:SecurityGroupVpcAssociation":                            {},
	"aws-native:ec2:Snapshot":                                               {},
	"aws-native:ec2:SnapshotBlockPublicAccess":                              {},
	"aws-native:ec2:SpotFleet":                                              {},
	"aws-native:ec2:SqlHaStandbyDetectedInstance":                           {},
	"aws-native:ec2:SubnetCidrBlock":                                        {},
	"aws-native:ec2:SubnetCidrReservation":                                  {},
	"aws-native:ec2:SubnetNetworkAclAssociation":                            {},
	"aws-native:ec2:SubnetRouteTableAssociation":                            {},
	"aws-native:ec2:TrafficMirrorFilter":                                    {},
	"aws-native:ec2:TrafficMirrorFilterRule":                                {},
	"aws-native:ec2:TrafficMirrorSession":                                   {},
	"aws-native:ec2:TrafficMirrorTarget":                                    {},
	"aws-native:ec2:TransitGateway":                                         {},
	"aws-native:ec2:TransitGatewayAttachment":                               {},
	"aws-native:ec2:TransitGatewayAttachmentNatConfiguration":               {},
	"aws-native:ec2:TransitGatewayConnect":                                  {},
	"aws-native:ec2:TransitGatewayConnectPeer":                              {},
	"aws-native:ec2:TransitGatewayMeteringPolicy":                           {},
	"aws-native:ec2:TransitGatewayMeteringPolicyEntry":                      {},
	"aws-native:ec2:TransitGatewayMulticastDomain":                          {},
	"aws-native:ec2:TransitGatewayMulticastDomainAssociation":               {},
	"aws-native:ec2:TransitGatewayMulticastGroupMember":                     {},
	"aws-native:ec2:TransitGatewayMulticastGroupSource":                     {},
	"aws-native:ec2:TransitGatewayNetworkFunctionAttachment":                {},
	"aws-native:ec2:TransitGatewayPeeringAttachment":                        {},
	"aws-native:ec2:TransitGatewayPolicyTable":                              {},
	"aws-native:ec2:TransitGatewayPolicyTableAssociation":                   {},
	"aws-native:ec2:TransitGatewayPolicyTableEntry":                         {},
	"aws-native:ec2:TransitGatewayRoute":                                    {},
	"aws-native:ec2:TransitGatewayRouteTable":                               {},
	"aws-native:ec2:TransitGatewayRouteTableAssociation":                    {},
	"aws-native:ec2:TransitGatewayRouteTablePropagation":                    {},
	"aws-native:ec2:TransitGatewayVpcAttachment":                            {},
	"aws-native:ec2:VerifiedAccessEndpoint":                                 {},
	"aws-native:ec2:VerifiedAccessGroup":                                    {},
	"aws-native:ec2:VerifiedAccessInstance":                                 {},
	"aws-native:ec2:VerifiedAccessTrustProvider":                            {},
	"aws-native:ec2:VolumeAttachment":                                       {},
	"aws-native:ec2:VpcBlockPublicAccessExclusion":                          {},
	"aws-native:ec2:VpcBlockPublicAccessOptions":                            {},
	"aws-native:ec2:VpcCidrBlock":                                           {},
	"aws-native:ec2:VpcEncryptionControl":                                   {},
	"aws-native:ec2:VpcEndpoint":                                            {},
	"aws-native:ec2:VpcEndpointConnectionNotification":                      {},
	"aws-native:ec2:VpcEndpointService":                                     {},
	"aws-native:ec2:VpcEndpointServicePermissions":                          {},
	"aws-native:ec2:VpcGatewayAttachment":                                   {},
	"aws-native:ec2:VpcPeeringConnection":                                   {},
	"aws-native:ec2:VpcdhcpOptionsAssociation":                              {},
	"aws-native:ec2:VpnConcentrator":                                        {},
	"aws-native:ec2:VpnConnection":                                          {},
	"aws-native:ec2:VpnConnectionRoute":                                     {},
	"aws-native:ec2:VpnGateway":                                             {},
	"aws-native:ecs:Service":                                                {},
	"aws-native:efs:FileSystem":                                             {},
	"aws-native:eks:Nodegroup":                                              {},
	"aws-native:elasticache:CacheCluster":                                   {},
	"aws-native:elasticache:GlobalReplicationGroup":                         {},
	"aws-native:elasticache:ParameterGroup":                                 {},
	"aws-native:elasticache:ReplicationGroup":                               {},
	"aws-native:elasticache:ServerlessCache":                                {},
	"aws-native:elasticache:ServerlessCacheSnapshot":                        {},
	"aws-native:elasticache:Snapshot":                                       {},
	"aws-native:elasticache:SubnetGroup":                                    {},
	"aws-native:elasticache:User":                                           {},
	"aws-native:elasticache:UserGroup":                                      {},
	"aws-native:lambda:Alias":                                               {},
	"aws-native:lambda:CapacityProvider":                                    {},
	"aws-native:lambda:CodeSigningConfig":                                   {},
	"aws-native:lambda:EventInvokeConfig":                                   {},
	"aws-native:lambda:EventSourceMapping":                                  {},
	"aws-native:lambda:LayerVersion":                                        {},
	"aws-native:lambda:LayerVersionPermission":                              {},
	"aws-native:lambda:MicrovmImage":                                        {},
	"aws-native:lambda:NetworkConnector":                                    {},
	"aws-native:lambda:Permission":                                          {},
	"aws-native:lambda:ResourcePolicy":                                      {},
	"aws-native:lambda:Runtime":                                             {},
	"aws-native:lambda:RuntimeAlias":                                        {},
	"aws-native:lambda:RuntimeVersion":                                      {},
	"aws-native:lambda:Url":                                                 {},
	"aws-native:lambda:Version":                                             {},
	"aws-native:lambda:WebFunctionEndpoint":                                 {},
	"aws-native:lambda:WebFunctionRevision":                                 {},
	"aws-native:rds:ClusterSnapshot":                                        {},
	"aws-native:rds:CustomDbEngineVersion":                                  {},
	"aws-native:rds:DbCluster":                                              {},
	"aws-native:rds:DbClusterEndpoint":                                      {},
	"aws-native:rds:DbClusterParameterGroup":                                {},
	"aws-native:rds:DbParameterGroup":                                       {},
	"aws-native:rds:DbProxy":                                                {},
	"aws-native:rds:DbProxyEndpoint":                                        {},
	"aws-native:rds:DbProxyTargetGroup":                                     {},
	"aws-native:rds:DbShardGroup":                                           {},
	"aws-native:rds:DbSnapshot":                                             {},
	"aws-native:rds:DbSubnetGroup":                                          {},
	"aws-native:rds:Deployment":                                             {},
	"aws-native:rds:EventSubscription":                                      {},
	"aws-native:rds:GlobalCluster":                                          {},
	"aws-native:rds:Integration":                                            {},
	"aws-native:rds:OptionGroup":                                            {},
}

// classicAWSType returns the aws token that normalizeResourceType classifies
// for an aws-native token. Non-native tokens come back unchanged, and so do
// declined and service-overridden tokens, so a raw-type string check never
// matches them by accident.
func classicAWSType(token string) string {
	if override := awsNativeOverrides[token]; override.classic != "" {
		return override.classic
	}
	if _, declined := awsNativeDeclines[token]; declined || awsNativeOverrides[token].service != "" {
		return token
	}
	module, resource, ok := splitAWSNativeToken(token)
	if !ok {
		return token
	}
	return "aws:" + module + "/" + lowerFirst(resource) + ":" + resource
}

// splitAWSNativeToken splits aws-native:<mod>:<Res> into its module and
// resource. It reports false for any other token.
func splitAWSNativeToken(token string) (string, string, bool) {
	rest, found := strings.CutPrefix(token, "aws-native:")
	if !found {
		return "", "", false
	}
	module, resource, found := strings.Cut(rest, ":")
	if !found || module == "" || resource == "" {
		return "", "", false
	}
	return module, resource, true
}

func lowerFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}
	return string(unicode.ToLower(r)) + s[size:]
}
