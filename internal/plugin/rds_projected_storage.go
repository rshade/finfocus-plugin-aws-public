package plugin

import (
	"fmt"
	"strings"
)

type rdsProjectedStorage struct {
	kind              string
	sizeGB            int
	rate              float64
	kindDefaulted     bool
	sizeDefaulted     bool
	provisionedAurora bool
	multiAZ           bool
}

// rdsProjectedStorage resolves the storage type, size, and rate. It returns
// false when the volume type has no Multi-AZ rate, so the caller never prices
// Multi-AZ storage at $0 or at the Single-AZ rate.
func (p *AWSPublicPlugin) rdsProjectedStorage(
	traceID string, tags map[string]string, aurora, multiAZ bool,
) (rdsProjectedStorage, bool) {
	if aurora {
		// Aurora storage is billed separately at the cluster level.
		var storage rdsProjectedStorage
		storage.provisionedAurora = true
		return storage, true
	}
	storageType := strings.ToLower(firstTag(tags, rdsTagStorageType, rdsTagStorageTypeLegacy))
	storageDefaulted := false
	if !validRDSStorageTypes[storageType] {
		storageType = defaultRDSStorage
		storageDefaulted = true
	}

	storageSizeGB := defaultRDSSizeGB
	sizeDefaulted := true
	sizeStr := firstTag(tags, rdsTagStorageSize, rdsTagStorageSizeLegacy)
	if size, ok := parsePositiveInt(sizeStr); ok {
		storageSizeGB = size
		sizeDefaulted = false
	} else if sizeStr != "" {
		p.traceLogger(traceID, "GetProjectedCost").Warn().
			Str("field", "rds_storage_size").
			Str("value", sizeStr).
			Msg("invalid RDS storage size, defaulting to 20GB")
	}

	rate, found := p.pricing.RDSStoragePricePerGBMonth(storageType, multiAZ)
	return rdsProjectedStorage{
		kind: storageType, sizeGB: storageSizeGB, rate: rate,
		kindDefaulted: storageDefaulted, sizeDefaulted: sizeDefaulted, provisionedAurora: false,
		multiAZ: multiAZ,
	}, found || !multiAZ
}

func (s rdsProjectedStorage) billing(
	instanceType string, engine rdsEngine, edition string, licenseDetail rdsLicenseDetail,
) (string, DefaultsTracker) {
	var billingDetail string
	defaultNotes := []string{}
	if engine.defaulted {
		defaultNotes = append(defaultNotes, "engine defaulted to MySQL")
	}
	defaultNotes = append(defaultNotes, licenseDetail.notes()...)
	if s.kindDefaulted {
		defaultNotes = append(defaultNotes, "storage type defaulted")
	}
	if s.sizeDefaulted {
		defaultNotes = append(defaultNotes, "size defaulted to 20GB")
	}

	engineName := rdsEngineDisplayName(engine.priceList, edition, s.multiAZ) + licenseDetail.engineSuffix
	billingDetail = fmt.Sprintf("RDS %s %s, 730 hrs/month + %dGB %s storage%s",
		instanceType, engineName, s.sizeGB, s.kind, licenseDetail.charge)
	if s.provisionedAurora {
		billingDetail = fmt.Sprintf("%s %s, 730 hrs/month (provisioned compute only, excludes cluster storage and I/O)",
			engineName, instanceType)
	}
	if len(defaultNotes) > 0 {
		billingDetail += " (" + strings.Join(defaultNotes, ", ") + ")"
	}

	// Track defaults for metadata enrichment
	var dt DefaultsTracker
	if engine.defaulted {
		dt.Add("engine", defaultRDSEngine, KindConfig)
	}
	licenseDetail.recordDefault(&dt)
	if s.kindDefaulted {
		dt.Add("storage_type", defaultRDSStorage, KindConfig)
	}
	if s.sizeDefaulted {
		dt.Add("storage_size", defaultRDSSizeStr, KindConfig)
	}
	return billingDetail, dt
}
