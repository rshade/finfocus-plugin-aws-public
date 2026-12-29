package plugin

import (
	"fmt"
	"strings"
)

// AWS Price List databaseEngine values used for RDS pricing lookups.
const (
	awsEngineMySQL      = "MySQL"
	awsEnginePostgreSQL = "PostgreSQL"
	awsEngineMariaDB    = "MariaDB"
	awsEngineOracle     = "Oracle"
	awsEngineSQLServer  = "SQL Server"
	awsEngineDB2        = "Db2"

	rdsEngineDB2 = "db2"

	// Price List databaseEdition values named by more than one engine value.
	rdsEditionStandard   = "Standard"
	rdsEditionEnterprise = "Enterprise"
)

// rdsEngineSpec is what one engine value is priced as.
type rdsEngineSpec struct {
	// priceList is the Price List databaseEngine.
	priceList string
	// edition is the Price List databaseEdition, or "" to let the default
	// variant preference choose.
	edition string
	// family is the lower-case engine name reported in recommendations.
	family string
}

// rdsEngineTable maps the RDS engine values (AWS CreateDBInstance Engine and
// common aliases, lower case) to the Price List engine and edition.
var rdsEngineTable = map[string]rdsEngineSpec{
	rdsEngineMySQL: {awsEngineMySQL, "", rdsEngineMySQL},
	"mysql8":       {awsEngineMySQL, "", rdsEngineMySQL},
	"mysql-8.0":    {awsEngineMySQL, "", rdsEngineMySQL},

	rdsEnginePostgres:   {awsEnginePostgreSQL, "", rdsEnginePostgreSQL},
	rdsEnginePostgreSQL: {awsEnginePostgreSQL, "", rdsEnginePostgreSQL},
	"postgres13":        {awsEnginePostgreSQL, "", rdsEnginePostgreSQL},
	"postgres14":        {awsEnginePostgreSQL, "", rdsEnginePostgreSQL},
	"postgres15":        {awsEnginePostgreSQL, "", rdsEnginePostgreSQL},

	rdsEngineMariaDB: {awsEngineMariaDB, "", rdsEngineMariaDB},
	"maria":          {awsEngineMariaDB, "", rdsEngineMariaDB},

	rdsEngineOracle:  {awsEngineOracle, "", rdsEngineOracle},
	"oracle-se":      {awsEngineOracle, "", rdsEngineOracle},
	"oracle-se1":     {awsEngineOracle, "", rdsEngineOracle},
	"oracle-ee":      {awsEngineOracle, rdsEditionEnterprise, rdsEngineOracle},
	"oracle-ee-cdb":  {awsEngineOracle, rdsEditionEnterprise, rdsEngineOracle},
	"oracle-se2":     {awsEngineOracle, "Standard Two", rdsEngineOracle},
	"oracle-se2-cdb": {awsEngineOracle, "Standard Two", rdsEngineOracle},

	rdsEngineSQLServer: {awsEngineSQLServer, "", rdsEngineSQLServer},
	"sql-server":       {awsEngineSQLServer, "", rdsEngineSQLServer},
	"sqlserver-ee":     {awsEngineSQLServer, rdsEditionEnterprise, rdsEngineSQLServer},
	"sqlserver-se":     {awsEngineSQLServer, rdsEditionStandard, rdsEngineSQLServer},
	"sqlserver-ex":     {awsEngineSQLServer, "Express", rdsEngineSQLServer},
	"sqlserver-web":    {awsEngineSQLServer, "Web", rdsEngineSQLServer},
	"sqlserver-dev-ee": {awsEngineSQLServer, "Enterprise Developer", rdsEngineSQLServer},

	"db2-se": {awsEngineDB2, rdsEditionStandard, rdsEngineDB2},
	"db2-ae": {awsEngineDB2, "Advanced", rdsEngineDB2},
	"db2-ce": {awsEngineDB2, "Community", rdsEngineDB2},
}

