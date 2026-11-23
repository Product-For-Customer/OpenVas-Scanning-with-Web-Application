package inventory

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Tawunchai/openvas/audit"
	"github.com/Tawunchai/openvas/config"
	"github.com/Tawunchai/openvas/entity"
	"github.com/Tawunchai/openvas/services"
	"github.com/gin-gonic/gin"
)

// ============================================================================
// Summary DTO
// ============================================================================

type InventorySummaryDTO struct {
	TotalItems       int     `json:"total_items"`
	TotalHosts       int     `json:"total_hosts"`
	ImmediateCount   int     `json:"immediate_count"`
	CriticalCount    int     `json:"critical_count"`
	HighCount        int     `json:"high_count"`
	NormalCount      int     `json:"normal_count"`
	CompliantCount   int     `json:"compliant_count"`
	EOLCount         int     `json:"eol_count"`
	KEVAffectedItems int     `json:"kev_affected_items"`
	OverdueCount     int     `json:"overdue_count"`
	ComplianceRate   float64 `json:"compliance_rate"`
}

func ComputeSummary() InventorySummaryDTO {
	db := config.DB()
	var summary InventorySummaryDTO
	if db == nil {
		summary.ComplianceRate = 100
		return summary
	}

	var items []entity.AppDeviceInventory
	db.Find(&items)

	hostSet := map[string]bool{}
	now := time.Now()

	for _, it := range items {
		summary.TotalItems++
		if strings.TrimSpace(it.HostIP) != "" {
			hostSet[strings.TrimSpace(it.HostIP)] = true
		}
		if it.IsEOL {
			summary.EOLCount++
		}
		if it.KEVCount > 0 {
			summary.KEVAffectedItems++
		}
		if it.PatchDueDate != nil && now.After(*it.PatchDueDate) && it.PatchUrgency != entity.UrgencyCompliant {
			summary.OverdueCount++
		}

		switch it.PatchUrgency {
		case entity.UrgencyImmediate:
			summary.ImmediateCount++
		case entity.UrgencyCritical:
			summary.CriticalCount++
		case entity.UrgencyHigh:
			summary.HighCount++
		case entity.UrgencyNormal:
			summary.NormalCount++
		default:
			summary.CompliantCount++
		}
	}

	summary.TotalHosts = len(hostSet)
	if summary.TotalItems > 0 {
		// Compliant items + 50% credit for warning/normal items without KEV/Critical
		compliantPts := float64(summary.CompliantCount)*100.0 + float64(summary.NormalCount)*50.0
		rate := compliantPts / float64(summary.TotalItems)
		summary.ComplianceRate = float64(int(rate*10)) / 10.0
	} else {
		summary.ComplianceRate = 100.0
	}

	return summary
}

// GET /inventory/summary
func GetInventorySummary(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"data": ComputeSummary()})
}

// GET /inventory/catalog
func GetProductCatalog(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"data": BuiltInCatalog})
}

// GET /inventory/devices
func ListInventoryDevices(c *gin.Context) {
	db := config.DB()
	search := strings.TrimSpace(c.Query("search"))
	urgency := strings.TrimSpace(c.Query("urgency"))
	complianceStatus := strings.TrimSpace(c.Query("compliance_status"))
	componentType := strings.TrimSpace(c.Query("component_type"))
	hostIP := strings.TrimSpace(c.Query("host_ip"))
	eolOnly := strings.TrimSpace(c.Query("eol_only")) == "true"

	q := db.Model(&entity.AppDeviceInventory{}).Preload("Vulnerabilities")

	if hostIP != "" {
		q = q.Where("host_ip = ?", hostIP)
	}
	if urgency != "" && urgency != "all" {
		q = q.Where("patch_urgency = ?", urgency)
	}
	if complianceStatus != "" && complianceStatus != "all" {
		q = q.Where("compliance_status = ?", complianceStatus)
	}
	if componentType != "" && componentType != "all" {
		q = q.Where("component_type = ?", componentType)
	}
	if eolOnly {
		q = q.Where("is_eol = ?", true)
	}
	if search != "" {
		like := "%" + search + "%"
		q = q.Where(
			"host_ip ILIKE ? OR hostname ILIKE ? OR device_name ILIKE ? OR hardware_model ILIKE ? OR vendor ILIKE ? OR product ILIKE ? OR version ILIKE ? OR cpe23_uri ILIKE ?",
			like, like, like, like, like, like, like, like,
		)
	}

	var list []entity.AppDeviceInventory
	orderSQL := `
CASE patch_urgency
  WHEN 'immediate' THEN 1
  WHEN 'critical'  THEN 2
  WHEN 'high'      THEN 3
  WHEN 'normal'    THEN 4
  ELSE 5
END ASC, max_risk_score DESC, updated_at DESC`
	if err := q.Order(orderSQL).Find(&list).Error; err != nil {
		services.RespondInternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":    list,
		"total":   len(list),
		"summary": ComputeSummary(),
	})
}

