package plugin

import "fmt"

// rdsMultiAZNodes is the number of DB instances AWS runs, and bills extended
// support for, in a Multi-AZ instance deployment: the primary and one standby.
const rdsMultiAZNodes = 2

// rdsMultiAZRequested reports whether the descriptor sets multiAz (or
// multi_az). Absent, unknown, and non-boolean values mean Single-AZ.
func rdsMultiAZRequested(tags map[string]string) bool {
	multiAZ, _ := parseBoolString(firstTag(tags, rdsTagMultiAZ, rdsTagMultiAZLegacy))
	return multiAZ
}

// rdsMultiAZPriced reports whether an RDS lookup uses the Multi-AZ rows. Aurora
// never does: the Price List has only Single-AZ Aurora instance rows, because
// Aurora gains availability by adding cluster members.
func rdsMultiAZPriced(tags map[string]string, engine rdsEngine) bool {
	return rdsMultiAZRequested(tags) && !auroraSupportProduct(rdsSupportProduct(engine))
}

// rdsBilledVCPUs returns the vCPU count AWS bills extended support on. The
// Price List row counts one node, and AWS charges the standby as well.
func rdsBilledVCPUs(vcpu int, multiAZ bool) int {
	if multiAZ {
		return vcpu * rdsMultiAZNodes
	}
	return vcpu
}

// rdsStorageUnavailable is the PricingUnavailableError for a volume type with
// no Multi-AZ storage rate.
func rdsStorageUnavailable(instanceType, storageType string) *PricingUnavailableError {
	return &PricingUnavailableError{
		Service:       "RDS",
		SKU:           instanceType,
		BillingDetail: fmt.Sprintf(PricingNotFoundTemplate, "RDS Multi-AZ storage type", storageType),
	}
}
