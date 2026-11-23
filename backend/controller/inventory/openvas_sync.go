package inventory

import (
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/Tawunchai/openvas/config"
	"github.com/Tawunchai/openvas/entity"
	"gorm.io/gorm"
)

var (
	cpeExtractRe     = regexp.MustCompile(`(?i)(cpe:2\.3:[oah]:[a-z0-9._-]+:[a-z0-9._-]+:[a-z0-9._*-]+|cpe:/[oah]:[a-z0-9._-]+:[a-z0-9._-]+(?::[a-z0-9._-]+)?)`)
	semverExtractRe  = regexp.MustCompile(`(?i)\b(?:v|ver|version|os|release)?\s*([0-9]+\.[0-9]+(?:\.[0-9a-zA-Z_-]+)*)`)
)

type openvasDetectionRow struct {
	HostIP      string `gorm:"column:host_ip"`
	TaskName    string `gorm:"column:task_name"`
	NvtOID      string `gorm:"column:nvt_oid"`
	NvtName     string `gorm:"column:nvt_name"`
	Description string `gorm:"column:description"`
}

// SyncFromOpenVAS scans the latest Greenbone scan results per host for OS,
// SNMP sysDescr, and CPE/Application detection NVTs, parses vendor/product/version,
// upserts them into AppDeviceInventory (preserving manual entries unless
// overwriteManual is true), and evaluates their vulnerability/patch urgency.
func SyncFromOpenVAS(overwriteManual bool) (int, error) {
	db := config.DB()
	if db == nil {
		return 0, fmt.Errorf("database unavailable")
	}

	const query = `
WITH LatestReportPerHost AS (
  SELECT DISTINCT ON (r.host)
    r.host AS host_ip,
    rp.id  AS report_id,
    COALESCE(t.name, '') AS task_name
  FROM public.results r
  JOIN public.reports rp ON rp.id = r.report
  LEFT JOIN public.tasks t ON t.id = rp.task
  WHERE r.host IS NOT NULL
    AND BTRIM(r.host) <> ''
    AND r.host ~ '^[0-9]{1,3}(\.[0-9]{1,3}){3}$'
  ORDER BY r.host, rp.creation_time DESC, rp.id DESC
)
SELECT
  lr.host_ip,
  lr.task_name,
  r.nvt::text AS nvt_oid,
  COALESCE(n.name, '') AS nvt_name,
  COALESCE(r.description, '') AS description
FROM LatestReportPerHost lr
JOIN public.results r ON r.report = lr.report_id AND r.host = lr.host_ip
LEFT JOIN public.nvts n ON n.oid = r.nvt
WHERE r.nvt::text IN (
    '1.3.6.1.4.1.25623.1.0.103416',
    '1.3.6.1.4.1.25623.1.0.10219',
    '1.3.6.1.4.1.25623.1.0.105937',
    '1.3.6.1.4.1.25623.1.0.103674'
  )
  OR r.description ILIKE '%cpe:/%'
  OR r.description ILIKE '%cpe:2.3:%'
LIMIT 1500
`

	var rows []openvasDetectionRow
	if err := db.Raw(query).Scan(&rows).Error; err != nil {
		return 0, err
	}

	type candidate struct {
		HostIP        string
		DeviceName    string
		ComponentType string
		Vendor        string
		Product       string
		Version       string
		CPE23         string
		Notes         string
	}

	candidates := map[string]candidate{}

	for _, row := range rows {
		// 1. Extract any explicit CPE strings inside description
		matches := cpeExtractRe.FindAllString(row.Description, -1)
		for _, cpeStr := range matches {
			compType, vendor, product, ver, ok := ParseCPE(cpeStr)
			if !ok || vendor == "" || product == "" {
				continue
			}
			// Skip generic CPEs without version if we already have a versioned one
			key := MakeInventoryKey(row.HostIP, vendor, product, compType)
			prev, exists := candidates[key]
			if exists && prev.Version != "" && ver == "" {
				continue
			}
			candidates[key] = candidate{
				HostIP:        row.HostIP,
				DeviceName:    row.TaskName,
				ComponentType: compType,
				Vendor:        vendor,
				Product:       product,
				Version:       ver,
				CPE23:         BuildCPE23(compType, vendor, product, ver),
				Notes:         "Detected via OpenVAS (" + row.NvtName + ")",
			}
		}

		// 2. Parse SNMP System Description or OS Detection text if no CPE matched
		if row.NvtOID == "1.3.6.1.4.1.25623.1.0.103416" || row.NvtOID == "1.3.6.1.4.1.25623.1.0.10219" {
			if c, ok := parseBannerToCandidate(row.HostIP, row.TaskName, row.Description); ok {
				key := MakeInventoryKey(c.HostIP, c.Vendor, c.Product, c.ComponentType)
				if _, exists := candidates[key]; !exists {
					candidates[key] = c
				}
			}
		}
	}

	// 3. Also check AppAssetCriticality rows where OSVersion was filled by an admin
	var assets []entity.AppAssetCriticality
	db.Where("os_version IS NOT NULL AND BTRIM(os_version) <> ''").Find(&assets)
	for _, a := range assets {
		if c, ok := parseBannerToCandidate(a.HostIP, a.Department, a.OSVersion); ok {
			key := MakeInventoryKey(c.HostIP, c.Vendor, c.Product, c.ComponentType)
			if _, exists := candidates[key]; !exists {
				candidates[key] = c
			}
		}
	}

	upserted := 0
	for key, c := range candidates {
		var existing entity.AppDeviceInventory
		err := db.Where("inventory_key = ?", key).First(&existing).Error
		if err == nil {
			if existing.Source == "manual" && !overwriteManual {
				continue
			}
			oldVer := existing.Version
			if c.Version != "" {
				existing.Version = c.Version
			}
			if existing.DeviceName == "" && c.DeviceName != "" {
				existing.DeviceName = c.DeviceName
			}
			_ = EvaluateInventoryItem(db, &existing, oldVer)
			upserted++
			continue
		}
		if err != gorm.ErrRecordNotFound {
			continue
		}

		newItem := entity.AppDeviceInventory{
			InventoryKey:  key,
			HostIP:        c.HostIP,
			DeviceName:    c.DeviceName,
			ComponentType: c.ComponentType,
			Vendor:        c.Vendor,
			Product:       c.Product,
			Version:       c.Version,
			CPE23URI:      c.CPE23,
			Source:        "openvas_auto",
			Notes:         c.Notes,
		}
		if err := db.Create(&newItem).Error; err == nil {
			_ = EvaluateInventoryItem(db, &newItem, "")
			upserted++
		}
	}

	return upserted, nil
}