// ============================================================================
// Create / Update / Delete / Bulk Import
// ============================================================================

type inventoryInput struct {
	HostIP           string  `json:"host_ip"`
	Hostname         string  `json:"hostname"`
	DeviceName       string  `json:"device_name"`
	HardwareModel    string  `json:"hardware_model"`
	SerialNumber     string  `json:"serial_number"`
	ComponentType    string  `json:"component_type"`
	Vendor           string  `json:"vendor" binding:"required"`
	Product          string  `json:"product" binding:"required"`
	Version          string  `json:"version" binding:"required"`
	TargetFixVersion string  `json:"target_fix_version"`
	CPE23URI         string  `json:"cpe23_uri"`
	EOLSlug          string  `json:"eol_slug"`
	EOLDate          *string `json:"eol_date"` // YYYY-MM-DD
	Notes            string  `json:"notes"`
}

func parseDateOpt(raw *string) (*time.Time, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", strings.TrimSpace(*raw))
	if err != nil {
		return nil, fmt.Errorf("invalid eol_date format, expected YYYY-MM-DD")
	}
	return &t, nil
}

func validateAndPrepareInput(in *inventoryInput) (compType, vendor, product, version, cpe23 string, eolDate *time.Time, err error) {
	in.HostIP = strings.TrimSpace(in.HostIP)
	if err = ValidateHostIP(in.HostIP); err != nil {
		return
	}

	compType = strings.ToLower(strings.TrimSpace(in.ComponentType))
	if compType == "" {
		compType = "firmware"
	}
	if err = ValidateComponentType(compType); err != nil {
		return
	}

	vendor = NormalizeCPEToken(in.Vendor)
	if err = ValidateVendorOrProduct("vendor", vendor); err != nil {
		return
	}

	product = NormalizeCPEToken(in.Product)
	if err = ValidateVendorOrProduct("product", product); err != nil {
		return
	}

	version = strings.TrimSpace(in.Version)
	if err = ValidateVersion("version", version); err != nil {
		return
	}

	if strings.TrimSpace(in.TargetFixVersion) != "" {
		if err = ValidateVersion("target_fix_version", in.TargetFixVersion); err != nil {
			return
		}
	}

	for _, chk := range []struct {
		name string
		val  string
		max  int
	}{
		{"device_name", in.DeviceName, 120},
		{"hostname", in.Hostname, 120},
		{"hardware_model", in.HardwareModel, 120},
		{"serial_number", in.SerialNumber, 120},
		{"eol_slug", in.EOLSlug, 64},
		{"notes", in.Notes, 500},
	} {
		if err = ValidateSafeField(chk.name, chk.val, chk.max); err != nil {
			return
		}
	}

	if strings.TrimSpace(in.CPE23URI) != "" {
		cpe23, err = ValidateAndNormalizeCPE23(in.CPE23URI)
		if err != nil {
			return
		}
	} else {
		cpe23 = BuildCPE23(compType, vendor, product, version)
	}

	eolDate, err = parseDateOpt(in.EOLDate)
	return
}

