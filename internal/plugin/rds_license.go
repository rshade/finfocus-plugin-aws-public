package plugin

import (
	"fmt"
	"strings"

	"github.com/rshade/finfocus-plugin-aws-public/internal/pricing"
)

// pulumiUnknownValue is the placeholder Pulumi sends for a property whose
// value is not known until the resource is created, such as licenseModel
// during a create preview. It means "not declared".
const pulumiUnknownValue = "04da6b54-80e4-46f7-96ec-b56ff0331ba9"

const (
	rdsTagLicenseModel       = "licenseModel"
	rdsTagLicenseModelLegacy = "license_model"
	rdsDefaultLicenseModel   = "license_model"
)

// rdsLicenseModels maps each AWS RDS licenseModel value to the Price List
// licenseModel it selects. An empty filter accepts the value but selects
// nothing: general-public-license and postgresql-license name the only model
// their engines sell.
//
// Read-only after initialization.
var rdsLicenseModels = map[string]string{
	"license-included":       pricing.RDSLicenseIncluded,
	"bring-your-own-license": pricing.RDSLicenseBYOL,
	"bring-your-own-media":   pricing.RDSLicenseBYOM,
	"marketplace-license":    pricing.RDSLicenseMarketplace,
	"general-public-license": "",
	"postgresql-license":     "",
}

// rdsLicenseModel is the licenseModel an RDS descriptor declares, after the
// allow-list. At most one of declared and unrecognized is set.
type rdsLicenseModel struct {
	// declared is the AWS value in lower case, "" when nothing usable was
	// declared.
	declared string
	// filter is the Price List licenseModel the lookup must match, "" for any.
	filter string
	// unrecognized is a value outside the allow-list, as the descriptor gave
	// it. The default model is used and billing_detail says so.
	unrecognized string
}

// parseRDSLicenseModel reads licenseModel, then license_model, from the
// pricing tags (attributes already overlaid). An empty value and the Pulumi
// unknown placeholder are "not declared".
func parseRDSLicenseModel(tags map[string]string) rdsLicenseModel {
	raw := strings.TrimSpace(firstTag(tags, rdsTagLicenseModel, rdsTagLicenseModelLegacy))
	value := strings.ToLower(raw)
	if value == "" || value == pulumiUnknownValue {
		return rdsLicenseModel{declared: "", filter: "", unrecognized: ""}
	}
	filter, ok := rdsLicenseModels[value]
	if !ok {
		return rdsLicenseModel{declared: "", filter: "", unrecognized: raw}
	}
	return rdsLicenseModel{declared: value, filter: filter, unrecognized: ""}
}

// rdsLicenseModelValue returns the AWS licenseModel value for a Price List
// licenseModel, for defaults_applied. It returns "" for a model with no AWS
// value of its own.
func rdsLicenseModelValue(priceListModel string) string {
	for value, filter := range rdsLicenseModels {
		if filter != "" && filter == priceListModel {
			return value
		}
	}
	return ""
}

// rdsLicenseShare returns the hourly license share of the selected rate: the
// License included rate minus the same-edition BYOL rate, when that BYOL rate
// is strictly lower (Oracle Standard Two). ok is false when no share is
// known.
func rdsLicenseShare(rate pricing.RDSInstanceRate) (float64, bool) {
	if rate.LicenseModel == pricing.RDSLicenseIncluded && rate.BYOLHourly > 0 && rate.BYOLHourly < rate.HourlyRate {
		return rate.HourlyRate - rate.BYOLHourly, true
	}
	return 0, false
}

// rdsLicenseDetail is what the selected license model adds to an RDS
// estimate's text and metadata.
type rdsLicenseDetail struct {
	// engineSuffix follows the engine name, for example " (License included)".
	engineSuffix string
	// note is a billing_detail note, "" when there is nothing to say.
	note string
	// defaulted is the AWS licenseModel value to record in defaults_applied,
	// "" when the model was not defaulted.
	defaulted string
}

// describeRDSLicense names the license model for engines that sell several
// (Oracle, SQL Server, Db2) and reports a defaulted or unrecognized model.
//
// The model counts as defaulted when the lookup applied no license filter and
// the class, engine, and edition sell more than one model. An unrecognized
// value gets its own note instead of the defaulted note, for any engine.
func describeRDSLicense(engine rdsEngine, model rdsLicenseModel, rate pricing.RDSInstanceRate) rdsLicenseDetail {
	var detail rdsLicenseDetail
	if model.unrecognized != "" {
		detail.note = fmt.Sprintf("licenseModel %q not recognized; default license model used", model.unrecognized)
	}
	if !engine.licensed() || rate.LicenseModel == "" {
		return detail
	}
	detail.engineSuffix = " (" + rate.LicenseModel + ")"
	if model.filter == "" && rate.AlternativeModels > 1 {
		detail.defaulted = rdsLicenseModelValue(rate.LicenseModel)
		if detail.note == "" {
			detail.note = "license model defaulted to " + rate.LicenseModel
		}
	}
	return detail
}

// notes returns the billing_detail notes the license model adds: none or one.
func (d rdsLicenseDetail) notes() []string {
	if d.note == "" {
		return nil
	}
	return []string{d.note}
}

// recordDefault adds the defaulted license model to dt, if there is one.
func (d rdsLicenseDetail) recordDefault(dt *DefaultsTracker) {
	if d.defaulted != "" {
		dt.Add(rdsDefaultLicenseModel, d.defaulted, KindConfig)
	}
}

// parseRDSLicenseModelLogged parses the declared license model and logs a
// warning naming the field when the value is not recognized. The value
// itself goes to billing_detail, not to the log.
func (p *AWSPublicPlugin) parseRDSLicenseModelLogged(traceID string, tags map[string]string) rdsLicenseModel {
	license := parseRDSLicenseModel(tags)
	if license.unrecognized != "" {
		p.traceLogger(traceID, "GetProjectedCost").Warn().
			Str("field", rdsTagLicenseModel).
			Msg("unrecognized RDS licenseModel, using the default license model")
	}
	return license
}

// rdsCostBreakdown returns the RDS cost components, or nil when there is
// nothing beyond compute and storage to show. compute is the instance cost
// minus the license share, so the components sum to cost_per_month.
func rdsCostBreakdown(
	instanceMonthly, storageMonthly, licenseMonthly float64,
	fee extendedSupportFee,
) map[string]float64 {
	if licenseMonthly <= 0 && !fee.priced() {
		return nil
	}
	breakdown := map[string]float64{
		breakdownCompute: instanceMonthly - licenseMonthly,
		breakdownStorage: storageMonthly,
	}
	if licenseMonthly > 0 {
		breakdown[breakdownLicense] = licenseMonthly
	}
	if fee.priced() {
		breakdown[breakdownExtendedSupport] = fee.monthly
	}
	return breakdown
}