func parseBannerToCandidate(hostIP, taskName, text string) (struct {
	HostIP        string
	DeviceName    string
	ComponentType string
	Vendor        string
	Product       string
	Version       string
	CPE23         string
	Notes         string
}, bool) {
	var out struct {
		HostIP        string
		DeviceName    string
		ComponentType string
		Vendor        string
		Product       string
		Version       string
		CPE23         string
		Notes         string
	}
	lower := strings.ToLower(text)
	for _, cat := range BuiltInCatalog {
		prodWords := strings.ReplaceAll(cat.Product, "_", " ")
		if strings.Contains(lower, cat.Product) || (len(prodWords) > 3 && strings.Contains(lower, prodWords)) || (strings.Contains(lower, cat.Vendor) && strings.Contains(lower, prodWords)) {
			ver := ""
			if m := semverExtractRe.FindStringSubmatch(text); len(m) == 2 {
				ver = m[1]
			}
			out.HostIP = hostIP
			out.DeviceName = taskName
			out.ComponentType = cat.ComponentType
			out.Vendor = cat.Vendor
			out.Product = cat.Product
			out.Version = ver
			out.CPE23 = BuildCPE23(cat.ComponentType, cat.Vendor, cat.Product, ver)
			out.Notes = "Auto-detected from system banner"
			return out, true
		}
	}
	return out, false
}

// StartInventorySyncScheduler runs periodic OpenVAS inventory extraction and
// re-evaluates all inventory items against updated KEV/EPSS/NVD caches.
func StartInventorySyncScheduler() {
	go func() {
		time.Sleep(110 * time.Second)
		if n, err := SyncFromOpenVAS(false); err != nil {
			log.Printf("ℹ️ inventory startup sync: %v", err)
		} else if n > 0 {
			log.Printf("✅ inventory startup sync: %d item(s) synced from OpenVAS", n)
		}

		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			_, _ = SyncFromOpenVAS(false)
			ReevaluateAllInventory()
		}
	}()
}

// ReevaluateAllInventory re-runs the matcher on all existing inventory items.
func ReevaluateAllInventory() int {
	db := config.DB()
	if db == nil {
		return 0
	}
	var items []entity.AppDeviceInventory
	if err := db.Find(&items).Error; err != nil {
		return 0
	}
	count := 0
	for i := range items {
		if err := EvaluateInventoryItem(db, &items[i], ""); err == nil {
			count++
		}
	}
	return count
}
