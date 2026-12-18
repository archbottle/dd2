package detector

import (
	"github.com/archbottle/dd2/pkg/common"
	"regexp"
	"strconv"
	"strings"
)

func fragment(pattern string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)` + `(?:^|[^A-Z_-])(?:` + pattern + `)`)
}

var (
	vrFragment      = fragment(`Android( [.0-9]+)?; Mobile VR;| VR `)
	chromeFragment  = fragment(`Chrome/`)
	phoneFragment   = fragment(`Mobile|eliboM`)
	padFragment     = fragment(`Pad/APad`)
	tabletFragment  = fragment(`Android( [.0-9]+)?; Tablet;|Tablet|Opera Tablet|.*-tablet$`)
	androidPhone    = fragment(`Android( [.0-9]+)?; Mobile;|.*-mobile$`)
	touchFragment   = fragment(`Touch`)
	puffinFragment  = fragment(`Puffin/\d+[.\d]+(?:[LMW]D|[AIFLW]P|[AILW]T)`)
	operaTV         = fragment(`Opera TV Store| OMI/`)
	tvFragment      = fragment(`Andr0id|(?:Android(?: UHD)?|Google) TV|\(lite\) TV|BRAVIA|Firebolt| TV$`)
	smartTV         = fragment(`SmartTV|Tizen.+ TV .+$|\(TV;`)
	desktopFragment = fragment(`Desktop(?: (x(?:32|64)|WOW64))?;`)
)

// applyHeuristics follows DeviceDetector::parseDevice after the first matching parser.
// Keep overrides in order: e.g. a TV can advertise itself as Android Mobile.
func (d *DeviceDetector) applyHeuristics(r *ParseResult, ua string, scan *common.Scan) {
	if r.clientHints != nil && r.model == "" {
		r.model = r.clientHints.GetModel()
	}
	if r.brand == "" {
		r.brand = d.vendor.NewParser(ua).ParseWithScan(scan)["brand"]
	}
	var os, family, version string
	if r.os != nil {
		os, family, version = r.os.Name, r.os.Family, r.os.Version
	}
	switch os {
	case "iPadOS", "tvOS", "watchOS", "iOS", "Mac":
		if r.brand == "" {
			r.brand = "Apple"
		}
	default:
		if r.brand == "Apple" {
			r.device, r.brand, r.model = DeviceTypeUnknown, "", ""
		}
	}
	lower := scan.Lower(ua)
	if r.device == DeviceTypeUnknown && strings.Contains(lower, "vr") && vrFragment.MatchString(ua) {
		r.device = DeviceTypeWearable
	}
	if r.device == DeviceTypeUnknown && family == "Android" && chromeFragment.MatchString(ua) {
		r.device = DeviceTypeTablet
		if phoneFragment.MatchString(ua) {
			r.device = DeviceTypeSmartphone
		}
	}
	if r.device == DeviceTypeSmartphone && strings.Contains(lower, "pad/apad") && padFragment.MatchString(ua) {
		r.device = DeviceTypeTablet
	}
	if r.device == DeviceTypeUnknown {
		major, _, _ := strings.Cut(version, ".")
		v, _ := strconv.Atoi(major)
		switch {
		case strings.Contains(lower, "tablet") && tabletFragment.MatchString(strings.ReplaceAll(lower, "tablet pc", "pc")):
			r.device = DeviceTypeTablet
		case strings.Contains(lower, "mobile") && androidPhone.MatchString(ua):
			r.device = DeviceTypeSmartphone
		case os == "Android" && version != "" && (v < 2 || version == "2"):
			r.device = DeviceTypeSmartphone
		case os == "Android" && (strings.HasPrefix(version, "3.") || version == "4"):
			r.device = DeviceTypeTablet
		case os == "Java ME":
			r.device = DeviceTypeFeaturePhone
		case (os == "Windows RT" || os == "Windows" && v >= 8) && touchFragment.MatchString(ua):
			r.device = DeviceTypeTablet
		case strings.Contains(lower, "puffin/"):
			if m := puffinFragment.FindString(lower); m != "" {
				switch m[len(m)-1] {
				case 'd':
					r.device = DeviceTypeDesktop
				case 'p':
					r.device = DeviceTypeSmartphone
				case 't':
					r.device = DeviceTypeTablet
				}
			}
		}
	}
	if r.device == DeviceTypeFeaturePhone && family == "Android" {
		r.device = DeviceTypeSmartphone
	}
	if os == "KaiOS" {
		r.device = DeviceTypeFeaturePhone
	}
	if os == "Coolita OS" {
		r.device, r.brand = DeviceTypeTV, "coocaa"
	}
	if (strings.Contains(lower, "opera tv") || strings.Contains(lower, " omi/")) && operaTV.MatchString(ua) {
		r.device = DeviceTypeTV
	}
	if r.device != DeviceTypeTV && r.device != DeviceTypePeripheral && (strings.Contains(lower, " tv") || strings.Contains(lower, "andr0id") || strings.Contains(lower, "bravia") || strings.Contains(lower, "firebolt")) && tvFragment.MatchString(ua) {
		r.device = DeviceTypeTV
	}
	if r.device == DeviceTypeUnknown && smartTV.MatchString(ua) {
		r.device = DeviceTypeTV
	}
	if r.client != nil {
		switch r.client.Name {
		case "Kylo", "Espial TV Browser", "LUJO TV Browser", "LogicUI TV Browser", "Open TV Browser", "Seraphic Sraf", "Opera Devices", "Crow Browser", "Vewd Browser", "TiviMate", "Quick Search TV", "QJY TV Browser", "TV Bro", "Redline":
			r.device = DeviceTypeTV
		}
	}
	if strings.Contains(ua, "Desktop") && desktopFragment.MatchString(ua) || r.device == DeviceTypeUnknown && r.IsDesktop() {
		r.device = DeviceTypeDesktop
	}
}
