package inventory

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Tawunchai/openvas/controller/line"
	"github.com/Tawunchai/openvas/controller/risk"
	"github.com/Tawunchai/openvas/entity"
	"gorm.io/gorm"
)

const (
	cpeCacheTTL      = 7 * 24 * time.Hour
	eolCacheTTL      = 24 * time.Hour
	nvdQueryEndpoint = "https://services.nvd.nist.gov/rest/json/cves/2.0"
)

var (
	nvdQueryMu   sync.Mutex
	nvdLastQuery time.Time
	httpClient   = &http.Client{Timeout: 18 * time.Second}
	majorMinorRe = regexp.MustCompile(`^(\d+\.\d+)`)
	majorRe      = regexp.MustCompile(`^(\d+)`)
)

// cachedNVDCVEItem stores the version-range rules extracted from NVD API v2
// for a single CVE affecting a given (vendor, product).
type cachedNVDCVEItem struct {
	CVEID       string             `json:"cve_id"`
	Description string             `json:"description"`
	CVSSScore   float64            `json:"cvss_score"`
	Ranges      []cachedCPERange   `json:"ranges"`
}

type cachedCPERange struct {
	ExactVersion          string `json:"exact_version,omitempty"`
	VersionStartIncluding string `json:"version_start_including,omitempty"`
	VersionStartExcluding string `json:"version_start_excluding,omitempty"`
	VersionEndIncluding   string `json:"version_end_including,omitempty"`
	VersionEndExcluding   string `json:"version_end_excluding,omitempty"`
}