// rdsUnpricedEngineFamilies are engine values the plugin recognizes by name
// but does not price on their own. Aurora is priced as MySQL for cost (the
// MySQL fallback) and skipped by recommendations.
var rdsUnpricedEngineFamilies = map[string]string{
	"aurora":                  rdsEngineAuroraMySQL,
	rdsEngineAuroraMySQL:      rdsEngineAuroraMySQL,
	rdsEngineAuroraPostgreSQL: rdsEngineAuroraPostgreSQL,
}

// rdsEngine is the engine an RDS request is priced as.
type rdsEngine struct {
	// priceList is the Price List databaseEngine name used as the index key,
	// for example "PostgreSQL".
	priceList string
	// edition is the Price List databaseEdition the engine value names, or ""
	// when the value names no edition ("oracle", "mysql").
	edition string
	// family is the lower-case engine family reported in recommendation
	// output, for example "sqlserver". For an unrecognized value it is the
	// value itself.
	family string
	// input is the lowercased engine input, empty when none was sent.
	input string
	// defaulted is true when the input was absent or not recognized, so MySQL
	// is priced instead.
	defaulted bool
}

// resolveRDSEngine maps the engine input ("engine", then the capitalized
// "Engine") to the Price List engine and edition. GetProjectedCost,
// GetActualCost, GetPricingSpec, and recommendations all use it, so they look
// up the same index key. An absent or unrecognized engine is priced as MySQL.
func resolveRDSEngine(tags map[string]string) rdsEngine {
	return resolveRDSEngineValue(firstTag(tags, "engine", "Engine"))
}

// resolveRDSEngineValue is resolveRDSEngine for a raw engine value.
func resolveRDSEngineValue(raw string) rdsEngine {
	input := strings.ToLower(strings.TrimSpace(raw))
	if spec, ok := rdsEngineTable[input]; ok {
		return rdsEngine{
			priceList: spec.priceList,
			edition:   spec.edition,
			family:    spec.family,
			input:     input,
			defaulted: false,
		}
	}
	family := input
	if f, ok := rdsUnpricedEngineFamilies[input]; ok {
		family = f
	}
	if input == "" {
		family = rdsEngineMySQL
	}
	return rdsEngine{priceList: awsEngineMySQL, edition: "", family: family, input: input, defaulted: true}
}

// unsupported reports whether an engine was sent that the plugin does not
// price, as opposed to no engine at all.
func (e rdsEngine) unsupported() bool {
	return e.defaulted && e.input != ""
}

// licensed reports whether the engine sells more than one license model
// (Oracle, SQL Server, Db2), so billing_detail names the model used.
func (e rdsEngine) licensed() bool {
	switch e.priceList {
	case awsEngineOracle, awsEngineSQLServer, awsEngineDB2:
		return true
	}
	return false
}

// rdsEngineDisplayName names the priced engine, edition, and Multi-AZ
// deployment for billing detail, for example "Oracle Standard Two Multi-AZ" or
// "MySQL". A Single-AZ deployment is not named.
func rdsEngineDisplayName(priceList, edition string, multiAZ bool) string {
	name := priceList
	if edition != "" {
		name += " " + edition
	}
	if multiAZ {
		name += " Multi-AZ"
	}
	return name
}

// rdsPricingUnavailable is the PricingUnavailableError for an RDS class with
// no price for the requested engine, edition, license model, and deployment.
// The detail names the engine, edition, declared model, and Multi-AZ when one
// was requested, so the user can see what was looked up.
func rdsPricingUnavailable(
	instanceType string, engine rdsEngine, license rdsLicenseModel, multiAZ bool,
) *PricingUnavailableError {
	subject := "RDS instance type"
	if engine.edition != "" || license.filter != "" || multiAZ {
		subject = "RDS " + rdsEngineDisplayName(engine.priceList, engine.edition, multiAZ)
		if license.filter != "" {
			subject += " (license model " + license.declared + ")"
		}
		subject += " instance type"
	}
	return &PricingUnavailableError{
		Service:       "RDS",
		SKU:           instanceType,
		BillingDetail: fmt.Sprintf(PricingNotFoundTemplate, subject, instanceType),
	}
}
