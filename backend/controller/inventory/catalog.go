package inventory

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
)

// ProductCatalogItem represents a built-in vendor/product preset so admins can
// pick common network appliances, firewalls, switches, and OS/apps and get an
// accurate CPE 2.3 template + endoflife.date slug automatically.
type ProductCatalogItem struct {
	ID            string `json:"id"`
	Label         string `json:"label"`
	ComponentType string `json:"component_type"` // firmware | os | application | hardware
	CPEPart       string `json:"cpe_part"`       // o | a | h
	Vendor        string `json:"vendor"`
	Product       string `json:"product"`
	EOLSlug       string `json:"eol_slug"`
	SampleVersion string `json:"sample_version"`
	Category      string `json:"category"` // firewall | switch_router | server_os | web_app
}

var BuiltInCatalog = []ProductCatalogItem{
	// Firewalls & Security Appliances
	{
		ID:            "fortinet-fortios",
		Label:         "Fortinet FortiGate (FortiOS)",
		ComponentType: "firmware",
		CPEPart:       "o",
		Vendor:        "fortinet",
		Product:       "fortios",
		EOLSlug:       "fortios",
		SampleVersion: "7.2.4",
		Category:      "firewall",
	},
	{
		ID:            "paloalto-panos",
		Label:         "Palo Alto Networks PAN-OS",
		ComponentType: "firmware",
		CPEPart:       "o",
		Vendor:        "paloaltonetworks",
		Product:       "pan-os",
		EOLSlug:       "pan-os",
		SampleVersion: "11.0.2",
		Category:      "firewall",
	},
	{
		ID:            "cisco-asa",
		Label:         "Cisco ASA Software",
		ComponentType: "firmware",
		CPEPart:       "o",
		Vendor:        "cisco",
		Product:       "adaptive_security_appliance_software",
		EOLSlug:       "",
		SampleVersion: "9.16.4",
		Category:      "firewall",
	},
	{
		ID:            "cisco-ftd",
		Label:         "Cisco Firepower Threat Defense (FTD)",
		ComponentType: "firmware",
		CPEPart:       "a",
		Vendor:        "cisco",
		Product:       "firepower_threat_defense",
		EOLSlug:       "",
		SampleVersion: "7.2.5",
		Category:      "firewall",
	},
	{
		ID:            "sonicwall-sonicos",
		Label:         "SonicWall SonicOS",
		ComponentType: "firmware",
		CPEPart:       "o",
		Vendor:        "sonicwall",
		Product:       "sonicos",
		EOLSlug:       "",
		SampleVersion: "7.0.1",
		Category:      "firewall",
	},
	{
		ID:            "sophos-sfos",
		Label:         "Sophos Firewall (SFOS)",
		ComponentType: "firmware",
		CPEPart:       "o",
		Vendor:        "sophos",
		Product:       "sfos",
		EOLSlug:       "",
		SampleVersion: "19.5.3",
		Category:      "firewall",
	},
	// Switches & Routers
	{
		ID:            "dell-os10",
		Label:         "Dell SmartFabric OS10 (PowerSwitch)",
		ComponentType: "firmware",
		CPEPart:       "o",
		Vendor:        "dell",
		Product:       "smartfabric_os10",
		EOLSlug:       "",
		SampleVersion: "10.5.5.5",
		Category:      "switch_router",
	},
	{
		ID:            "dell-networking-os9",
		Label:         "Dell EMC Networking OS9",
		ComponentType: "firmware",
		CPEPart:       "o",
		Vendor:        "dell",
		Product:       "emc_networking_os",
		EOLSlug:       "",
		SampleVersion: "9.14.2.16",
		Category:      "switch_router",
	},
	{
		ID:            "cisco-ios-xe",
		Label:         "Cisco IOS XE",
		ComponentType: "firmware",
		CPEPart:       "o",
		Vendor:        "cisco",
		Product:       "ios_xe",
		EOLSlug:       "",
		SampleVersion: "17.9.4",
		Category:      "switch_router",
	},
	{
		ID:            "cisco-ios",
		Label:         "Cisco IOS",
		ComponentType: "firmware",
		CPEPart:       "o",
		Vendor:        "cisco",
		Product:       "ios",
		EOLSlug:       "",
		SampleVersion: "15.2.7",
		Category:      "switch_router",
	},
	{
		ID:            "cisco-nx-os",
		Label:         "Cisco NX-OS",
		ComponentType: "firmware",
		CPEPart:       "o",
		Vendor:        "cisco",
		Product:       "nx-os",
		EOLSlug:       "",
		SampleVersion: "10.2.3",
		Category:      "switch_router",
	},
	{
		ID:            "mikrotik-routeros",
		Label:         "MikroTik RouterOS",
		ComponentType: "firmware",
		CPEPart:       "o",
		Vendor:        "mikrotik",
		Product:       "routeros",
		EOLSlug:       "",
		SampleVersion: "7.11.2",
		Category:      "switch_router",
	},
	{
		ID:            "juniper-junos",
		Label:         "Juniper Junos OS",
		ComponentType: "firmware",
		CPEPart:       "o",
		Vendor:        "juniper",
		Product:       "junos",
		EOLSlug:       "",
		SampleVersion: "22.4",
		Category:      "switch_router",
	},
	{
		ID:            "aruba-arubaos",
		Label:         "HPE Aruba Networking ArubaOS",
		ComponentType: "firmware",
		CPEPart:       "o",
		Vendor:        "arubanetworks",
		Product:       "arubaos",
		EOLSlug:       "",
		SampleVersion: "8.10.0.7",
		Category:      "switch_router",
	},
	// Server & Endpoint Operating Systems
	{
		ID:            "canonical-ubuntu",
		Label:         "Ubuntu Linux",
		ComponentType: "os",
		CPEPart:       "o",
		Vendor:        "canonical",
		Product:       "ubuntu_linux",
		EOLSlug:       "ubuntu",
		SampleVersion: "22.04",
		Category:      "server_os",
	},
	{
		ID:            "debian-linux",
		Label:         "Debian GNU/Linux",
		ComponentType: "os",
		CPEPart:       "o",
		Vendor:        "debian",
		Product:       "debian_linux",
		EOLSlug:       "debian",
		SampleVersion: "11",
		Category:      "server_os",
	},
	{
		ID:            "redhat-rhel",
		Label:         "Red Hat Enterprise Linux (RHEL)",
		ComponentType: "os",
		CPEPart:       "o",
		Vendor:        "redhat",
		Product:       "enterprise_linux",
		EOLSlug:       "rhel",
		SampleVersion: "8.8",
		Category:      "server_os",
	},
	{
		ID:            "microsoft-windows-server",
		Label:         "Microsoft Windows Server",
		ComponentType: "os",
		CPEPart:       "o",
		Vendor:        "microsoft",
		Product:       "windows_server",
		EOLSlug:       "windows-server",
		SampleVersion: "2019",
		Category:      "server_os",
	},
	{
		ID:            "vmware-esxi",
		Label:         "VMware ESXi",
		ComponentType: "os",
		CPEPart:       "o",
		Vendor:        "vmware",
		Product:       "esxi",
		EOLSlug:       "esxi",
		SampleVersion: "7.0",
		Category:      "server_os",
	},
	// Infrastructure & Web Software
	{
		ID:            "f5-nginx",
		Label:         "NGINX Web Server",
		ComponentType: "application",
		CPEPart:       "a",
		Vendor:        "f5",
		Product:       "nginx",
		EOLSlug:       "nginx",
		SampleVersion: "1.18.0",
		Category:      "web_app",
	},
	{
		ID:            "apache-httpd",
		Label:         "Apache HTTP Server",
		ComponentType: "application",
		CPEPart:       "a",
		Vendor:        "apache",
		Product:       "http_server",
		EOLSlug:       "apache-http-server",
		SampleVersion: "2.4.49",
		Category:      "web_app",
	},
	{
		ID:            "openssl-openssl",
		Label:         "OpenSSL",
		ComponentType: "application",
		CPEPart:       "a",
		Vendor:        "openssl",
		Product:       "openssl",
		EOLSlug:       "openssl",
		SampleVersion: "1.1.1k",
		Category:      "web_app",
	},
	{
		ID:            "openbsd-openssh",
		Label:         "OpenSSH",
		ComponentType: "application",
		CPEPart:       "a",
		Vendor:        "openbsd",
		Product:       "openssh",
		EOLSlug:       "",
		SampleVersion: "8.9p1",
		Category:      "web_app",
	},
	{
		ID:            "postgresql-postgresql",
		Label:         "PostgreSQL Database",
		ComponentType: "application",
		CPEPart:       "a",
		Vendor:        "postgresql",
		Product:       "postgresql",
		EOLSlug:       "postgresql",
		SampleVersion: "14.5",
		Category:      "web_app",
	},
}

