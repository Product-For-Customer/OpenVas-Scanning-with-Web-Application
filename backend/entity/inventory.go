package entity

import (
	"time"

	"gorm.io/gorm"
)

// Patch urgency tiers for device/firmware inventory items.
const (
	UrgencyImmediate = "immediate" // CISA KEV / Ransomware / Active exploit on critical asset (SLA: KEV DueDate or 3 days)
	UrgencyCritical  = "critical"  // RiskScore >= 80 or CVSS >= 9.0 or EOL with high/critical CVE (SLA: 7 days)
	UrgencyHigh      = "high"      // RiskScore 60-79 or CVSS 7.0-8.9 (SLA: 30 days)
	UrgencyNormal    = "normal"    // RiskScore < 60 or EOL without high/critical CVE (SLA: 90 days)
	UrgencyCompliant = "compliant" // No known vulnerabilities affecting this version and not EOL
)

// AppDeviceInventory tracks hardware, firmware, OS, and application product
// versions installed across hosts (or organization-wide when HostIP is a global
// watchlist item). Multiple rows per HostIP are supported so a single device
// can track its hardware/firmware alongside additional software modules.
type AppDeviceInventory struct {
	ID           uint   `gorm:"primaryKey;autoIncrement" json:"id"`
	InventoryKey string `gorm:"column:inventory_key;uniqueIndex;not null" json:"inventory_key"`

	HostIP        string `gorm:"column:host_ip;index" json:"host_ip"`
	Hostname      string `gorm:"column:hostname" json:"hostname"`
	DeviceName    string `gorm:"column:device_name" json:"device_name"`
	HardwareModel string `gorm:"column:hardware_model" json:"hardware_model"`
	SerialNumber  string `gorm:"column:serial_number" json:"serial_number"`

	// ComponentType: "firmware" | "os" | "application" | "hardware"
	ComponentType string `gorm:"column:component_type;default:'firmware';index" json:"component_type"`
	Vendor        string `gorm:"column:vendor;index" json:"vendor"`
	Product       string `gorm:"column:product;index" json:"product"`
	Version       string `gorm:"column:version" json:"version"`

	// TargetFixVersion is the recommended version to upgrade to (derived from
	// NVD versionEndExcluding or endoflife.date latest release).
	TargetFixVersion string `gorm:"column:target_fix_version" json:"target_fix_version"`
	CPE23URI         string `gorm:"column:cpe23_uri;index" json:"cpe23_uri"`

	// EOL tracking (from endoflife.date cache or manual EOLDate)
	EOLSlug            string     `gorm:"column:eol_slug" json:"eol_slug"`
	IsEOL              bool       `gorm:"column:is_eol;default:false" json:"is_eol"`
	EOLDate            *time.Time `gorm:"column:eol_date" json:"eol_date"`
	LatestCycleVersion string     `gorm:"column:latest_cycle_version" json:"latest_cycle_version"`

	// Source: "manual" | "csv_import" | "openvas_auto"
	Source string `gorm:"column:source;default:'manual'" json:"source"`
	Notes  string `gorm:"column:notes;type:text" json:"notes"`

	// Computed vulnerability & urgency summary
	VulnCount        int        `gorm:"column:vuln_count;default:0" json:"vuln_count"`
	CriticalCount    int        `gorm:"column:critical_count;default:0" json:"critical_count"`
	HighCount        int        `gorm:"column:high_count;default:0" json:"high_count"`
	KEVCount         int        `gorm:"column:kev_count;default:0" json:"kev_count"`
	ExploitCount     int        `gorm:"column:exploit_count;default:0" json:"exploit_count"`
	MaxCVSS          float64    `gorm:"column:max_cvss;default:0" json:"max_cvss"`
	MaxEPSS          float64    `gorm:"column:max_epss;default:0" json:"max_epss"`
	MaxRiskScore     float64    `gorm:"column:max_risk_score;default:0" json:"max_risk_score"`
	PatchUrgency     string     `gorm:"column:patch_urgency;index;default:'compliant'" json:"patch_urgency"`
	SLADays          int        `gorm:"column:sla_days;default:0" json:"sla_days"`
	PatchDueDate     *time.Time `gorm:"column:patch_due_date" json:"patch_due_date"`
	ComplianceStatus string     `gorm:"column:compliance_status;index;default:'compliant'" json:"compliance_status"` // compliant | warning | non_compliant
	SLANotified      bool       `gorm:"column:sla_notified;default:false" json:"sla_notified"`

	LastCheckedAt time.Time      `gorm:"column:last_checked_at" json:"last_checked_at"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     gorm.DeletedAt `gorm:"index" json:"-"`

	Vulnerabilities []AppInventoryVulnerability `gorm:"foreignKey:InventoryID" json:"vulnerabilities,omitempty"`
}

func (AppDeviceInventory) TableName() string {
	return "app_device_inventories"
}

// AppInventoryVulnerability links a specific AppDeviceInventory row to a
// matched CVE from OpenVAS scan results, CISA KEV, or NVD CPE version ranges.
type AppInventoryVulnerability struct {
	ID          uint   `gorm:"primaryKey;autoIncrement" json:"id"`
	InventoryID uint   `gorm:"column:inventory_id;index;not null" json:"inventory_id"`
	HostIP      string `gorm:"column:host_ip;index" json:"host_ip"`
	CVEID       string `gorm:"column:cve_id;index;not null" json:"cve_id"`
	VulnName    string `gorm:"column:vuln_name" json:"vuln_name"`
	Description string `gorm:"column:description;type:text" json:"description"`

	// MatchSource: "openvas_scan" | "local_kev" | "nvd_cpe"
	MatchSource          string `gorm:"column:match_source" json:"match_source"`
	AffectedVersionRange string `gorm:"column:affected_version_range" json:"affected_version_range"`
	FixedVersion         string `gorm:"column:fixed_version" json:"fixed_version"`

	CVSSScore     float64 `gorm:"column:cvss_score" json:"cvss_score"`
	SeverityLabel string  `gorm:"column:severity_label" json:"severity_label"`
	EPSSScore     float64 `gorm:"column:epss_score" json:"epss_score"`
	IsKEV         bool    `gorm:"column:is_kev" json:"is_kev"`
	IsRansomware  bool    `gorm:"column:is_ransomware" json:"is_ransomware"`
	HasExploit    bool    `gorm:"column:has_exploit" json:"has_exploit"`
	MaturityScore int     `gorm:"column:maturity_score" json:"maturity_score"`

	CompositeRiskScore float64    `gorm:"column:composite_risk_score" json:"composite_risk_score"`
	UrgencyTier        string     `gorm:"column:urgency_tier" json:"urgency_tier"` // immediate | critical | high | normal
	SLADays            int        `gorm:"column:sla_days" json:"sla_days"`
	DueDate            *time.Time `gorm:"column:due_date" json:"due_date"`
	Solution           string     `gorm:"column:solution;type:text" json:"solution"`
	RemediationID      *uint      `gorm:"column:remediation_id" json:"remediation_id"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (AppInventoryVulnerability) TableName() string {
	return "app_inventory_vulnerabilities"
}

// AppCPEMatchCache caches NVD CPE/CVE query results per (vendor, product) so
// repeated inventory evaluations work offline and respect NVD rate limits.
type AppCPEMatchCache struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	ProductKey string   `gorm:"column:product_key;uniqueIndex;not null" json:"product_key"` // vendor:product
	Data      string    `gorm:"column:data;type:text" json:"-"`                             // JSON array of cachedNVDCVEItem
	FetchedAt time.Time `gorm:"column:fetched_at" json:"fetched_at"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (AppCPEMatchCache) TableName() string {
	return "app_cpe_match_caches"
}