// POST /inventory/devices
func CreateInventoryDevice(c *gin.Context) {
	var in inventoryInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	compType, vendor, product, version, cpe23, eolDate, err := validateAndPrepareInput(&in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	db := config.DB()
	key := MakeInventoryKey(in.HostIP, vendor, product, compType)

	var item entity.AppDeviceInventory
	findErr := db.Where("inventory_key = ?", key).First(&item).Error
	oldVersion := ""
	if findErr == nil {
		oldVersion = item.Version
		item.Hostname = strings.TrimSpace(in.Hostname)
		item.DeviceName = strings.TrimSpace(in.DeviceName)
		item.HardwareModel = strings.TrimSpace(in.HardwareModel)
		item.SerialNumber = strings.TrimSpace(in.SerialNumber)
		item.Version = version
		item.TargetFixVersion = strings.TrimSpace(in.TargetFixVersion)
		item.CPE23URI = cpe23
		item.EOLSlug = strings.TrimSpace(in.EOLSlug)
		if eolDate != nil {
			item.EOLDate = eolDate
		}
		item.Notes = strings.TrimSpace(in.Notes)
		item.Source = "manual"
	} else {
		item = entity.AppDeviceInventory{
			InventoryKey:     key,
			HostIP:           in.HostIP,
			Hostname:         strings.TrimSpace(in.Hostname),
			DeviceName:       strings.TrimSpace(in.DeviceName),
			HardwareModel:    strings.TrimSpace(in.HardwareModel),
			SerialNumber:     strings.TrimSpace(in.SerialNumber),
			ComponentType:    compType,
			Vendor:           vendor,
			Product:          product,
			Version:          version,
			TargetFixVersion: strings.TrimSpace(in.TargetFixVersion),
			CPE23URI:         cpe23,
			EOLSlug:          strings.TrimSpace(in.EOLSlug),
			EOLDate:          eolDate,
			Source:           "manual",
			Notes:            strings.TrimSpace(in.Notes),
		}
		if err := db.Create(&item).Error; err != nil {
			services.RespondInternalError(c, err)
			return
		}
	}

	if err := EvaluateInventoryItem(db, &item, oldVersion); err != nil {
		services.RespondInternalError(c, err)
		return
	}

	audit.Log(c, "inventory.upserted", "device_inventory", fmt.Sprintf("%d", item.ID),
		fmt.Sprintf("saved inventory %s %s v%s for host %s (urgency=%s)", item.Vendor, item.Product, item.Version, item.HostIP, item.PatchUrgency))

	c.JSON(http.StatusCreated, gin.H{"data": item})
}

type updateInventoryInput struct {
	HostIP           *string `json:"host_ip"`
	Hostname         *string `json:"hostname"`
	DeviceName       *string `json:"device_name"`
	HardwareModel    *string `json:"hardware_model"`
	SerialNumber     *string `json:"serial_number"`
	ComponentType    *string `json:"component_type"`
	Vendor           *string `json:"vendor"`
	Product          *string `json:"product"`
	Version          *string `json:"version"`
	TargetFixVersion *string `json:"target_fix_version"`
	CPE23URI         *string `json:"cpe23_uri"`
	EOLSlug          *string `json:"eol_slug"`
	EOLDate          *string `json:"eol_date"`
	Notes            *string `json:"notes"`
}

// PATCH /inventory/devices/:id
func UpdateInventoryDevice(c *gin.Context) {
	db := config.DB()
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	var item entity.AppDeviceInventory
	if err := db.First(&item, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "inventory item not found"})
		return
	}

	var in updateInventoryInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	oldVersion := item.Version

	if in.HostIP != nil {
		if err := ValidateHostIP(*in.HostIP); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		item.HostIP = strings.TrimSpace(*in.HostIP)
	}
	if in.Hostname != nil {
		if err := ValidateSafeField("hostname", *in.Hostname, 120); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		item.Hostname = strings.TrimSpace(*in.Hostname)
	}
	if in.DeviceName != nil {
		if err := ValidateSafeField("device_name", *in.DeviceName, 120); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		item.DeviceName = strings.TrimSpace(*in.DeviceName)
	}
	if in.HardwareModel != nil {
		if err := ValidateSafeField("hardware_model", *in.HardwareModel, 120); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		item.HardwareModel = strings.TrimSpace(*in.HardwareModel)
	}
	if in.SerialNumber != nil {
		if err := ValidateSafeField("serial_number", *in.SerialNumber, 120); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		item.SerialNumber = strings.TrimSpace(*in.SerialNumber)
	}
	if in.ComponentType != nil && strings.TrimSpace(*in.ComponentType) != "" {
		if err := ValidateComponentType(*in.ComponentType); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		item.ComponentType = strings.ToLower(strings.TrimSpace(*in.ComponentType))
	}
	if in.Vendor != nil && strings.TrimSpace(*in.Vendor) != "" {
		if err := ValidateVendorOrProduct("vendor", *in.Vendor); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		item.Vendor = NormalizeCPEToken(*in.Vendor)
	}
	if in.Product != nil && strings.TrimSpace(*in.Product) != "" {
		if err := ValidateVendorOrProduct("product", *in.Product); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		item.Product = NormalizeCPEToken(*in.Product)
	}
	if in.Version != nil {
		if err := ValidateVersion("version", *in.Version); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		item.Version = strings.TrimSpace(*in.Version)
	}
	if in.TargetFixVersion != nil {
		if strings.TrimSpace(*in.TargetFixVersion) != "" {
			if err := ValidateVersion("target_fix_version", *in.TargetFixVersion); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
		}
		item.TargetFixVersion = strings.TrimSpace(*in.TargetFixVersion)
	}
	customCPESet := false
	if in.CPE23URI != nil && strings.TrimSpace(*in.CPE23URI) != "" {
		normCPE, err := ValidateAndNormalizeCPE23(*in.CPE23URI)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		item.CPE23URI = normCPE
		customCPESet = true
	}
	if in.EOLSlug != nil {
		if err := ValidateSafeField("eol_slug", *in.EOLSlug, 64); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		item.EOLSlug = strings.TrimSpace(*in.EOLSlug)
	}
	if in.EOLDate != nil {
		eolDate, err := parseDateOpt(in.EOLDate)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		item.EOLDate = eolDate
	}
	if in.Notes != nil {
		if err := ValidateSafeField("notes", *in.Notes, 500); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		item.Notes = strings.TrimSpace(*in.Notes)
	}

	item.InventoryKey = MakeInventoryKey(item.HostIP, item.Vendor, item.Product, item.ComponentType)
	item.Source = "manual"
	if !customCPESet || oldVersion != item.Version {
		item.CPE23URI = BuildCPE23(item.ComponentType, item.Vendor, item.Product, item.Version)
	}

	if err := EvaluateInventoryItem(db, &item, oldVersion); err != nil {
		services.RespondInternalError(c, err)
		return
	}

	audit.Log(c, "inventory.updated", "device_inventory", fmt.Sprintf("%d", item.ID),
		fmt.Sprintf("updated %s %s firmware %s -> %s on %s (urgency=%s)", item.Vendor, item.Product, oldVersion, item.Version, item.HostIP, item.PatchUrgency))

	c.JSON(http.StatusOK, gin.H{"data": item})
}