// FindCatalogItem resolves a catalog item by ID or by (vendor, product).
func FindCatalogItem(vendor, product string) *ProductCatalogItem {
	v := NormalizeCPEToken(vendor)
	p := NormalizeCPEToken(product)
	for i := range BuiltInCatalog {
		item := &BuiltInCatalog[i]
		if item.Vendor == v && item.Product == p {
			return item
		}
	}
	return nil
}

// ResolveEOLSlug returns an endoflife.date slug for the given vendor/product if known.
func ResolveEOLSlug(vendor, product, explicitSlug string) string {
	if s := strings.TrimSpace(explicitSlug); s != "" {
		return strings.ToLower(s)
	}
	if item := FindCatalogItem(vendor, product); item != nil && item.EOLSlug != "" {
		return item.EOLSlug
	}
	p := NormalizeCPEToken(product)
	fallbackMap := map[string]string{
		"fortios":            "fortios",
		"pan-os":             "pan-os",
		"pan_os":             "pan-os",
		"ubuntu":             "ubuntu",
		"ubuntu_linux":       "ubuntu",
		"debian":             "debian",
		"debian_linux":       "debian",
		"rhel":               "rhel",
		"enterprise_linux":   "rhel",
		"windows_server":     "windows-server",
		"esxi":               "esxi",
		"nginx":              "nginx",
		"http_server":        "apache-http-server",
		"apache":             "apache-http-server",
		"openssl":            "openssl",
		"postgresql":         "postgresql",
		"php":                "php",
		"nodejs":             "nodejs",
		"python":             "python",
		"tomcat":             "tomcat",
		"wordpress":          "wordpress",
		"drupal":             "drupal",
		"joomla":             "joomla",
	}
	return fallbackMap[p]
}

