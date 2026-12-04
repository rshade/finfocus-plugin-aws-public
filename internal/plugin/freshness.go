package plugin

import (
	"maps"
	"strings"
	"time"

	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"

	"github.com/rshade/finfocus-plugin-aws-public/internal/pricing"
)

const (
	metadataKeyPricingAsOf    = "pricing_as_of"
	metadataKeyPricingVersion = "pricing_version"
	metadataKeyPricingSource  = "pricing_source"
	pricingSourceFallback     = "fallback"

	// metadataKeyEmbeddedLookup is set by estimateCloudWatch and removed
	// before the response is returned. "ok" means an embedded rate was read.
	metadataKeyEmbeddedLookup = "embedded_lookup"
	embeddedLookupOK          = "ok"

	// metadataKeyLicenseOffer is set by the RDS estimate and pricing spec when
	// the AmazonRDSOCPULicenseFees offer priced part of the rate. It is removed
	// before the response is returned; freshness then reports the older of
	// the two offers.
	metadataKeyLicenseOffer = "license_offer"
)

// markLicenseOffer records in meta that the RDS license offer was used, and
// returns meta (a new map when meta is nil). It returns meta unchanged when
// used is false.
func markLicenseOffer(meta map[string]string, used bool) map[string]string {
	if !used {
		return meta
	}
	if meta == nil {
		meta = map[string]string{}
	}
	meta[metadataKeyLicenseOffer] = pricing.ServiceRDSLicense
	return meta
}

// takeExtraOffer removes the license offer mark from meta and returns the
// offer it named, or "". It reports whether meta is now empty.
func takeExtraOffer(meta map[string]string) (string, bool) {
	offer, ok := meta[metadataKeyLicenseOffer]
	if !ok {
		return "", false
	}
	delete(meta, metadataKeyLicenseOffer)
	return offer, len(meta) == 0
}

// pricingFileForService maps a detected service to the embedded offer that
// priced it. EBS and ASG use the EC2 file. Elastic IP uses the VPC file.
// NAT Gateway is resolved separately from the offer selectNATGatewayPrice
// chose. Fargate uses the ECS file. Zero-cost and unknown types return ""
// and are left unstamped.
func pricingFileForService(serviceType string) string {
	switch serviceType {
	case serviceEC2, serviceEBS, serviceASG, serviceEKSNodeGroup:
		return pricing.ServiceEC2
	case serviceS3:
		return pricing.ServiceS3
	case serviceRDS:
		return pricing.ServiceRDS
	case serviceEKS:
		return pricing.ServiceEKS
	case serviceLambda:
		return pricing.ServiceLambda
	case serviceDynamoDB:
		return pricing.ServiceDynamoDB
	case serviceELB, serviceALB, serviceNLB:
		return pricing.ServiceELB
	case serviceEIP:
		return pricing.ServiceVPC
	case serviceCloudWatch:
		return pricing.ServiceCloudWatch
	case serviceElastiCache:
		return pricing.ServiceElastiCache
	case serviceEKSFargate, serviceFargate:
		return pricing.ServiceECS
	case serviceEFS:
		return pricing.ServiceEFS
	default:
		return ""
	}
}

// stampProjectedFreshness merges the pricing snapshot into a response that
// used an embedded rate. Existing defaults_applied and estimate_quality keys
// are left as they are. Unpriced results (missing SKU, unsupported type,
// EC2/EXTERNAL launch) and a client with no metadata leave the map untouched.
// A zero monthly total can still be priced, so cost is not the signal.
func (p *AWSPublicPlugin) stampProjectedFreshness(
	resp *pbc.GetProjectedCostResponse,
	serviceType string,
	priced bool,
) {
	if resp == nil {
		return
	}
	extra, empty := takeExtraOffer(resp.GetMetadata())
	if empty {
		resp.Metadata = nil
	}
	if !priced || p.pricing == nil {
		return
	}
	meta, ok := p.freshnessMeta(serviceType, extra)
	if !ok {
		return
	}
	if resp.GetMetadata() == nil {
		resp.Metadata = map[string]string{}
	}
	applyFreshness(resp.GetMetadata(), meta)
}

// stampSpecFreshness sets PricingSpec.plugin_metadata when the spec came
// from an embedded rate. Unsupported, zero-cost, and not-found specs are skipped.
func (p *AWSPublicPlugin) stampSpecFreshness(spec *pbc.PricingSpec, serviceType string) {
	if spec == nil {
		return
	}
	extra, empty := takeExtraOffer(spec.GetPluginMetadata())
	if empty {
		spec.PluginMetadata = nil
	}
	if !specUsedEmbeddedRate(spec) || p.pricing == nil {
		return
	}
	meta, ok := p.freshnessMeta(serviceType, extra)
	if !ok {
		return
	}
	if spec.GetPluginMetadata() == nil {
		spec.PluginMetadata = map[string]string{}
	}
	applyFreshness(spec.GetPluginMetadata(), meta)
}