// EvaluateInventoryItem runs the full Hybrid Vulnerability & EOL Matching
// Engine on a single AppDeviceInventory record, updates its summary fields and
// child AppInventoryVulnerability rows, reconciles Closed-Loop Remediation
// items (auto-opening Immediate/Critical items and auto-verifying-closed any
// previously open remediation items that the current firmware version has fixed),
// and sends LINE notifications if new Immediate/KEV or SLA-breach conditions arise.
func EvaluateInventoryItem(db *gorm.DB, item *entity.AppDeviceInventory, oldVersion string) error {
	if db == nil || item == nil {
		return nil
	}

	now := time.Now()
	item.Vendor = NormalizeCPEToken(item.Vendor)
	item.Product = NormalizeCPEToken(item.Product)
	if item.ComponentType == "" {
		item.ComponentType = "firmware"
	}
	if item.CPE23URI == "" || oldVersion != "" {
		item.CPE23URI = BuildCPE23(item.ComponentType, item.Vendor, item.Product, item.Version)
	}
	item.EOLSlug = ResolveEOLSlug(item.Vendor, item.Product, item.EOLSlug)

	// 1. Check End-of-Life (endoflife.date cache + manual EOLDate fallback)
	evaluateEOLStatus(db, item)

	// 2. Gather candidate CVEs from 3 hybrid sources:
	//    (a) OpenVAS scan findings on this HostIP (if HostIP is present)
	//    (b) Local CISA KEV catalog + local NVD cache matching vendor/product
	//    (c) NVD CPE/CVE API v2 cached per (vendor, product)
	matchedMap := map[string]*entity.AppInventoryVulnerability{}

	collectOpenVASHostMatches(db, item, matchedMap)
	collectLocalKEVAndNVDMatches(db, item, matchedMap)
	collectNVDCPEVersionMatches(db, item, matchedMap)

	// 3. Enrich all matched CVEs with EPSS, KEV, Exploit Intel, and Asset Criticality
	cveIDs := make([]string, 0, len(matchedMap))
	for cve := range matchedMap {
		cveIDs = append(cveIDs, cve)
	}

	epssMap := risk.GetOrFetchEPSS(cveIDs)
	kevMap := loadKEVMap(db, cveIDs)
	exploitMap := loadExploitMap(db, cveIDs)
	critScore := loadHostCriticalityScore(db, item.HostIP)

	// 4. Compute composite risk score, urgency tier, SLA due date, and target fix version
	vulns := make([]entity.AppInventoryVulnerability, 0, len(matchedMap))
	maxCVSS := 0.0
	maxEPSS := 0.0
	maxRisk := 0.0
	critCount := 0
	highCount := 0
	kevCount := 0
	exploitCount := 0
	highestTier := entity.UrgencyCompliant
	var earliestDue *time.Time
	bestFixVer := item.LatestCycleVersion

	for _, v := range matchedMap {
		if ep, ok := epssMap[v.CVEID]; ok {
			v.EPSSScore = ep.EPSSScore
		}
		var kevDue *time.Time
		if kv, ok := kevMap[v.CVEID]; ok {
			v.IsKEV = true
			if strings.EqualFold(strings.TrimSpace(kv.KnownRansomwareCampaignUse), "Known") {
				v.IsRansomware = true
			}
			if v.VulnName == "" || v.VulnName == v.CVEID {
				v.VulnName = kv.VulnerabilityName
			}
			if v.Solution == "" && kv.RequiredAction != "" {
				v.Solution = kv.RequiredAction
			}
			kevDue = kv.DueDate
		}
		if ex, ok := exploitMap[v.CVEID]; ok {
			if ex.HasExploitDB || ex.HasMetasploit || ex.HasPoC {
				v.HasExploit = true
			}
			v.MaturityScore = ex.MaturityScore
		}
		if v.CVSSScore <= 0 {
			if v.IsKEV {
				v.CVSSScore = 8.8
			} else {
				v.CVSSScore = 7.5
			}
		}
		v.SeverityLabel = severityLabelForCVSS(v.CVSSScore)

		// Base composite risk score (0-100) + weaponization/EOL boost
		score := risk.CalcRiskScore(v.CVSSScore, v.EPSSScore, v.IsKEV, v.IsRansomware, critScore)
		if v.HasExploit {
			score += 8.0
		}
		if item.IsEOL {
			score += 5.0
		}
		if score > 100 {
			score = 100
		}
		v.CompositeRiskScore = score

		tier, slaDays, due := computePatchUrgency(item.CreatedAt, now, v.CVSSScore, score, v.IsKEV, v.IsRansomware, v.HasExploit, item.IsEOL, critScore, kevDue)
		v.UrgencyTier = tier
		v.SLADays = slaDays
		v.DueDate = due

		if v.FixedVersion != "" && (bestFixVer == "" || CompareVersions(v.FixedVersion, bestFixVer) > 0) {
			bestFixVer = v.FixedVersion
		}
		if v.Solution == "" {
			if v.FixedVersion != "" {
				v.Solution = fmt.Sprintf("Upgrade %s %s firmware/software from %s to %s or later.", item.Vendor, item.Product, item.Version, v.FixedVersion)
			} else {
				v.Solution = fmt.Sprintf("Apply the latest vendor security patch for %s %s (%s).", item.Vendor, item.Product, v.CVEID)
			}
		}

		if v.CVSSScore >= 9.0 {
			critCount++
		} else if v.CVSSScore >= 7.0 {
			highCount++
		}
		if v.IsKEV {
			kevCount++
		}
		if v.HasExploit {
			exploitCount++
		}
		if v.CVSSScore > maxCVSS {
			maxCVSS = v.CVSSScore
		}
		if v.EPSSScore > maxEPSS {
			maxEPSS = v.EPSSScore
		}
		if score > maxRisk {
			maxRisk = score
		}
		if compareUrgencyRank(tier, highestTier) > 0 {
			highestTier = tier
		}
		if due != nil && (earliestDue == nil || due.Before(*earliestDue)) {
			d := *due
			earliestDue = &d
		}

		vulns = append(vulns, *v)
	}

	// If no CVEs matched, check if the firmware itself is End-of-Life
	if len(vulns) == 0 && item.IsEOL {
		highestTier = entity.UrgencyNormal
		d := now.AddDate(0, 0, 90)
		earliestDue = &d
		if maxRisk < 45 {
			maxRisk = 45
		}
	}

	sort.Slice(vulns, func(i, j int) bool {
		ri := urgencyRank(vulns[i].UrgencyTier)
		rj := urgencyRank(vulns[j].UrgencyTier)
		if ri != rj {
			return ri > rj
		}
		return vulns[i].CompositeRiskScore > vulns[j].CompositeRiskScore
	})

	// Determine compliance status
	compStatus := "compliant"
	switch highestTier {
	case entity.UrgencyImmediate, entity.UrgencyCritical:
		compStatus = "non_compliant"
	case entity.UrgencyHigh:
		compStatus = "warning"
		if earliestDue != nil && now.After(*earliestDue) {
			compStatus = "non_compliant"
		}
	case entity.UrgencyNormal:
		if item.IsEOL {
			compStatus = "warning"
		}
	}

	item.VulnCount = len(vulns)
	item.CriticalCount = critCount
	item.HighCount = highCount
	item.KEVCount = kevCount
	item.ExploitCount = exploitCount
	item.MaxCVSS = maxCVSS
	item.MaxEPSS = maxEPSS
	item.MaxRiskScore = maxRisk
	item.PatchUrgency = highestTier
	item.PatchDueDate = earliestDue
	item.ComplianceStatus = compStatus
	item.LastCheckedAt = now
	if bestFixVer != "" && (item.TargetFixVersion == "" || CompareVersions(bestFixVer, item.Version) > 0) {
		item.TargetFixVersion = bestFixVer
	}
	if highestTier == entity.UrgencyCompliant && CompareVersions(item.Version, item.TargetFixVersion) >= 0 {
		item.TargetFixVersion = ""
	}

	if err := db.Save(item).Error; err != nil {
		return err
	}

	// 5. Reconcile Closed-Loop Remediation (auto-open Immediate/Critical & auto-verify fixed CVEs)
	reconcileInventoryRemediations(db, item, vulns, oldVersion, now)

	// 6. Replace child AppInventoryVulnerability rows for this inventory item
	db.Where("inventory_id = ?", item.ID).Delete(&entity.AppInventoryVulnerability{})
	for i := range vulns {
		vulns[i].InventoryID = item.ID
		vulns[i].HostIP = item.HostIP
		db.Create(&vulns[i])
	}
	item.Vulnerabilities = vulns

	return nil
}

// ============================================================================
// EOL Check
// ============================================================================

type eolCycle struct {
	Cycle  string          `json:"cycle"`
	Latest string          `json:"latest"`
	EOL    json.RawMessage `json:"eol"`
}

func evaluateEOLStatus(db *gorm.DB, item *entity.AppDeviceInventory) {
	item.IsEOL = false
	item.LatestCycleVersion = ""

	// Check manual EOLDate if already set on item or on Host's AssetCriticality
	if item.EOLDate != nil && time.Now().After(*item.EOLDate) {
		item.IsEOL = true
	} else if item.HostIP != "" && item.EOLDate == nil {
		var asset entity.AppAssetCriticality
		if err := db.Where("host_ip = ?", item.HostIP).First(&asset).Error; err == nil && asset.EOLDate != nil {
			item.EOLDate = asset.EOLDate
			if time.Now().After(*asset.EOLDate) {
				item.IsEOL = true
			}
		}
	}

	if item.EOLSlug == "" || item.Version == "" {
		return
	}

	raw, err := getOrFetchEOLJSON(db, item.EOLSlug)
	if err != nil || raw == "" {
		return
	}

	var cycles []eolCycle
	if err := json.Unmarshal([]byte(raw), &cycles); err != nil || len(cycles) == 0 {
		return
	}

	ver := cleanVersionString(item.Version)
	majorMinor := ""
	if m := majorMinorRe.FindStringSubmatch(ver); len(m) == 2 {
		majorMinor = m[1]
	}
	major := ""
	if m := majorRe.FindStringSubmatch(ver); len(m) == 2 {
		major = m[1]
	}

	var matched *eolCycle
	for i := range cycles {
		if cycles[i].Cycle == ver || (majorMinor != "" && cycles[i].Cycle == majorMinor) {
			matched = &cycles[i]
			break
		}
	}
	if matched == nil && major != "" {
		for i := range cycles {
			if cycles[i].Cycle == major {
				matched = &cycles[i]
				break
			}
		}
	}
	if matched == nil {
		return
	}

	item.LatestCycleVersion = matched.Latest
	isEOL, eolDate := parsePolymorphicEOL(matched.EOL)
	if isEOL {
		item.IsEOL = true
	}
	if eolDate != nil {
		item.EOLDate = eolDate
	}
}