// NormalizeCPEToken converts a human vendor/product string into a lowercase
// CPE-safe identifier (spaces/slashes to underscores).
func NormalizeCPEToken(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "_")
	s = strings.ReplaceAll(s, "/", "_")
	return s
}

// BuildCPE23 constructs a standard CPE 2.3 URI from component type, vendor,
// product, and version.
func BuildCPE23(componentType, vendor, product, version string) string {
	part := "o"
	switch strings.ToLower(strings.TrimSpace(componentType)) {
	case "application", "app", "web_app":
		part = "a"
	case "hardware", "hw":
		part = "h"
	default:
		part = "o"
	}
	if item := FindCatalogItem(vendor, product); item != nil && item.CPEPart != "" {
		part = item.CPEPart
	}
	v := NormalizeCPEToken(vendor)
	if v == "" {
		v = "*"
	}
	p := NormalizeCPEToken(product)
	if p == "" {
		p = "*"
	}
	ver := strings.ToLower(strings.TrimSpace(version))
	if ver == "" {
		ver = "*"
	}
	return fmt.Sprintf("cpe:2.3:%s:%s:%s:%s:*:*:*:*:*:*:*", part, v, p, ver)
}

// ParseCPE extracts (componentType, vendor, product, version) from either a
// CPE 2.3 string (`cpe:2.3:o:vendor:product:version:...`) or a legacy CPE 2.2
// string (`cpe:/o:vendor:product:version`).
func ParseCPE(cpe string) (compType, vendor, product, version string, ok bool) {
	cpe = strings.TrimSpace(cpe)
	if strings.HasPrefix(cpe, "cpe:2.3:") {
		parts := strings.Split(cpe, ":")
		if len(parts) < 6 {
			return "", "", "", "", false
		}
		part := parts[2]
		vendor = parts[3]
		product = parts[4]
		version = parts[5]
		if version == "*" || version == "-" {
			version = ""
		}
		compType = partToComponentType(part)
		return compType, vendor, product, version, vendor != "" && product != ""
	}
	if strings.HasPrefix(cpe, "cpe:/") {
		trimmed := strings.TrimPrefix(cpe, "cpe:/")
		parts := strings.Split(trimmed, ":")
		if len(parts) < 3 {
			return "", "", "", "", false
		}
		part := parts[0]
		vendor = parts[1]
		product = parts[2]
		if len(parts) >= 4 {
			version = parts[3]
		}
		if version == "*" || version == "-" {
			version = ""
		}
		compType = partToComponentType(part)
		return compType, vendor, product, version, vendor != "" && product != ""
	}
	return "", "", "", "", false
}

