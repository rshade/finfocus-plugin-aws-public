package pricing

import (
	"cmp"
	"strings"
)

// compareRDSInstanceVariants orders variants by default preference: rank,
// then an InstanceUsage row before its UnusedBox twin, then the lower hourly
// rate, then SKU, so selection never depends on the order rows were parsed in.
func compareRDSInstanceVariants(a, b RDSInstanceVariant) int {
	return cmp.Or(
		cmp.Compare(a.Rank, b.Rank),
		cmp.Compare(usageOrder(a), usageOrder(b)),
		cmp.Compare(a.HourlyRate, b.HourlyRate),
		cmp.Compare(a.SKU, b.SKU),
	)
}

// usageOrder sorts InstanceUsage rows first.
func usageOrder(v RDSInstanceVariant) int {
	if v.InstanceUsage {
		return 0
	}
	return 1
}

// isRDSInstanceUsage reports whether an RDS usage type is the instance-hour
// charge, after any region prefix ("EU-"): "InstanceUsage:db.m5.large" for
// Single-AZ, "Multi-AZUsage:" for Multi-AZ, and "MirrorUsage:" for Multi-AZ
// SQL Server.
func isRDSInstanceUsage(usageType string) bool {
	kind, _, _ := strings.Cut(natGatewayUsage(usageType), ":")
	switch kind {
	case "InstanceUsage", "Multi-AZUsage", "MirrorUsage":
		return true
	default:
		return false
	}
}

// rdsMultiAZDeployment reports whether a Price List deploymentOption is
// Multi-AZ. ok is false for options that are never indexed: "Multi-AZ
// (readable standbys)" belongs to DB clusters, and "Multi-AZ (SQL Server
// Mirror)" storage repeats the Multi-AZ storage rates.
func rdsMultiAZDeployment(deploymentOption string) (bool, bool) {
	switch deploymentOption {
	case "Single-AZ":
		return false, true
	case "Multi-AZ":
		return true, true
	default:
		return false, false
	}
}

// rdsStorageKey is the storage index key of an API volume type and deployment.
func rdsStorageKey(volumeType string, multiAZ bool) string {
	if multiAZ {
		return volumeType + "/Multi-AZ"
	}
	return volumeType
}

// SelectRDSInstanceRate returns the most preferred variant that matches the
// query's deployment option and its Edition and LicenseModel filters. An empty
// filter matches any variant; the deployment option always applies. The order of variants does not matter. For an unbundled variant,
// the license charge is resolved from fees, keyed by operation.
//
// It is exported so test doubles of PricingClient apply the same selection
// rules as the real client.
func SelectRDSInstanceRate(
	variants []RDSInstanceVariant,
	q RDSInstanceQuery,
	fees map[string]RDSLicenseFee,
) (RDSInstanceRate, bool) {
	var best *RDSInstanceVariant
	for i := range variants {
		v := &variants[i]
		if v.MultiAZ != q.MultiAZ {
			continue
		}
		if q.Edition != "" && v.Edition != q.Edition {
			continue
		}
		if q.LicenseModel != "" && v.LicenseModel != q.LicenseModel {
			continue
		}
		if best == nil || compareRDSInstanceVariants(*v, *best) < 0 {
			best = v
		}
	}
	if best == nil {
		return RDSInstanceRate{}, false
	}
	byol, models := rdsEditionAlternatives(variants, *best)
	rate := RDSInstanceRate{
		HourlyRate:        best.HourlyRate,
		VCPU:              best.VCPU,
		Edition:           best.Edition,
		LicenseModel:      best.LicenseModel,
		Unbundled:         best.Unbundled,
		BYOLHourly:        byol,
		AlternativeModels: models,
		LicenseHourly:     0,
		LicenseFee:        RDSLicenseFee{SQLServerPerVCPUHour: 0, WindowsPerVCPUHour: 0},
		LicenseMissing:    false,
	}
	if best.Unbundled {
		applyRDSLicenseFee(&rate, *best, fees)
	}
	return rate, true
}

// applyRDSLicenseFee adds the separately billed license of an unbundled
// variant to rate. No fee entry for the variant's operation, an entry with no
// Windows rate (every unbundled row pays Windows), or an unknown vCPU count
// sets LicenseMissing rather than pricing a partial license.
func applyRDSLicenseFee(rate *RDSInstanceRate, v RDSInstanceVariant, fees map[string]RDSLicenseFee) {
	fee, ok := fees[v.Operation]
	if !ok || v.VCPU <= 0 || fee.WindowsPerVCPUHour <= 0 {
		rate.LicenseMissing = true
		return
	}
	multiplier := v.WindowsMultiplier
	if multiplier <= 0 {
		multiplier = 1
	}
	rate.LicenseFee = RDSLicenseFee{
		SQLServerPerVCPUHour: fee.SQLServerPerVCPUHour,
		WindowsPerVCPUHour:   fee.WindowsPerVCPUHour * multiplier,
	}
	rate.LicenseHourly = float64(v.VCPU) * (rate.LicenseFee.SQLServerPerVCPUHour + rate.LicenseFee.WindowsPerVCPUHour)
}

// rdsEditionAlternatives returns, among the variants that share the selected
// variant's edition and deployment option, the rate
// of the most preferred bring-your-own-license row (0 when none) and the
// number of distinct license models.
func rdsEditionAlternatives(variants []RDSInstanceVariant, selected RDSInstanceVariant) (float64, int) {
	var byol *RDSInstanceVariant
	models := make(map[string]struct{})
	for i := range variants {
		v := &variants[i]
		if v.Edition != selected.Edition || v.MultiAZ != selected.MultiAZ {
			continue
		}
		models[v.LicenseModel] = struct{}{}
		if v.LicenseModel == RDSLicenseBYOL && (byol == nil || compareRDSInstanceVariants(*v, *byol) < 0) {
			byol = v
		}
	}
	if byol == nil {
		return 0, len(models)
	}
	return byol.HourlyRate, len(models)
}