// freshnessMeta returns the snapshot of the offer that priced serviceType.
// When extra names a second offer that priced part of the rate, the older
// of the two is returned, so pricing_as_of is never newer than any rate used.
func (p *AWSPublicPlugin) freshnessMeta(serviceType, extra string) (pricing.PricingMetadata, bool) {
	file := pricingFileForService(serviceType)
	if serviceType == serviceNATGW {
		file = p.pricing.NATGatewayOffer()
	}
	meta, ok := p.offerMeta(file)
	if !ok {
		return pricing.PricingMetadata{}, false
	}
	if other, found := p.offerMeta(extra); found && publishedBefore(other, meta) {
		return other, true
	}
	return meta, true
}

// offerMeta returns the snapshot of one embedded offer file, and false when
// the file is unknown or carries neither a date nor a version.
func (p *AWSPublicPlugin) offerMeta(file string) (pricing.PricingMetadata, bool) {
	if file == "" {
		return pricing.PricingMetadata{}, false
	}
	meta, ok := p.pricing.PricingMetadata(file)
	if !ok || (meta.PublicationDate == "" && meta.Version == "") {
		return pricing.PricingMetadata{}, false
	}
	return meta, true
}

// publishedBefore reports whether a was published before b. A date that does
// not parse is never older.
func publishedBefore(a, b pricing.PricingMetadata) bool {
	at, errA := time.Parse(time.RFC3339, a.PublicationDate)
	bt, errB := time.Parse(time.RFC3339, b.PublicationDate)
	return errA == nil && errB == nil && at.Before(bt)
}

// specUsedEmbeddedRate reports that a pricing spec looked up a rate.
// Not-found specs keep RatePerUnit at 0. A priced spec can still describe
// a zero monthly total, because usage is applied later.
func specUsedEmbeddedRate(spec *pbc.PricingSpec) bool {
	if spec == nil || spec.GetRatePerUnit() <= 0 {
		return false
	}
	switch spec.GetBillingMode() {
	case billingModeUnknown, billingModeZeroCost:
		return false
	default:
		return true
	}
}

// responseUsedEmbeddedRate reports that a projected-cost response used an
// embedded rate. Callers also pass false for a PricingUnavailableError.
// These billing details are successful responses that never looked up a rate.
func responseUsedEmbeddedRate(resp *pbc.GetProjectedCostResponse) bool {
	if resp == nil {
		return false
	}
	detail := resp.GetBillingDetail()
	switch {
	case detail == detailGWLBUnsupported || detail == detailAlarmUnsupported:
		return false
	case strings.HasPrefix(detail, "ECS on "):
		return false
	case strings.Contains(detail, "not supported for cost estimation"):
		return false
	default:
		return embeddedLookupSucceeded(resp)
	}
}

// embeddedLookupSucceeded reports the lookup status an estimator recorded.
// Estimators that do not record one are treated as priced once the denylist
// above has been checked. The status is removed so it is not part of the
// response. Cost and unit price are not consulted: a zero total can still
// be a real lookup, and CloudWatch has no single unit price.
func embeddedLookupSucceeded(resp *pbc.GetProjectedCostResponse) bool {
	meta := resp.GetMetadata()
	if meta == nil {
		return true
	}
	status, recorded := meta[metadataKeyEmbeddedLookup]
	if !recorded {
		return true
	}
	delete(meta, metadataKeyEmbeddedLookup)
	if len(meta) == 0 {
		resp.Metadata = nil
	}
	return status == embeddedLookupOK
}

func applyFreshness(dst map[string]string, meta pricing.PricingMetadata) {
	if meta.PublicationDate != "" {
		dst[metadataKeyPricingAsOf] = meta.PublicationDate
	}
	if meta.Version != "" {
		dst[metadataKeyPricingVersion] = meta.Version
	}
	if meta.Version == pricing.PricingVersionFallback {
		dst[metadataKeyPricingSource] = pricingSourceFallback
	}
}

// PricingInfoMetadata copies base and adds the binary-wide freshness keys:
// pricing_as_of (oldest publication date) and pricing_version.<service>.
// A fallback embed also sets pricing_source=fallback.
func PricingInfoMetadata(client pricing.PricingClient, base map[string]string) map[string]string {
	out := make(map[string]string, len(base)+len(pricing.Files())+2)
	maps.Copy(out, base)
	if client == nil {
		return out
	}
	if asOf := client.PricingAsOf(); asOf != "" {
		out[metadataKeyPricingAsOf] = asOf
	}
	fallback := false
	for _, file := range pricing.Files() {
		meta, ok := client.PricingMetadata(file)
		if !ok || meta.Version == "" {
			continue
		}
		out["pricing_version."+file] = meta.Version
		if meta.Version == pricing.PricingVersionFallback {
			fallback = true
		}
	}
	if fallback {
		out[metadataKeyPricingSource] = pricingSourceFallback
	}
	return out
}