// DELETE /inventory/devices/:id
func DeleteInventoryDevice(c *gin.Context) {
	db := config.DB()
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	var item entity.AppDeviceInventory
	if err := db.First(&item, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "inventory item not found"})
		return
	}

	db.Where("inventory_id = ?", item.ID).Delete(&entity.AppInventoryVulnerability{})
	if err := db.Delete(&item).Error; err != nil {
		services.RespondInternalError(c, err)
		return
	}

	audit.Log(c, "inventory.deleted", "device_inventory", fmt.Sprintf("%d", id),
		fmt.Sprintf("deleted inventory %s %s v%s (%s)", item.Vendor, item.Product, item.Version, item.HostIP))

	c.JSON(http.StatusOK, gin.H{"message": "deleted"})
}

// POST /inventory/import
func BulkImportInventory(c *gin.Context) {
	var body struct {
		Items []inventoryInput `json:"items" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(body.Items) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no items provided"})
		return
	}
	if len(body.Items) > 500 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bulk import capped at 500 items per request"})
		return
	}

	db := config.DB()
	imported := 0

	for _, in := range body.Items {
		vendor := NormalizeCPEToken(in.Vendor)
		product := NormalizeCPEToken(in.Product)
		version := strings.TrimSpace(in.Version)
		if vendor == "" || product == "" || version == "" {
			continue
		}
		compType := strings.ToLower(strings.TrimSpace(in.ComponentType))
		if compType == "" {
			compType = "firmware"
		}
		key := MakeInventoryKey(in.HostIP, vendor, product, compType)
		eolDate, _ := parseDateOpt(in.EOLDate)

		var item entity.AppDeviceInventory
		if err := db.Where("inventory_key = ?", key).First(&item).Error; err == nil {
			oldVer := item.Version
			item.Version = version
			if in.DeviceName != "" {
				item.DeviceName = in.DeviceName
			}
			if in.HardwareModel != "" {
				item.HardwareModel = in.HardwareModel
			}
			if in.Hostname != "" {
				item.Hostname = in.Hostname
			}
			if eolDate != nil {
				item.EOLDate = eolDate
			}
			item.Source = "csv_import"
			_ = EvaluateInventoryItem(db, &item, oldVer)
			imported++
		} else {
			item = entity.AppDeviceInventory{
				InventoryKey:  key,
				HostIP:        strings.TrimSpace(in.HostIP),
				Hostname:      strings.TrimSpace(in.Hostname),
				DeviceName:    strings.TrimSpace(in.DeviceName),
				HardwareModel: strings.TrimSpace(in.HardwareModel),
				SerialNumber:  strings.TrimSpace(in.SerialNumber),
				ComponentType: compType,
				Vendor:        vendor,
				Product:       product,
				Version:       version,
				CPE23URI:      strings.TrimSpace(in.CPE23URI),
				EOLSlug:       strings.TrimSpace(in.EOLSlug),
				EOLDate:       eolDate,
				Source:        "csv_import",
				Notes:         in.Notes,
			}
			if err := db.Create(&item).Error; err == nil {
				_ = EvaluateInventoryItem(db, &item, "")
				imported++
			}
		}
	}

	audit.Log(c, "inventory.bulk_imported", "device_inventory", "", fmt.Sprintf("imported %d inventory item(s)", imported))
	c.JSON(http.StatusOK, gin.H{
		"imported": imported,
		"summary":  ComputeSummary(),
	})
}

// POST /inventory/sync-openvas
func TriggerOpenVASSync(c *gin.Context) {
	overwrite := c.Query("overwrite") == "true"
	n, err := SyncFromOpenVAS(overwrite)
	if err != nil {
		services.RespondInternalError(c, err)
		return
	}
	audit.Log(c, "inventory.synced_openvas", "device_inventory", "", fmt.Sprintf("synced %d inventory item(s) from OpenVAS", n))
	c.JSON(http.StatusOK, gin.H{
		"synced":  n,
		"summary": ComputeSummary(),
	})
}

// POST /inventory/evaluate
func TriggerReevaluateAll(c *gin.Context) {
	count := ReevaluateAllInventory()
	audit.Log(c, "inventory.reevaluated", "device_inventory", "", fmt.Sprintf("re-evaluated %d inventory item(s)", count))
	c.JSON(http.StatusOK, gin.H{
		"evaluated": count,
		"summary":   ComputeSummary(),
	})
}

// ListByHostIP returns all inventory items and their matched vulnerabilities for a single host IP.
func ListByHostIP(hostIP string) []entity.AppDeviceInventory {
	db := config.DB()
	if db == nil || strings.TrimSpace(hostIP) == "" {
		return []entity.AppDeviceInventory{}
	}
	var list []entity.AppDeviceInventory
	db.Preload("Vulnerabilities").
		Where("host_ip = ?", strings.TrimSpace(hostIP)).
		Order("max_risk_score DESC, id ASC").
		Find(&list)
	if list == nil {
		return []entity.AppDeviceInventory{}
	}
	return list
}