func partToComponentType(part string) string {
	switch strings.ToLower(strings.TrimSpace(part)) {
	case "a":
		return "application"
	case "h":
		return "hardware"
	default:
		return "firmware"
	}
}

// MakeInventoryKey builds a deterministic unique key for (host_ip, vendor, product, component_type).
func MakeInventoryKey(hostIP, vendor, product, componentType string) string {
	raw := fmt.Sprintf("%s|%s|%s|%s",
		strings.ToLower(strings.TrimSpace(hostIP)),
		NormalizeCPEToken(vendor),
		NormalizeCPEToken(product),
		strings.ToLower(strings.TrimSpace(componentType)),
	)
	sum := sha1.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// ============================================================================
// Input & CPE 2.3 Strict Validation
// ============================================================================

var (
	cpeVendorProductRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	cpeVersionTokenRe  = regexp.MustCompile(`^(\*|-|[a-zA-Z0-9][a-zA-Z0-9._+-]{0,63})$`)
	cpeAttrTokenRe     = regexp.MustCompile(`^(\*|-|[a-zA-Z0-9._+-]{1,64})$`)
	inputVersionRe     = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._()+:-]{0,63}$`)
	safeTextControlRe  = regexp.MustCompile(`[\x00-\x08\x0B\x0C\x0E-\x1F\x7F]`)
	htmlTagCharRe      = regexp.MustCompile(`[<>]`)
)

// ValidateHostIP checks that ip is either empty (Global Watchlist item) or a
// valid IPv4 / IPv6 address.
func ValidateHostIP(ip string) error {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return nil
	}
	if net.ParseIP(ip) == nil {
		return fmt.Errorf("invalid host_ip %q — must be a valid IPv4 or IPv6 address (or leave blank for Global Watchlist)", ip)
	}
	return nil
}

// ValidateComponentType checks that component_type is one of the 4 allowed values.
func ValidateComponentType(ct string) error {
	switch strings.ToLower(strings.TrimSpace(ct)) {
	case "firmware", "os", "application", "hardware":
		return nil
	default:
		return fmt.Errorf("invalid component_type %q — must be one of: firmware, os, application, hardware", ct)
	}
}

// ValidateVendorOrProduct checks a normalized CPE vendor or product identifier.
func ValidateVendorOrProduct(field, val string) error {
	norm := NormalizeCPEToken(val)
	if norm == "" {
		return fmt.Errorf("%s is required", field)
	}
	if norm == "*" || norm == "-" {
		return fmt.Errorf("%s cannot be a wildcard (* or -)", field)
	}
	if !cpeVendorProductRe.MatchString(norm) {
		return fmt.Errorf("invalid %s %q — only lowercase letters, numbers, underscores (_), hyphens (-), and dots (.) are allowed (max 64 chars)", field, val)
	}
	return nil
}

// ValidateVersion checks that a firmware/software version string is non-empty
// and contains only safe version characters.
func ValidateVersion(field, ver string) error {
	ver = strings.TrimSpace(ver)
	if ver == "" {
		return fmt.Errorf("%s is required", field)
	}
	if !inputVersionRe.MatchString(ver) {
		return fmt.Errorf("invalid %s %q — must start with a letter/number and contain only letters, digits, dots (.), hyphens (-), underscores (_), or plus (+)", field, ver)
	}
	return nil
}

// ValidateSafeField checks optional text metadata fields (device_name,
// hardware_model, serial_number, hostname, notes) for length and forbids
// control characters or HTML angle brackets (< >).
func ValidateSafeField(field, val string, maxLen int) error {
	val = strings.TrimSpace(val)
	if val == "" {
		return nil
	}
	if len(val) > maxLen {
		return fmt.Errorf("%s exceeds maximum length of %d characters", field, maxLen)
	}
	if safeTextControlRe.MatchString(val) || htmlTagCharRe.MatchString(val) {
		return fmt.Errorf("%s contains disallowed characters (< > or control characters)", field)
	}
	return nil
}

// ValidateAndNormalizeCPE23 validates a CPE 2.3 formatted string
// (`cpe:2.3:<part>:<vendor>:<product>:<version>:...`), auto-padding trailing
// `:*` attributes up to 13 colon-separated fields if the caller supplied 6..12
// fields, and returns the canonical lowercase 13-field CPE 2.3 URI.
func ValidateAndNormalizeCPE23(raw string) (string, error) {
	cpe := strings.ToLower(strings.TrimSpace(raw))
	if cpe == "" {
		return "", fmt.Errorf("cpe23_uri cannot be empty")
	}
	if strings.ContainsAny(cpe, " \t\r\n") {
		return "", fmt.Errorf("invalid cpe23_uri — whitespace is not allowed in CPE 2.3 URI")
	}
	if !strings.HasPrefix(cpe, "cpe:2.3:") {
		return "", fmt.Errorf("invalid cpe23_uri — must start with \"cpe:2.3:\"")
	}

	parts := strings.Split(cpe, ":")
	if len(parts) < 6 || len(parts) > 13 {
		return "", fmt.Errorf("invalid cpe23_uri — expected 13 colon-separated fields (cpe:2.3:part:vendor:product:version:...), got %d", len(parts))
	}
	for len(parts) < 13 {
		parts = append(parts, "*")
	}

	part := parts[2]
	if part != "a" && part != "o" && part != "h" {
		return "", fmt.Errorf("invalid CPE part %q — must be 'o' (OS/Firmware), 'a' (Application), or 'h' (Hardware)", part)
	}

	vendor := parts[3]
	if !cpeVendorProductRe.MatchString(vendor) {
		return "", fmt.Errorf("invalid CPE vendor %q — must contain only [a-z0-9._-] and cannot be '*'", vendor)
	}

	product := parts[4]
	if !cpeVendorProductRe.MatchString(product) {
		return "", fmt.Errorf("invalid CPE product %q — must contain only [a-z0-9._-] and cannot be '*'", product)
	}

	version := parts[5]
	if !cpeVersionTokenRe.MatchString(version) {
		return "", fmt.Errorf("invalid CPE version %q — must contain only [a-z0-9._+-] or '*'", version)
	}

	for i := 6; i < 13; i++ {
		if !cpeAttrTokenRe.MatchString(parts[i]) {
			return "", fmt.Errorf("invalid CPE attribute %q at position %d — only [a-z0-9._+-], '*', or '-' allowed", parts[i], i+1)
		}
	}

	return strings.Join(parts, ":"), nil
}

// ============================================================================
// Semantic Version Comparison & Range Matching
// ============================================================================

var versionSegmentRe = regexp.MustCompile(`\d+|[a-zA-Z]+`)

// CompareVersions compares two firmware/software version strings (e.g. "7.2.4"
// vs "7.2.10", "10.5.5.5" vs "10.5.6.0", "1.1.1k" vs "1.1.1n").
// Returns -1 if a < b, 0 if a == b, +1 if a > b.
func CompareVersions(a, b string) int {
	a = cleanVersionString(a)
	b = cleanVersionString(b)
	if a == b {
		return 0
	}
	if a == "" {
		return -1
	}
	if b == "" {
		return 1
	}

	segsA := versionSegmentRe.FindAllString(a, -1)
	segsB := versionSegmentRe.FindAllString(b, -1)
	maxLen := len(segsA)
	if len(segsB) > maxLen {
		maxLen = len(segsB)
	}

	for i := 0; i < maxLen; i++ {
		var sa, sb string
		if i < len(segsA) {
			sa = segsA[i]
		} else {
			sa = "0"
		}
		if i < len(segsB) {
			sb = segsB[i]
		} else {
			sb = "0"
		}

		na, errA := strconv.Atoi(sa)
		nb, errB := strconv.Atoi(sb)
		switch {
		case errA == nil && errB == nil:
			if na < nb {
				return -1
			}
			if na > nb {
				return 1
			}
		default:
			cmp := strings.Compare(strings.ToLower(sa), strings.ToLower(sb))
			if cmp < 0 {
				return -1
			}
			if cmp > 0 {
				return 1
			}
		}
	}
	return 0
}

func cleanVersionString(v string) string {
	v = strings.TrimSpace(strings.ToLower(v))
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "ver")
	v = strings.TrimSpace(v)
	return v
}

// VersionInRange checks whether version v falls inside the NVD CPE match bounds.
// If a bound is empty, it is treated as unbounded on that side.
// If all 4 bounds are empty, exactVersion from the CPE URI criteria is checked.
func VersionInRange(v, exactVersion, startIncl, startExcl, endIncl, endExcl string) bool {
	v = cleanVersionString(v)
	if v == "" || v == "*" {
		return false
	}

	hasBounds := startIncl != "" || startExcl != "" || endIncl != "" || endExcl != ""
	if !hasBounds {
		exact := cleanVersionString(exactVersion)
		if exact == "" || exact == "*" || exact == "-" {
			// Unbounded CPE criteria without version bounds: avoid matching every
			// version blindly unless there is an explicit exact version or prefix.
			return false
		}
		return CompareVersions(v, exact) == 0
	}

	// Ensure major branch compatibility when start bound is absent: e.g. if
	// endExcluding is "7.2.5" and startIncluding is empty, only match the "7.2.x"
	// or "7.x" train rather than matching version "6.0.1" from a different train.
	if startIncl == "" && startExcl == "" {
		ref := endExcl
		if ref == "" {
			ref = endIncl
		}
		if !sameMajorBranch(v, ref) {
			return false
		}
	}

	if startIncl != "" && CompareVersions(v, startIncl) < 0 {
		return false
	}
	if startExcl != "" && CompareVersions(v, startExcl) <= 0 {
		return false
	}
	if endIncl != "" && CompareVersions(v, endIncl) > 0 {
		return false
	}
	if endExcl != "" && CompareVersions(v, endExcl) >= 0 {
		return false
	}
	return true
}

func sameMajorBranch(v, ref string) bool {
	segsV := versionSegmentRe.FindAllString(cleanVersionString(v), -1)
	segsR := versionSegmentRe.FindAllString(cleanVersionString(ref), -1)
	if len(segsV) == 0 || len(segsR) == 0 {
		return true
	}
	return segsV[0] == segsR[0]
}
