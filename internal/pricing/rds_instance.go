package pricing

import "cmp"

// compareRDSInstanceVariants orders variants by default preference: rank,
// then the lower hourly rate, then SKU, so selection never depends on the
// order rows were parsed in.
func compareRDSInstanceVariants(a, b RDSInstanceVariant) int {
	return cmp.Or(
		cmp.Compare(a.Rank, b.Rank),
		cmp.Compare(a.HourlyRate, b.HourlyRate),
		cmp.Compare(a.SKU, b.SKU),
	)
}

// SelectRDSInstanceRate returns the most preferred variant that matches the
// query's Edition and LicenseModel filters. An empty filter matches any
// variant. The order of variants does not matter.
//
// It is exported so test doubles of PricingClient apply the same selection
// rules as the real client.
func SelectRDSInstanceRate(variants []RDSInstanceVariant, q RDSInstanceQuery) (RDSInstanceRate, bool) {
	var best *RDSInstanceVariant
	for i := range variants {
		v := &variants[i]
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
	return RDSInstanceRate{
		HourlyRate:   best.HourlyRate,
		VCPU:         best.VCPU,
		Edition:      best.Edition,
		LicenseModel: best.LicenseModel,
		Unbundled:    best.Unbundled,
	}, true
}
