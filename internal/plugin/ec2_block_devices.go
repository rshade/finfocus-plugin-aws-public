package plugin

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/rs/zerolog"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	blockDeviceMappingsKey = "blockDeviceMappings"
	rootVolumeLabel        = "root volume"
)

// instanceVolume is one EBS volume priced with an EC2 instance: the classic
// rootBlockDevice, or an EBS entry of an aws-native blockDeviceMappings list.
type instanceVolume struct {
	RootVolumeInfo

	label string
	root  bool
}

// instanceVolumes returns the EBS volumes billed with an instance. Attributes
// are read before tags; tags is nil where a path has none (EstimateCost).
// Every EBS entry of blockDeviceMappings is priced, so no entry is guessed to
// be the root. Entries without an ebs block (instance store, noDevice) are
// included in the instance price or not created, and add nothing.
func instanceVolumes(attrs *structpb.Struct, tags map[string]string, logger zerolog.Logger) []instanceVolume {
	var volumes []instanceVolume
	root := ExtractRootVolumeFromStruct(attrs, logger)
	if !root.Present && tags != nil {
		root = ExtractRootVolumeFromTags(tags, logger)
	}
	if root.Present {
		volumes = append(volumes, instanceVolume{RootVolumeInfo: root, label: rootVolumeLabel, root: true})
	}

	mapped, found := blockDeviceVolumesFromStruct(attrs, logger)
	if !found && tags != nil {
		mapped = blockDeviceVolumesFromTags(tags, logger)
	}
	return append(volumes, mapped...)
}

// blockDeviceVolumesFromStruct reads the blockDeviceMappings attribute. It
// reports false when the attribute is absent, so the caller can try the tags.
func blockDeviceVolumesFromStruct(attrs *structpb.Struct, logger zerolog.Logger) ([]instanceVolume, bool) {
	list := attrs.GetFields()[blockDeviceMappingsKey].GetListValue()
	if list == nil {
		return nil, false
	}
	var volumes []instanceVolume
	for _, entry := range list.GetValues() {
		mapping := entry.GetStructValue()
		ebs := mapping.GetFields()["ebs"].GetStructValue()
		if ebs == nil {
			continue
		}
		volumeType, sizeGB := volumeFromStruct(ebs, blockDeviceMappingsKey+".ebs", logger)
		volumes = append(volumes, instanceVolume{
			RootVolumeInfo: volumeWithDefaults(volumeType, sizeGB),
			label:          blockDeviceLabel(mapping.GetFields()["deviceName"].GetStringValue()),
			root:           false,
		})
	}
	return volumes, true
}

// blockDeviceVolumesFromTags reads the flattened blockDeviceMappings.<n>.*
// tags core sends next to the attribute. The unindexed blockDeviceMappings
// tag is a lossy string and is never parsed.
func blockDeviceVolumesFromTags(tags map[string]string, logger zerolog.Logger) []instanceVolume {
	entries := make(map[int]map[string]string)
	for key, value := range tags {
		rest, ok := strings.CutPrefix(key, blockDeviceMappingsKey+".")
		if !ok {
			continue
		}
		indexText, field, ok := strings.Cut(rest, ".")
		if !ok {
			continue
		}
		index, err := strconv.Atoi(indexText)
		if err != nil {
			continue
		}
		if entries[index] == nil {
			entries[index] = make(map[string]string)
		}
		entries[index][field] = value
	}

	indexes := make([]int, 0, len(entries))
	for index := range entries {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)

	var volumes []instanceVolume
	for _, index := range indexes {
		volume, ok := blockDeviceVolumeFromTagEntry(entries[index], logger)
		if ok {
			volumes = append(volumes, volume)
		}
	}
	return volumes
}

// blockDeviceVolumeFromTagEntry builds the volume of one flattened mapping. It
// reports false for an entry with no ebs field.
func blockDeviceVolumeFromTagEntry(fields map[string]string, logger zerolog.Logger) (instanceVolume, bool) {
	hasEBS := false
	for field := range fields {
		if strings.HasPrefix(field, "ebs.") {
			hasEBS = true
			break
		}
	}
	if !hasEBS {
		var none instanceVolume
		return none, false
	}

	var sizeGB int
	if raw := fields["ebs.volumeSize"]; raw != "" {
		if size, ok := parsePositiveInt(raw); ok {
			sizeGB = size
		} else {
			logger.Warn().
				Str("field", blockDeviceMappingsKey+".ebs.volumeSize").
				Str("value", raw).
				Msg("invalid volume size value")
		}
	}
	return instanceVolume{
		RootVolumeInfo: volumeWithDefaults(fields["ebs.volumeType"], sizeGB),
		label:          blockDeviceLabel(fields["deviceName"]),
		root:           false,
	}, true
}

func blockDeviceLabel(deviceName string) string {
	if deviceName == "" {
		return "EBS volume"
	}
	return "volume " + deviceName
}

// priceInstanceVolumes returns the monthly EBS cost of the volumes and the
// billing detail suffix naming each one. A volume type with no rate is
// skipped and logged, as the root volume always was.
func (p *AWSPublicPlugin) priceInstanceVolumes(
	traceID, operation string,
	volumes []instanceVolume,
) (float64, string) {
	var total float64
	var detail strings.Builder
	for _, volume := range volumes {
		rate, found := p.pricing.EBSPricePerGBMonth(volume.VolumeType)
		if !found {
			p.traceLogger(traceID, operation).Warn().
				Str("volume_type", volume.VolumeType).
				Str("volume", volume.label).
				Msg("EBS volume type not found in pricing data, skipping its cost")
			continue
		}
		cost := rate * float64(volume.SizeGB)
		total += cost
		fmt.Fprintf(&detail, " + %dGB %s %s ($%.2f/mo)", volume.SizeGB, volume.VolumeType, volume.label, cost)
		p.traceLogger(traceID, operation).Debug().
			Str("volume_type", volume.VolumeType).
			Str("volume", volume.label).
			Int("size_gb", volume.SizeGB).
			Float64("volume_cost", cost).
			Msg("EBS volume cost included in EC2 estimate")
	}
	return total, detail.String()
}

// trackVolumeDefaults records each defaulted volume field once. The root keeps
// its root_volume_* names; mapped volumes share block_device_volume_*.
func trackVolumeDefaults(dt *DefaultsTracker, volumes []instanceVolume) {
	added := make(map[string]bool)
	add := func(name, value string) {
		if !added[name] {
			added[name] = true
			dt.Add(name, value, KindConfig)
		}
	}
	for _, volume := range volumes {
		prefix := "block_device_volume"
		if volume.root {
			prefix = "root_volume"
		}
		if volume.TypeDefaulted {
			add(prefix+"_type", defaultRootVolumeType)
		}
		if volume.SizeDefaulted {
			add(prefix+"_size", defaultRootVolumeSizeGBStr)
		}
	}
}