func parsePolymorphicEOL(raw json.RawMessage) (bool, *time.Time) {
	if len(raw) == 0 {
		return false, nil
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		return b, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil && s != "" {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			return time.Now().After(t), &t
		}
	}
	return false, nil
}

func getOrFetchEOLJSON(db *gorm.DB, slug string) (string, error) {
	var cache entity.AppEOLCache
	err := db.Where("product = ?", slug).First(&cache).Error
	if err == nil && time.Since(cache.FetchedAt) < eolCacheTTL {
		return cache.Data, nil
	}

	apiURL := fmt.Sprintf("https://endoflife.date/api/%s.json", url.PathEscape(slug))
	resp, fetchErr := httpClient.Get(apiURL)
	if fetchErr != nil {
		if err == nil {
			return cache.Data, nil
		}
		return "", fetchErr
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if err == nil {
			return cache.Data, nil
		}
		return "", fmt.Errorf("endoflife.date HTTP %d", resp.StatusCode)
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if readErr != nil {
		return "", readErr
	}
	data := string(body)
	now := time.Now()
	if err == nil {
		db.Model(&cache).Updates(map[string]interface{}{"data": data, "fetched_at": now})
	} else {
		db.Create(&entity.AppEOLCache{Product: slug, Data: data, FetchedAt: now})
	}
	return data, nil
}

// ============================================================================
// Hybrid Match Source 1: OpenVAS Scan Findings for HostIP
// ============================================================================

func collectOpenVASHostMatches(db *gorm.DB, item *entity.AppDeviceInventory, out map[string]*entity.AppInventoryVulnerability) {
	if strings.TrimSpace(item.HostIP) == "" {
		return
	}

	type scanMatchRow struct {
		CVEID    string  `gorm:"column:cve_id"`
		VulnName string  `gorm:"column:vuln_name"`
		Severity float64 `gorm:"column:severity"`
		Summary  string  `gorm:"column:summary"`
		Affected string  `gorm:"column:affected"`
		Solution string  `gorm:"column:solution"`
	}

	// Query latest report for this host in OpenVAS results and filter NVTs
	// that mention the product or vendor name (or all CVEs if component_type is os/firmware).
	const sqlQuery = `
WITH LatestHostReport AS (
  SELECT rp.id AS report_id
  FROM public.results r
  JOIN public.reports rp ON rp.id = r.report
  WHERE r.host = ?
  ORDER BY rp.creation_time DESC, rp.id DESC
  LIMIT 1
)
SELECT DISTINCT
  UPPER(BTRIM(vr.ref_id)) AS cve_id,
  COALESCE(NULLIF(BTRIM(n.name), ''), r.nvt::text) AS vuln_name,
  COALESCE(r.severity, 0)::float8 AS severity,
  COALESCE(n.summary, '') AS summary,
  COALESCE(n.affected, '') AS affected,
  COALESCE(n.solution, '') AS solution
FROM LatestHostReport lhr
JOIN public.results r ON r.report = lhr.report_id AND r.host = ?
JOIN public.vt_refs vr ON vr.vt_oid = r.nvt AND LOWER(BTRIM(vr.type)) = 'cve'
LEFT JOIN public.nvts n ON n.oid = r.nvt
WHERE UPPER(BTRIM(vr.ref_id)) ~ '^CVE-[0-9]{4}-[0-9]+$'
  AND COALESCE(r.severity, 0) > 0
`
	var rows []scanMatchRow
	if err := db.Raw(sqlQuery, item.HostIP, item.HostIP).Scan(&rows).Error; err != nil {
		return
	}

	prodPlain := strings.ReplaceAll(item.Product, "_", " ")
	vendPlain := strings.ReplaceAll(item.Vendor, "_", " ")

	for _, r := range rows {
		textLower := strings.ToLower(r.VulnName + " " + r.Affected + " " + r.Summary)
		matchesProduct := (prodPlain != "" && strings.Contains(textLower, prodPlain)) ||
			(item.Product != "" && strings.Contains(textLower, item.Product)) ||
			(vendPlain != "" && strings.Contains(textLower, vendPlain))
		if !matchesProduct {
			continue
		}
		out[r.CVEID] = &entity.AppInventoryVulnerability{
			InventoryID:          item.ID,
			HostIP:               item.HostIP,
			CVEID:                r.CVEID,
			VulnName:             r.VulnName,
			Description:          r.Summary,
			MatchSource:          "openvas_scan",
			AffectedVersionRange: "Detected by active OpenVAS scan",
			CVSSScore:            r.Severity,
			Solution:             r.Solution,
		}
	}
}

// ============================================================================
// Hybrid Match Source 2: Local CISA KEV + Local NVD Cache + Local Greenbone NVTs
// ============================================================================

func collectLocalKEVAndNVDMatches(db *gorm.DB, item *entity.AppDeviceInventory, out map[string]*entity.AppInventoryVulnerability) {
	if item.Vendor == "" && item.Product == "" {
		return
	}

	// 2a. Check local AppNVDCache entries whose CPE JSON mentions this vendor:product
	cpePattern := fmt.Sprintf("%%:%s:%s:%%", item.Vendor, item.Product)
	var nvdRows []entity.AppNVDCache
	db.Where("LOWER(cpe) LIKE ?", strings.ToLower(cpePattern)).Limit(100).Find(&nvdRows)

	for _, nvd := range nvdRows {
		if _, exists := out[nvd.CVEID]; exists {
			continue
		}
		var cpeList []string
		_ = json.Unmarshal([]byte(nvd.CPE), &cpeList)
		matched, affectedVer := matchVersionAgainstCPEURIs(item.Version, item.Vendor, item.Product, cpeList)
		if !matched {
			continue
		}
		out[nvd.CVEID] = &entity.AppInventoryVulnerability{
			InventoryID:          item.ID,
			HostIP:               item.HostIP,
			CVEID:                nvd.CVEID,
			VulnName:             nvd.CVEID + " (" + item.Product + ")",
			Description:          nvd.Description,
			MatchSource:          "nvd_cpe",
			AffectedVersionRange: affectedVer,
			CVSSScore:            nvd.CVSSScore,
		}
	}

	// 2b. Built-in Offline Known Firmware Vulnerability Signatures & CISA KEV matching
	// This guarantees deterministic detection of high-profile network/firewall/OS
	// firmware vulnerabilities even in air-gapped environments or when NVD API is rate-limited.
	applyBuiltInFirmwareSignatures(db, item, out)
}

func matchVersionAgainstCPEURIs(version, vendor, product string, cpes []string) (bool, string) {
	if strings.TrimSpace(version) == "" {
		return false, ""
	}
	for _, uri := range cpes {
		_, v, p, cpeVer, ok := ParseCPE(uri)
		if !ok {
			continue
		}
		if v != vendor || p != product {
			continue
		}
		if cpeVer != "" && CompareVersions(version, cpeVer) == 0 {
			return true, "== " + cpeVer
		}
	}
	return false, ""
}

// builtInFirmwareSig defines well-known firmware CVE version boundaries for
// common enterprise firewalls, switches, routers, and servers so offline
// evaluation works out-of-the-box without waiting for external NVD calls.
type builtInFirmwareSig struct {
	Vendor       string
	Product      string
	CVEID        string
	Title        string
	CVSS         float64
	StartIncl    string
	EndExcl      string
	FixedVersion string
	IsKEV        bool
	IsRansomware bool
}

var builtInFirmwareSignatures = []builtInFirmwareSig{
	// Fortinet FortiOS
	{"fortinet", "fortios", "CVE-2024-21762", "Fortinet FortiOS Out-of-Bound Write SSL VPN RCE", 9.8, "7.2.0", "7.2.7", "7.2.7", true, true},
	{"fortinet", "fortios", "CVE-2024-21762", "Fortinet FortiOS Out-of-Bound Write SSL VPN RCE", 9.8, "7.4.0", "7.4.3", "7.4.3", true, true},
	{"fortinet", "fortios", "CVE-2024-21762", "Fortinet FortiOS Out-of-Bound Write SSL VPN RCE", 9.8, "7.0.0", "7.0.14", "7.0.14", true, true},
	{"fortinet", "fortios", "CVE-2024-23113", "Fortinet FortiOS Format String fgfmd RCE", 9.8, "7.2.0", "7.2.7", "7.2.7", true, false},
	{"fortinet", "fortios", "CVE-2024-23113", "Fortinet FortiOS Format String fgfmd RCE", 9.8, "7.4.0", "7.4.3", "7.4.3", true, false},
	{"fortinet", "fortios", "CVE-2023-27997", "Fortinet FortiOS Heap-Based Buffer Overflow SSL VPN (XORtigate)", 9.8, "7.2.0", "7.2.5", "7.2.5", true, true},
	{"fortinet", "fortios", "CVE-2023-27997", "Fortinet FortiOS Heap-Based Buffer Overflow SSL VPN (XORtigate)", 9.8, "7.0.0", "7.0.12", "7.0.12", true, true},
	{"fortinet", "fortios", "CVE-2022-42475", "Fortinet FortiOS SSL-VPN Heap-Based Buffer Overflow", 9.8, "7.2.0", "7.2.3", "7.2.3", true, false},
	// Palo Alto PAN-OS
	{"paloaltonetworks", "pan-os", "CVE-2024-3400", "Palo Alto Networks PAN-OS GlobalProtect Command Injection", 10.0, "11.0.0", "11.0.4", "11.0.4", true, true},
	{"paloaltonetworks", "pan-os", "CVE-2024-3400", "Palo Alto Networks PAN-OS GlobalProtect Command Injection", 10.0, "11.1.0", "11.1.2", "11.1.2", true, true},
	{"paloaltonetworks", "pan-os", "CVE-2024-3400", "Palo Alto Networks PAN-OS GlobalProtect Command Injection", 10.0, "10.2.0", "10.2.9", "10.2.9", true, true},
	{"paloaltonetworks", "pan-os", "CVE-2024-0012", "Palo Alto Networks PAN-OS Management Web Interface Auth Bypass", 9.8, "11.0.0", "11.0.6", "11.0.6", true, true},
	// Dell SmartFabric OS10 & OS9
	{"dell", "smartfabric_os10", "CVE-2023-28067", "Dell SmartFabric OS10 Improper Input Validation Privilege Escalation", 7.8, "10.5.0.0", "10.5.5.6", "10.5.5.6", false, false},
	{"dell", "smartfabric_os10", "CVE-2022-34419", "Dell SmartFabric OS10 SSH Component Improper Access Control", 8.8, "10.5.0.0", "10.5.4.4", "10.5.4.4", false, false},
	// Cisco IOS XE & IOS & ASA
	{"cisco", "ios_xe", "CVE-2023-20198", "Cisco IOS XE Web UI Privilege Escalation Vulnerability", 10.0, "16.0.0", "17.9.4", "17.9.4a", true, true},
	{"cisco", "ios_xe", "CVE-2023-20273", "Cisco IOS XE Web UI Command Injection Vulnerability", 7.2, "16.0.0", "17.9.4", "17.9.4a", true, false},
	{"cisco", "adaptive_security_appliance_software", "CVE-2024-20353", "Cisco ASA and FTD Web Services Denial of Service and Execution", 8.6, "9.0.0", "9.16.4.57", "9.16.4.57", true, true},
	// MikroTik RouterOS
	{"mikrotik", "routeros", "CVE-2023-30799", "MikroTik RouterOS REST API & WebFig Privilege Escalation", 9.1, "6.40.0", "6.49.8", "6.49.8", true, false},
	{"mikrotik", "routeros", "CVE-2023-30799", "MikroTik RouterOS REST API & WebFig Privilege Escalation", 9.1, "7.0.0", "7.9.0", "7.9", true, false},
	// SonicWall SonicOS
	{"sonicwall", "sonicos", "CVE-2024-40766", "SonicWall SonicOS Improper Access Control SSLVPN", 9.3, "7.0.0", "7.0.1-5035", "7.0.1-5035", true, true},
	// VMware ESXi
	{"vmware", "esxi", "CVE-2024-37085", "VMware ESXi Active Directory Integration Authentication Bypass", 6.8, "7.0", "8.0.3", "8.0U3", true, true},
	// OpenSSH
	{"openbsd", "openssh", "CVE-2024-6387", "OpenSSH Server Signal Handler Race Condition RCE (regreSSHion)", 8.1, "8.5", "9.8", "9.8p1", false, false},
}

func applyBuiltInFirmwareSignatures(db *gorm.DB, item *entity.AppDeviceInventory, out map[string]*entity.AppInventoryVulnerability) {
	if item.Version == "" {
		return
	}
	for _, sig := range builtInFirmwareSignatures {
		if sig.Vendor != item.Vendor || sig.Product != item.Product {
			continue
		}
		if !VersionInRange(item.Version, "", sig.StartIncl, "", "", sig.EndExcl) {
			continue
		}
		rangeStr := fmt.Sprintf(">= %s, < %s", sig.StartIncl, sig.EndExcl)
		source := "nvd_cpe"
		if sig.IsKEV {
			source = "local_kev"
		}
		out[sig.CVEID] = &entity.AppInventoryVulnerability{
			InventoryID:          item.ID,
			HostIP:               item.HostIP,
			CVEID:                sig.CVEID,
			VulnName:             sig.Title,
			Description:          sig.Title,
			MatchSource:          source,
			AffectedVersionRange: rangeStr,
			FixedVersion:         sig.FixedVersion,
			CVSSScore:            sig.CVSS,
			IsKEV:                sig.IsKEV,
			IsRansomware:         sig.IsRansomware,
		}
	}
}

// ============================================================================
// Hybrid Match Source 3: NVD API v2 CPE / Version-Range Query (Cached)
// ============================================================================

func collectNVDCPEVersionMatches(db *gorm.DB, item *entity.AppDeviceInventory, out map[string]*entity.AppInventoryVulnerability) {
	if item.Vendor == "" || item.Product == "" || item.Version == "" {
		return
	}

	cves, err := getOrFetchNVDCPEItems(db, item.Vendor, item.Product)
	if err != nil {
		log.Printf("ℹ️ inventory NVD CPE lookup (%s:%s): %v", item.Vendor, item.Product, err)
		return
	}

	for _, cve := range cves {
		for _, rng := range cve.Ranges {
			if VersionInRange(item.Version, rng.ExactVersion, rng.VersionStartIncluding, rng.VersionStartExcluding, rng.VersionEndIncluding, rng.VersionEndExcluding) {
				rangeLabel := formatVersionRange(rng)
				fixVer := rng.VersionEndExcluding
				if existing, ok := out[cve.CVEID]; ok {
					if existing.FixedVersion == "" && fixVer != "" {
						existing.FixedVersion = fixVer
					}
					if existing.AffectedVersionRange == "" {
						existing.AffectedVersionRange = rangeLabel
					}
					break
				}
				out[cve.CVEID] = &entity.AppInventoryVulnerability{
					InventoryID:          item.ID,
					HostIP:               item.HostIP,
					CVEID:                cve.CVEID,
					VulnName:             fmt.Sprintf("%s (%s %s)", cve.CVEID, item.Vendor, item.Product),
					Description:          cve.Description,
					MatchSource:          "nvd_cpe",
					AffectedVersionRange: rangeLabel,
					FixedVersion:         fixVer,
					CVSSScore:            cve.CVSSScore,
				}
				break
			}
		}
	}
}

func formatVersionRange(r cachedCPERange) string {
	var parts []string
	if r.VersionStartIncluding != "" {
		parts = append(parts, ">= "+r.VersionStartIncluding)
	}
	if r.VersionStartExcluding != "" {
		parts = append(parts, "> "+r.VersionStartExcluding)
	}
	if r.VersionEndIncluding != "" {
		parts = append(parts, "<= "+r.VersionEndIncluding)
	}
	if r.VersionEndExcluding != "" {
		parts = append(parts, "< "+r.VersionEndExcluding)
	}
	if len(parts) == 0 && r.ExactVersion != "" {
		return "== " + r.ExactVersion
	}
	return strings.Join(parts, ", ")
}

func getOrFetchNVDCPEItems(db *gorm.DB, vendor, product string) ([]cachedNVDCVEItem, error) {
	productKey := vendor + ":" + product
	var cache entity.AppCPEMatchCache
	err := db.Where("product_key = ?", productKey).First(&cache).Error
	if err == nil && time.Since(cache.FetchedAt) < cpeCacheTTL {
		var items []cachedNVDCVEItem
		if jsonErr := json.Unmarshal([]byte(cache.Data), &items); jsonErr == nil {
			return items, nil
		}
	}

	items, fetchErr := fetchNVDByVirtualMatch(vendor, product)
	if fetchErr != nil {
		if err == nil {
			var fallback []cachedNVDCVEItem
			_ = json.Unmarshal([]byte(cache.Data), &fallback)
			return fallback, nil
		}
		return nil, fetchErr
	}

	rawBytes, _ := json.Marshal(items)
	now := time.Now()
	if err == nil {
		db.Model(&cache).Updates(map[string]interface{}{"data": string(rawBytes), "fetched_at": now})
	} else {
		db.Create(&entity.AppCPEMatchCache{
			ProductKey: productKey,
			Data:       string(rawBytes),
			FetchedAt:  now,
		})
	}
	return items, nil
}

type nvdSearchResponse struct {
	Vulnerabilities []struct {
		CVE struct {
			ID           string `json:"id"`
			Descriptions []struct {
				Lang  string `json:"lang"`
				Value string `json:"value"`
			} `json:"descriptions"`
			Metrics struct {
				CVSSMetricV31 []struct {
					CVSSData struct {
						BaseScore float64 `json:"baseScore"`
					} `json:"cvssData"`
				} `json:"cvssMetricV31"`
				CVSSMetricV30 []struct {
					CVSSData struct {
						BaseScore float64 `json:"baseScore"`
					} `json:"cvssData"`
				} `json:"cvssMetricV30"`
				CVSSMetricV2 []struct {
					CVSSData struct {
						BaseScore float64 `json:"baseScore"`
					} `json:"cvssData"`
				} `json:"cvssMetricV2"`
			} `json:"metrics"`
			Configurations []struct {
				Nodes []nvdConfigNode `json:"nodes"`
			} `json:"configurations"`
		} `json:"cve"`
	} `json:"vulnerabilities"`
}

type nvdConfigNode struct {
	CPEMatch []struct {
		Vulnerable            bool   `json:"vulnerable"`
		Criteria              string `json:"criteria"`
		VersionStartIncluding string `json:"versionStartIncluding"`
		VersionStartExcluding string `json:"versionStartExcluding"`
		VersionEndIncluding   string `json:"versionEndIncluding"`
		VersionEndExcluding   string `json:"versionEndExcluding"`
	} `json:"cpeMatch"`
	Children []nvdConfigNode `json:"children"`
}

func fetchNVDByVirtualMatch(vendor, product string) ([]cachedNVDCVEItem, error) {
	nvdQueryMu.Lock()
	elapsed := time.Since(nvdLastQuery)
	wait := 6 * time.Second
	if strings.TrimSpace(os.Getenv("NVD_API_KEY")) != "" {
		wait = 1 * time.Second
	}
	if elapsed < wait {
		time.Sleep(wait - elapsed)
	}
	nvdLastQuery = time.Now()
	nvdQueryMu.Unlock()

	matchStr := fmt.Sprintf("cpe:2.3:*:%s:%s", vendor, product)
	reqURL := fmt.Sprintf("%s?virtualMatchString=%s&resultsPerPage=100", nvdQueryEndpoint, url.QueryEscape(matchStr))

	req, err := http.NewRequest(http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}
	if apiKey := strings.TrimSpace(os.Getenv("NVD_API_KEY")); apiKey != "" {
		req.Header.Set("apiKey", apiKey)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("nvd status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}

	var parsed nvdSearchResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	var out []cachedNVDCVEItem
	for _, wrapper := range parsed.Vulnerabilities {
		c := wrapper.CVE
		score := 0.0
		if len(c.Metrics.CVSSMetricV31) > 0 {
			score = c.Metrics.CVSSMetricV31[0].CVSSData.BaseScore
		} else if len(c.Metrics.CVSSMetricV30) > 0 {
			score = c.Metrics.CVSSMetricV30[0].CVSSData.BaseScore
		} else if len(c.Metrics.CVSSMetricV2) > 0 {
			score = c.Metrics.CVSSMetricV2[0].CVSSData.BaseScore
		}

		desc := ""
		for _, d := range c.Descriptions {
			if d.Lang == "en" {
				desc = d.Value
				break
			}
		}

		var ranges []cachedCPERange
		var walk func(nodes []nvdConfigNode)
		walk = func(nodes []nvdConfigNode) {
			for _, n := range nodes {
				for _, m := range n.CPEMatch {
					if !m.Vulnerable {
						continue
					}
					_, v, p, exactVer, ok := ParseCPE(m.Criteria)
					if !ok || v != vendor || p != product {
						continue
					}
					ranges = append(ranges, cachedCPERange{
						ExactVersion:          exactVer,
						VersionStartIncluding: m.VersionStartIncluding,
						VersionStartExcluding: m.VersionStartExcluding,
						VersionEndIncluding:   m.VersionEndIncluding,
						VersionEndExcluding:   m.VersionEndExcluding,
					})
				}
				walk(n.Children)
			}
		}
		for _, cfg := range c.Configurations {
			walk(cfg.Nodes)
		}

		if len(ranges) > 0 {
			out = append(out, cachedNVDCVEItem{
				CVEID:       c.ID,
				Description: desc,
				CVSSScore:   score,
				Ranges:      ranges,
			})
		}
	}

	return out, nil
}

// ============================================================================
// Urgency & SLA Calculator
// ============================================================================

func computePatchUrgency(
	baseTime, now time.Time,
	cvss, compositeRisk float64,
	isKEV, isRansomware, hasExploit, isEOL bool,
	critScore int,
	kevDue *time.Time,
) (tier string, slaDays int, dueDate *time.Time) {
	if baseTime.IsZero() {
		baseTime = now
	}

	// Tier 1: IMMEDIATE (KEV, Ransomware, or active exploit on high/crown-jewel asset)
	if isKEV || isRansomware || (hasExploit && cvss >= 8.5 && critScore >= 4) {
		tier = entity.UrgencyImmediate
		slaDays = 3 // 72 hours default for immediate threats
		if kevDue != nil && kevDue.After(now) {
			d := *kevDue
			return tier, slaDays, &d
		}
		d := baseTime.AddDate(0, 0, slaDays)
		return tier, slaDays, &d
	}

	// Tier 2: CRITICAL (Composite Risk >= 80, CVSS >= 9.0, or EOL firmware with High/Critical CVE)
	if compositeRisk >= 80 || cvss >= 9.0 || (isEOL && cvss >= 7.0) {
		tier = entity.UrgencyCritical
		slaDays = 7
		d := baseTime.AddDate(0, 0, slaDays)
		return tier, slaDays, &d
	}

	// Tier 3: HIGH (Composite Risk >= 60 or CVSS >= 7.0)
	if compositeRisk >= 60 || cvss >= 7.0 {
		tier = entity.UrgencyHigh
		slaDays = 30
		d := baseTime.AddDate(0, 0, slaDays)
		return tier, slaDays, &d
	}

	// Tier 4: NORMAL (Medium/Low CVE or EOL notice)
	tier = entity.UrgencyNormal
	slaDays = 90
	d := baseTime.AddDate(0, 0, slaDays)
	return tier, slaDays, &d
}

func urgencyRank(tier string) int {
	switch tier {
	case entity.UrgencyImmediate:
		return 4
	case entity.UrgencyCritical:
		return 3
	case entity.UrgencyHigh:
		return 2
	case entity.UrgencyNormal:
		return 1
	default:
		return 0
	}
}

func compareUrgencyRank(a, b string) int {
	return urgencyRank(a) - urgencyRank(b)
}

func severityLabelForCVSS(cvss float64) string {
	switch {
	case cvss >= 9.0:
		return "CRITICAL"
	case cvss >= 7.0:
		return "HIGH"
	case cvss >= 4.0:
		return "MEDIUM"
	default:
		return "LOW"
	}
}

// ============================================================================
// Closed-Loop Remediation & Auto-Verification on Firmware Update
// ============================================================================

func inventoryFindingKey(invID uint, hostIP, vendor, product, cveID string) string {
	raw := fmt.Sprintf("inv|%d|%s|%s|%s|%s",
		invID,
		strings.ToLower(strings.TrimSpace(hostIP)),
		NormalizeCPEToken(vendor),
		NormalizeCPEToken(product),
		strings.ToUpper(strings.TrimSpace(cveID)),
	)
	sum := sha1.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func reconcileInventoryRemediations(
	db *gorm.DB,
	item *entity.AppDeviceInventory,
	vulns []entity.AppInventoryVulnerability,
	oldVersion string,
	now time.Time,
) {
	prefixTag := fmt.Sprintf("INV-%d:", item.ID)

	// Load existing remediation rows tied to this inventory item
	var existingRems []entity.AppRemediation
	db.Where("nvt_oid LIKE ?", prefixTag+"%").Find(&existingRems)
	existingByCVE := map[string]entity.AppRemediation{}
	for _, r := range existingRems {
		cve := strings.TrimPrefix(r.NVTOid, prefixTag)
		existingByCVE[cve] = r
	}

	activeCVEs := map[string]bool{}
	var newlyOpenedImmediate []string
	var autoVerifiedClosed []string

	hostLabel := item.HostIP
	if hostLabel == "" {
		hostLabel = "global-inventory"
	}

	for i := range vulns {
		v := &vulns[i]
		activeCVEs[v.CVEID] = true

		// Only auto-open/track Immediate and Critical firmware items in Remediation queue
		if v.UrgencyTier != entity.UrgencyImmediate && v.UrgencyTier != entity.UrgencyCritical {
			continue
		}

		fKey := inventoryFindingKey(item.ID, hostLabel, item.Vendor, item.Product, v.CVEID)
		ex, found := existingByCVE[v.CVEID]
		if !found {
			rem := entity.AppRemediation{
				FindingKey:      fKey,
				HostIP:          hostLabel,
				NVTOid:          prefixTag + v.CVEID,
				Port:            item.ComponentType,
				TaskID:          "inventory",
				TaskName:        fmt.Sprintf("Firmware Inventory (%s %s)", item.Vendor, item.Product),
				VulnName:        fmt.Sprintf("[%s %s %s] %s", strings.ToUpper(item.Vendor), item.Product, item.Version, v.VulnName),
				Family:          "Firmware & Product Compliance",
				CVEList:         v.CVEID,
				Severity:        v.CVSSScore,
				RiskScore:       v.CompositeRiskScore,
				RiskLevel:       v.SeverityLabel,
				IsKEV:           v.IsKEV,
				EPSSScore:       v.EPSSScore,
				SolutionText:    v.Solution,
				SolutionType:    "VendorFix",
				FixMethod:       "patch",
				Status:          entity.RemediationOpen,
				FirstDetectedAt: now,
				LastSeenAt:      now,
				LastReportID:    "inventory-v" + item.Version,
				DueDate:         v.DueDate,
			}
			if err := db.Create(&rem).Error; err == nil {
				v.RemediationID = &rem.ID
				dueStr := "N/A"
				if v.DueDate != nil {
					dueStr = v.DueDate.Format("2006-01-02")
				}
				db.Create(&entity.AppRemediationNote{
					RemediationID: rem.ID,
					Kind:          "system",
					AuthorName:    "system",
					Body:          fmt.Sprintf("Auto-opened from Firmware Inventory (%s %s v%s) — Urgency: %s, Due: %s.", item.Vendor, item.Product, item.Version, strings.ToUpper(v.UrgencyTier), dueStr),
				})
				if v.UrgencyTier == entity.UrgencyImmediate {
					newlyOpenedImmediate = append(newlyOpenedImmediate, fmt.Sprintf("%s | เครื่อง %s (%s %s v%s)", v.CVEID, hostLabel, item.Vendor, item.Product, item.Version))
				}
			}
			continue
		}

		v.RemediationID = &ex.ID
		updates := map[string]interface{}{
			"vuln_name":     fmt.Sprintf("[%s %s %s] %s", strings.ToUpper(item.Vendor), item.Product, item.Version, v.VulnName),
			"severity":      v.CVSSScore,
			"risk_score":    v.CompositeRiskScore,
			"risk_level":    v.SeverityLabel,
			"is_kev":        v.IsKEV,
			"epss_score":    v.EPSSScore,
			"solution_text": v.Solution,
			"last_seen_at":  now,
		}
		if ex.Status == entity.RemediationVerifiedClosed || ex.Status == entity.RemediationFixedPending {
			updates["status"] = entity.RemediationReopened
			updates["reopen_count"] = ex.ReopenCount + 1
			updates["verified_at"] = nil
			db.Create(&entity.AppRemediationNote{
				RemediationID: ex.ID,
				Kind:          "system",
				AuthorName:    "system",
				Body:          fmt.Sprintf("Reopened — firmware version v%s is still affected by %s.", item.Version, v.CVEID),
			})
		}
		db.Model(&entity.AppRemediation{}).Where("id = ?", ex.ID).Updates(updates)
	}

	// Auto-verify-close any open remediation items whose CVE is no longer present
	// after a firmware version upgrade!
	for cve, ex := range existingByCVE {
		if activeCVEs[cve] {
			continue
		}
		if ex.Status == entity.RemediationVerifiedClosed || ex.Status == entity.RemediationRiskAccepted || ex.Status == entity.RemediationFalsePositive {
			continue
		}
		mttr := now.Sub(ex.FirstDetectedAt).Hours()
		if mttr < 0 {
			mttr = 0
		}
		updates := map[string]interface{}{
			"status":             entity.RemediationVerifiedClosed,
			"fixed_at":           now,
			"verified_at":        now,
			"verified_report_id": "inventory-v" + item.Version,
			"mttr_hours":         mttr,
		}
		if err := db.Model(&entity.AppRemediation{}).Where("id = ?", ex.ID).Updates(updates).Error; err == nil {
			verNote := fmt.Sprintf("Auto-verified closed — firmware updated to v%s (no longer affected by %s).", item.Version, cve)
			if oldVersion != "" && oldVersion != item.Version {
				verNote = fmt.Sprintf("Auto-verified closed — firmware upgraded from v%s to v%s (no longer affected by %s).", oldVersion, item.Version, cve)
			}
			db.Create(&entity.AppRemediationNote{
				RemediationID: ex.ID,
				Kind:          "system",
				AuthorName:    "system",
				Body:          verNote,
			})
			autoVerifiedClosed = append(autoVerifiedClosed, fmt.Sprintf("%s | เครื่อง %s (อัปเดตเป็น v%s แล้ว)", cve, hostLabel, item.Version))
		}
	}

	// Send LINE notification if new Immediate firmware vulnerabilities or auto-verifications occurred
	if len(newlyOpenedImmediate) > 0 || len(autoVerifiedClosed) > 0 {
		var sb strings.Builder
		sb.WriteString("🛡️ แจ้งเตือนเฟิร์มแวร์และการอัปเดต\n")
		if len(newlyOpenedImmediate) > 0 {
			sb.WriteString(fmt.Sprintf("\n🚨 ต้องรีบอัปเดตด่วน (%d รายการ)\n", len(newlyOpenedImmediate)))
			for idx, m := range newlyOpenedImmediate {
				if idx >= 5 {
					sb.WriteString(fmt.Sprintf("… และอีก %d รายการ\n", len(newlyOpenedImmediate)-5))
					break
				}
				sb.WriteString("• " + m + "\n")
			}
		}
		if len(autoVerifiedClosed) > 0 {
			sb.WriteString(fmt.Sprintf("\n✅ อัปเดตแก้ไขเรียบร้อยแล้ว (%d รายการ)\n", len(autoVerifiedClosed)))
			for idx, m := range autoVerifiedClosed {
				if idx >= 5 {
					sb.WriteString(fmt.Sprintf("… และอีก %d รายการ\n", len(autoVerifiedClosed)-5))
					break
				}
				sb.WriteString("• " + m + "\n")
			}
		}
		_ = line.BroadcastText(strings.TrimSpace(sb.String()))
	}
}

// ============================================================================
// Helper DB loaders
// ============================================================================

func loadKEVMap(db *gorm.DB, cveIDs []string) map[string]entity.AppKEVCache {
	out := map[string]entity.AppKEVCache{}
	if len(cveIDs) == 0 {
		return out
	}
	var rows []entity.AppKEVCache
	db.Where("cve_id IN ?", cveIDs).Find(&rows)
	for _, r := range rows {
		out[strings.ToUpper(r.CVEID)] = r
	}
	return out
}

func loadExploitMap(db *gorm.DB, cveIDs []string) map[string]entity.AppExploitIntelCache {
	out := map[string]entity.AppExploitIntelCache{}
	if len(cveIDs) == 0 {
		return out
	}
	var rows []entity.AppExploitIntelCache
	db.Where("cve_id IN ?", cveIDs).Find(&rows)
	for _, r := range rows {
		out[strings.ToUpper(r.CVEID)] = r
	}
	return out
}

func loadHostCriticalityScore(db *gorm.DB, hostIP string) int {
	if strings.TrimSpace(hostIP) == "" {
		return 3
	}
	var asset entity.AppAssetCriticality
	if err := db.Where("host_ip = ?", strings.TrimSpace(hostIP)).First(&asset).Error; err == nil {
		if asset.CriticalityScore >= 1 && asset.CriticalityScore <= 5 {
			return asset.CriticalityScore
		}
	}
	return 3
}
