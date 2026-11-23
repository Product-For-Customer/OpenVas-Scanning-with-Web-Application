package config

import (
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/Tawunchai/openvas/entity"
	"github.com/Tawunchai/openvas/services"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var db *gorm.DB

func DB() *gorm.DB {
	return db
}

func ConnectDB() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "host=pg-gvm port=5432 user=pbi password=Pbi12345 dbname=gvmd sslmode=disable"
	}

	// ✅ ปิดการพิมพ์ SQL + ปิดสี
	newLogger := logger.New(
		log.New(os.Stdout, "\r\n", log.LstdFlags),
		logger.Config{
			SlowThreshold:             2 * time.Second,
			LogLevel:                  logger.Silent,
			IgnoreRecordNotFoundError: true,
			Colorful:                  false,
		},
	)

	var database *gorm.DB
	var err error

	maxRetries := 20
	retryDelay := 2 * time.Second

	for i := 1; i <= maxRetries; i++ {
		database, err = gorm.Open(postgres.Open(dsn), &gorm.Config{
			Logger: newLogger,
		})

		if err == nil {
			sqlDB, err2 := database.DB()
			if err2 == nil {
				sqlDB.SetMaxIdleConns(5)
				sqlDB.SetMaxOpenConns(20)
				sqlDB.SetConnMaxLifetime(30 * time.Minute)

				if pingErr := sqlDB.Ping(); pingErr == nil {
					db = database
					fmt.Println("✅ Database connected successfully")
					return
				} else {
					err = pingErr
				}
			} else {
				err = err2
			}
		}

		log.Printf("⏳ DB not ready (attempt %d/%d): %v\n", i, maxRetries, err)
		time.Sleep(retryDelay)
	}

	log.Fatalf("❌ failed to connect to PostgreSQL after %d attempts: %v", maxRetries, err)
}

// ✅ สร้างตารางจาก Entity
func SetupDatabase() {
	if db == nil {
		log.Fatal("❌ database is nil, call ConnectDB() before SetupDatabase()")
	}

	err := db.AutoMigrate(
		&entity.OTP{},
		&entity.AppRole{},
		&entity.AppRolePermission{},
		&entity.AppUser{},
		&entity.SendEmail{},
		&entity.AppLineMaster{},
		&entity.AppNotification{},
		&entity.AppStatusNotify{},
		&entity.AppHistoryNotify{},
		&entity.AppDiagram{},
		&entity.AppDiagramNode{},
		&entity.AppLocation{},
		&entity.AppReport{},
		&entity.AppKEVCache{},
		&entity.AppNVDCache{},
		&entity.AppAssetCriticality{},
		&entity.AppEPSSCache{},
		&entity.SystemConfig{},
		&entity.AutoScanSchedule{},
		&entity.FeedUpdateSchedule{},
		&entity.AuditLog{},
		&entity.AppDiscoveredHost{},
		&entity.AppWebScanTarget{},
		&entity.AppWebScanResult{},
		&entity.AppWebScanFinding{},
		&entity.AppEOLCache{},
		&entity.AppReportDigestSchedule{},
		&entity.AppExploitIntelCache{},
		&entity.AppRemediation{},
		&entity.AppRemediationNote{},
		&entity.AppCopilotSession{},
		&entity.AppCopilotMessage{},
		&entity.AppDeviceInventory{},
		&entity.AppInventoryVulnerability{},
		&entity.AppCPEMatchCache{},
	)
	if err != nil {
		log.Fatalf("❌ AutoMigrate failed: %v", err)
	}

	ensureAuditLogIndexes()
	dropDeprecatedTables()

	fmt.Println("✅ AutoMigrate completed")
}

// dropDeprecatedTables removes tables from features that were fully removed, so
// they don't linger as orphans after their entity/code was deleted. AutoMigrate
// never drops tables on its own. DROP TABLE IF EXISTS makes this idempotent and
// a cheap no-op once the tables are gone.
//   - app_nuclei_scan_results / app_nuclei_findings: the Nuclei template
//     scanner was removed 2026-07-07.
// Safe to delete this function once every deployment has started at least once
// after that date.
func dropDeprecatedTables() {
	if err := db.Exec(`DROP TABLE IF EXISTS app_nuclei_findings, app_nuclei_scan_results`).Error; err != nil {
		log.Printf("⚠️ could not drop deprecated nuclei tables: %v", err)
	}
}

// ensureAuditLogIndexes adds an index on audit_logs.created_at. GORM's
// AutoMigrate doesn't add one automatically since CreatedAt comes from the
// embedded gorm.Model (no per-field tag possible there), but ListAuditLogs
// always filters/orders by created_at — as the table grows over a long
// deployment lifetime, an unindexed created_at makes that query (and the
// retention cleanup below) progressively slower. CREATE INDEX IF NOT EXISTS
// makes this safe to run on every startup.
func ensureAuditLogIndexes() {
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_audit_logs_created_at ON audit_logs (created_at)`).Error; err != nil {
		log.Printf("⚠️ failed to create audit_logs created_at index: %v", err)
	}
}

// =========================
// Helper: เช็คว่าตารางมีข้อมูลแล้วหรือยัง
// ถ้ามีอย่างน้อย 1 row = true
// =========================
func tableHasAnyRows(model interface{}) bool {
	if db == nil {
		log.Fatal("❌ database is nil, call ConnectDB() before tableHasAnyRows()")
	}

	var count int64
	if err := db.Model(model).Count(&count).Error; err != nil {
		log.Fatalf("❌ failed to count rows for %T: %v", model, err)
	}

	return count > 0
}

// =========================
// Helper: หา Role ตามชื่อ
// =========================
func getRoleByName(roleName string) (*entity.AppRole, error) {
	var role entity.AppRole
	if err := db.Where("role = ?", roleName).First(&role).Error; err != nil {
		return nil, err
	}
	return &role, nil
}

// defaultRolePermission is one row of the built-in default permission matrix.
type defaultRolePermission struct {
	category  string
	canView   bool
	canManage bool
}

// defaultPermissionsByRole mirrors the pre-existing hardcoded access levels
// (readonly.go's old operatorAllowedPaths + the frontend route tables) so
// nothing regresses for the 2 auto-seeded roles on the first deploy of the
// dynamic permission system. Operator/Auditor are no longer auto-seeded (see
// SeedDatabase), so they're not listed here — an admin creating them by hand
// via /admin/roles picks their permissions explicitly instead.
var defaultPermissionsByRole = map[string][]defaultRolePermission{
	"admin": {
		{"dashboard", true, true},
		{"threat_intel", true, true},
		{"reports_diagrams", true, true},
		{"user_management", true, true},
		{"line_management", true, true},
		{"line_settings", true, true},
		{"audit_log", true, false},
	},
	"user": {
		{"dashboard", true, false}, // also covers the Calendar page
		{"reports_diagrams", true, false},
	},
}

// seedDefaultRolePermissions gives each auto-seeded role its default
// permission matrix, but ONLY the first time — if a role already has any
// AppRolePermission rows (because an admin customized it, or this ran
// before), it's left untouched so restarts never clobber admin edits.
func seedDefaultRolePermissions() {
	for roleName, perms := range defaultPermissionsByRole {
		role, err := getRoleByName(strings.ToUpper(roleName[:1]) + roleName[1:])
		if err != nil {
			continue
		}
		var count int64
		db.Model(&entity.AppRolePermission{}).Where("app_role_id = ?", role.ID).Count(&count)
		if count > 0 {
			continue // already has a matrix (seeded before, or admin customized it)
		}
		for _, p := range perms {
			db.Create(&entity.AppRolePermission{
				AppRoleID: role.ID, Category: p.category, CanView: p.canView, CanManage: p.canManage,
			})
		}
		fmt.Printf("✅ Seeded default permissions for role: %s\n", role.Role)
	}
}

// migrateMergedPermissionCategories folds any leftover AppRolePermission rows
// under the old "scan_management"/"risk_scoring" category keys into their
// 2026-07-03 replacements ("threat_intel"/"dashboard") for every role —
// custom roles included, not just Admin/User. View/Manage are OR'd into
// whatever the target category already had so nothing a role could already
// do is lost. Idempotent: runs on every startup but no-ops once no legacy
// rows remain.
func migrateMergedPermissionCategories() {
	merges := map[string]string{
		"scan_management": "threat_intel",
		"risk_scoring":     "dashboard",
	}
	for oldCategory, newCategory := range merges {
		var oldRows []entity.AppRolePermission
		if err := db.Where("category = ?", oldCategory).Find(&oldRows).Error; err != nil {
			log.Printf("⚠️ failed to load legacy %q permission rows: %v", oldCategory, err)
			continue
		}
		for _, old := range oldRows {
			var target entity.AppRolePermission
			err := db.Where("app_role_id = ? AND category = ?", old.AppRoleID, newCategory).First(&target).Error
			switch {
			case err == nil:
				target.CanView = target.CanView || old.CanView
				target.CanManage = target.CanManage || old.CanManage
				if saveErr := db.Save(&target).Error; saveErr != nil {
					log.Printf("⚠️ failed to merge %q into %q for role %d: %v", oldCategory, newCategory, old.AppRoleID, saveErr)
					continue
				}
			case err == gorm.ErrRecordNotFound:
				target = entity.AppRolePermission{
					AppRoleID: old.AppRoleID, Category: newCategory,
					CanView: old.CanView, CanManage: old.CanManage,
				}
				if createErr := db.Create(&target).Error; createErr != nil {
					log.Printf("⚠️ failed to create merged %q row for role %d: %v", newCategory, old.AppRoleID, createErr)
					continue
				}
			default:
				log.Printf("⚠️ failed to look up %q row for role %d: %v", newCategory, old.AppRoleID, err)
				continue
			}
			if delErr := db.Unscoped().Delete(&entity.AppRolePermission{}, old.ID).Error; delErr != nil {
				log.Printf("⚠️ failed to delete legacy %q row (role %d): %v", oldCategory, old.AppRoleID, delErr)
			}
		}
		if len(oldRows) > 0 {
			fmt.Printf("✅ Migrated %d legacy %q permission row(s) into %q\n", len(oldRows), oldCategory, newCategory)
		}
	}
}

// backfillCategoryFrom copies View/Manage forward from every role's
// sourceCategory row into its targetCategory row (OR'd, created if missing)
// without touching or deleting the source row. Used when a category is split
// in two and the source keeps gating part of what it always gated — so
// unlike migrateMergedPermissionCategories's merge-and-delete, this is a
// one-way, non-destructive copy. Idempotent: a role whose target access
// already covers its source access is skipped. Returns how many roles were
// touched, for the caller to log with its own context.
func backfillCategoryFrom(sourceCategory, targetCategory string) int {
	var sourceRows []entity.AppRolePermission
	if err := db.Where("category = ?", sourceCategory).Find(&sourceRows).Error; err != nil {
		log.Printf("⚠️ failed to load %q rows for %q backfill: %v", sourceCategory, targetCategory, err)
		return 0
	}
	migrated := 0
	for _, r := range sourceRows {
		if !r.CanView && !r.CanManage {
			continue
		}
		var target entity.AppRolePermission
		err := db.Where("app_role_id = ? AND category = ?", r.AppRoleID, targetCategory).First(&target).Error
		switch {
		case err == nil:
			needView := r.CanView && !target.CanView
			needManage := r.CanManage && !target.CanManage
			if !needView && !needManage {
				continue // target already covers everything source granted
			}
			target.CanView = target.CanView || r.CanView
			target.CanManage = target.CanManage || r.CanManage
			if saveErr := db.Save(&target).Error; saveErr != nil {
				log.Printf("⚠️ failed to backfill %q for role %d: %v", targetCategory, r.AppRoleID, saveErr)
				continue
			}
		case err == gorm.ErrRecordNotFound:
			target = entity.AppRolePermission{AppRoleID: r.AppRoleID, Category: targetCategory, CanView: r.CanView, CanManage: r.CanManage}
			if createErr := db.Create(&target).Error; createErr != nil {
				log.Printf("⚠️ failed to create %q row for role %d: %v", targetCategory, r.AppRoleID, createErr)
				continue
			}
		default:
			log.Printf("⚠️ failed to look up %q row for role %d: %v", targetCategory, r.AppRoleID, err)
			continue
		}
		migrated++
	}
	return migrated
}

// migrateReportsIntoDashboard backfills the "dashboard" category for any role
// that already had "reports_diagrams" access, from the 2026-07-03 split of
// Report + Compliance routes out of "reports_diagrams" into "dashboard"
// (Diagrams/Locations stayed under "reports_diagrams", just relabeled).
func migrateReportsIntoDashboard() {
	if n := backfillCategoryFrom("reports_diagrams", "dashboard"); n > 0 {
		fmt.Printf("✅ Backfilled dashboard access for %d role(s) from reports_diagrams (Report/Compliance category split)\n", n)
	}
}

// migrateLineSettingsSplit backfills the new "line_management" category for
// any role that already had "line_settings" access, from the 2026-07-03
// split of LINE bot/notification routes out of "line_settings" into
// "line_management" ("line_settings" kept only /settings + /password-policy).
func migrateLineSettingsSplit() {
	if n := backfillCategoryFrom("line_settings", "line_management"); n > 0 {
		fmt.Printf("✅ Backfilled line_management access for %d role(s) from line_settings (Line Management category split)\n", n)
	}
}

// migrateDashboardManageMirrorsView normalizes existing "dashboard" rows for
// the 2026-07-03 change making dashboard.CanManage always mirror
// dashboard.CanView (see entity.PermissionCategory.ManageMirrorsView) —
// otherwise a role saved before this change could be stuck with
// View=true/Manage=false until an admin happened to re-save it.
func migrateDashboardManageMirrorsView() {
	if err := db.Model(&entity.AppRolePermission{}).
		Where("category = ? AND can_manage <> can_view", "dashboard").
		Update("can_manage", gorm.Expr("can_view")).Error; err != nil {
		log.Printf("⚠️ failed to normalize dashboard can_manage: %v", err)
	}
}

// migrateUniqueEmailIndex adds a case-insensitive unique index on
// app_users.email (excluding soft-deleted rows, so re-registering an email
// whose old account was deleted still works). There was previously no unique
// constraint at all, so two signups racing each other — or simply typing the
// same address with different casing — could create duplicate accounts for
// the same email. Runs every boot; safely does nothing once the index
// exists. If duplicates already exist in an existing install, it logs them
// and skips creating the index rather than crashing startup — clean those up
// manually, then restart, to get the constraint enforced.
func migrateUniqueEmailIndex() {
	type dupeRow struct {
		EmailLower string
		Count      int
	}
	var dupes []dupeRow
	if err := db.Raw(`
		SELECT LOWER(email) AS email_lower, COUNT(*) AS count
		FROM app_users
		WHERE deleted_at IS NULL
		GROUP BY LOWER(email)
		HAVING COUNT(*) > 1
	`).Scan(&dupes).Error; err != nil {
		log.Printf("⚠️ failed to check for duplicate emails before adding unique index: %v", err)
		return
	}
	if len(dupes) > 0 {
		emails := make([]string, 0, len(dupes))
		for _, d := range dupes {
			emails = append(emails, d.EmailLower)
		}
		log.Printf("⚠️ skipping unique email index — duplicate email(s) already exist: %s (resolve manually, then restart)", strings.Join(emails, ", "))
		return
	}
	if err := db.Exec(`
		CREATE UNIQUE INDEX IF NOT EXISTS idx_app_users_email_lower
		ON app_users (LOWER(email))
		WHERE deleted_at IS NULL
	`).Error; err != nil {
		log.Printf("⚠️ failed to create unique email index: %v", err)
	}
}

// =========================
// Helper: หา StatusNotify ตามชื่อ
// =========================
func getStatusByName(statusName string) (*entity.AppStatusNotify, error) {
	var status entity.AppStatusNotify
	if err := db.Where("status = ?", statusName).First(&status).Error; err != nil {
		return nil, err
	}
	return &status, nil
}

// =========================
// Helper: หา LineMaster ตัวแรก
// =========================
func getFirstLineMaster() (*entity.AppLineMaster, error) {
	var lineMaster entity.AppLineMaster
	if err := db.First(&lineMaster).Error; err != nil {
		return nil, err
	}
	return &lineMaster, nil
}

// =========================
// Helper: หา AppUser ตัวแรก
// =========================
func getFirstAppUser() (*entity.AppUser, error) {
	var appUser entity.AppUser
	if err := db.Order("id asc").First(&appUser).Error; err != nil {
		return nil, err
	}
	return &appUser, nil
}

func SeedDatabase() {
	if db == nil {
		log.Fatal("❌ database is nil, call ConnectDB() before SeedDatabase()")
	}

	// =========================
	// Seed Roles
	// เช็คทีละ role แทนที่จะข้ามทั้งตาราง — deploy ที่มีข้อมูลอยู่แล้วก็ยังได้
	// role ใหม่ที่เพิ่มเข้ามาทีหลัง (ถ้ามี)
	//
	// Only Admin and User are auto-seeded — with the dynamic role/permission
	// system, Operator/Auditor (and any other role) are created on demand via
	// the Role Management UI (/admin/roles) instead of being force-created on
	// every startup.
	// =========================
	for _, roleName := range []string{"Admin", "User"} {
		if _, err := getRoleByName(roleName); err == nil {
			continue // มีอยู่แล้ว
		}
		if err := db.Create(&entity.AppRole{Role: roleName, IsBuiltIn: true}).Error; err != nil {
			log.Fatalf("❌ failed to seed AppRole %q: %v", roleName, err)
		}
		fmt.Printf("✅ Seeded AppRole: %s\n", roleName)
	}

	// Backfill IsBuiltIn for deployments that seeded these roles before the
	// dynamic permission system existed (harmless no-op otherwise). Operator/
	// Auditor are included here too so any leftover rows from an earlier run
	// keep their original IsBuiltIn flag — they just won't be recreated if
	// an admin deletes them now.
	db.Model(&entity.AppRole{}).
		Where("LOWER(role) IN ?", []string{"admin", "user", "operator", "auditor"}).
		Update("is_built_in", true)

	migrateMergedPermissionCategories()
	migrateReportsIntoDashboard()
	migrateLineSettingsSplit()
	migrateDashboardManageMirrorsView()
	migrateUniqueEmailIndex()
	seedDefaultRolePermissions()

	// =========================
	// Seed AppUser
	// ถ้ามีข้อมูลแล้ว ข้ามทั้งตาราง
	// =========================
	if tableHasAnyRows(&entity.AppUser{}) {
		fmt.Println("⏭️ Skip seeding AppUser: table already has data")
	} else {
		adminRole, errAdminRole := getRoleByName("Admin")
		userRole, errUserRole := getRoleByName("User")

		if errAdminRole != nil || errUserRole != nil {
			log.Println("⚠️ Skip seeding AppUser: required AppRole records not found")
		} else {
			adminPassword, err := services.HashPassword("12345678")
			if err != nil {
				log.Fatalf("❌ failed to hash admin password: %v", err)
			}

			userPassword, err := services.HashPassword("12345678")
			if err != nil {
				log.Fatalf("❌ failed to hash user password: %v", err)
			}

			users := []entity.AppUser{
				{
					Email:       "admin@got.co.th",
					Password:    adminPassword,
					FirstName:   "Tawunchai",
					LastName:    "Burakhon",
					Profile:     "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAWgAAAFoCAMAAABNO5HnAAACWFBMVEUAAAAiICwqJzNQUVcjISwTFCY/KS9CLC8lHyojGiJIMkBVOUdELTlHLS5OO0IfGCIhIjJdO0NONksvLD0/MkM9KzxLNUwfHzYSFSlFNVApITMeITw3Kj0vJz1jPUA/M1QjKUsWHDhaODZqQD9WNzYUFywXJU1nPj4SHkAQH0c4MlcyMlgRI1AoOFg/KjdJMTEfLFYPI1SSlp45KDclM1w1JjYxJDUyISgvIzQoGyaaiIKrmJGHcGhjTUjm0r3+6MH84r352rTkwbDHrZw7Jyz+37H+3a+Se3BwWlNfVWCAeIDNuqn+7Mr+26v+2an+1qb+06P5zqV6Y17XvLfdxcN4a2wkITa1qKr15cn+0aD+z567k37yyLHqtqTmtafitav+zJz+ypv9x5jxwafttaH+5rv/4bT9xpf+xJf+wJX9vpf7u5jzt5z2t5vvtaDetq/4t5b/47f+wpTJsrhiXW33378XFyn6v5BaWHNgX3pQTWW6tLH7upPrrpXx3b/13bz337v03b34uIvyqIj0q4rsqI7spIfnnX7jp5fnp5Lgsp2jp7GprLfCrK6Ej567fmT9vJKgcV/ZqqL68+rQra73sIjfkG/YhGTSc1UrQmjaell3jabeqJwpQm9EX4JcdZCYrL92lrsmT4E9U4KEpcWKqMVZbpY8YZM6ZqInVpY4ZKEsW5p8n8SLq8lpgqRbXX9IU307Z6SdscWatMyHqcidts4+aqYxXp1EcaunvtJVYYlJbqF3msFIcqxQerBSWYFSVnxukr5TfLJojbhchLRjiLVfhbVVb5FPMxkYAAAAyHRSTlMAGikED6XhplJu////yP+KPP//af/////A///////////+///q3P////////+M/////xn//v/////////////////////////////////////////////////////////////////////////////////////9//////8v//9awuCI////////////d7ThTP/////////////H/8X/+6Jw3f/9/////v7////////+////8v//////////////////////////2GpaJYcAACnNSURBVHja7MFFAQJAAACwc7/+dSEC+tsWAAAAAAAAAAAAAAAAAIB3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",
					PhoneNumber: "0611460860",
					Location:    "Get on technology",
					Position:    "Network Engineer",
					AppRoleID:   adminRole.ID,
				},
				{
					Email:       "user@got.co.th",
					Password:    userPassword,
					FirstName:   "Guest",
					LastName:    "User",
					Profile:     "data:image/jpeg;base64,/9j/4QEaRXhpZgAATU0AKgAAAAgACQEOAAIAAAAcAAAAegESAAMAAAABAAEAAAEaAAUAAAABAAAAwAEbAAUAAAABAAAAyAEoAAMAAAABAAIAAAE7AAIAAAAHAAAAlgITAAMAAAABAAEAAIKYAAIAAAAhAAAAnodpAAQAAAABAAAA0AAAAABQcm9maWxlIGljb24gaW4gQ29sb3Igc3R5bGUASWNvbnM4AADCqSBDb3B5cmlnaHQgSWNvbnM4IC0gaWNvbnM4LmNvbQAAAAAASAAAAAEAAABIAAAAAQAFkAAABwAAAAQwMjEwoAAABwAAAAQwMTAwoAEAAwAAAAH//wAAoAIABAAAAAEAAASwoAMABAAAAAEAAASwAAAAAP/hFBNodHRwOi8vbnMuYWRvYmUuY29tL3hhcC8xLjAvADw/eHBhY2tldCBiZWdpbj0n77u/JyBpZD0nVzVNME1wQ2VoaUh6cmVTek5UY3prYzlkJz8+Cjx4OnhtcG1ldGEgeG1sbnM6eD0nYWRvYmU6bnM6bWV0YS8nIHg6eG1wdGs9J0ltYWdlOjpFeGlmVG9vbCAxMy4zNSc+CjxyZGY6UkRGIHhtbG5zOnJkZj0naHR0cDovL3d3dy53My5vcmcvMTk5OS8wMi8yMi1yZGYtc3ludGF4LW5zIyc+CgogPHJkZjpEZXNjcmlwdGlvbiByZGY6YWJvdXQ9JycKICB4bWxuczpkYz0naHR0cDovL3B1cmwub3JnL2RjL2VsZW1lbnRzLzEuMS8nPgogIDxkYzpjcmVhdG9yPgogICA8cmRmOlNlcT4KICAgIDxyZGY6bGk+SWNvbnM4PC9yZGY6bGk+CiAgIDwvcmRmOlNlcT4KICA8L2RjOmNyZWF0b3I+CiAgPGRjOmRlc2NyaXB0aW9uPgogICA8cmRmOkFsdD4KICAgIDxyZGY6bGkgeG1sOmxhbmc9J3gtZGVmYXVsdCc+UHJvZmlsZSBpY29uIGluIENvbG9yIHN0eWxlPC9yZGY6bGk+CiAgIDwvcmRmOkFsdD4KICA8L2RjOmRlc2NyaXB0aW9uPgogIDxkYzpyaWdodHM+CiAgIDxyZGY6QWx0PgogICAgPHJkZjpsaSB4bWw6bGFuZz0neC1kZWZhdWx0Jz7CqSBDb3B5cmlnaHQgSWNvbnM4IC0gaWNvbnM4LmNvbTwvcmRmOmxpPgogICA8L3JkZjpBbHQ+CiAgPC9kYzpyaWdodHM+CiA8L3JkZjpEZXNjcmlwdGlvbj4KCiA8cmRmOkRlc2NyaXB0aW9uIHJkZjphYm91dD0nJwogIHhtbG5zOnBob3Rvc2hvcD0naHR0cDovL25zLmFkb2JlLmNvbS9waG90b3Nob3AvMS4wLyc+CiAgPHBob3Rvc2hvcDpDcmVkaXQ+SW1hZ2UgZnJvbSBpY29uczguY29tPC9waG90b3Nob3A6Q3JlZGl0PgogIDxwaG90b3Nob3A6RGF0ZUNyZWF0ZWQ+MjAxOS0xMS0yMVQyMTozODowNVo8L3Bob3Rvc2hvcDpEYXRlQ3JlYXRlZD4KICA8cGhvdG9zaG9wOkhlYWRsaW5lPlByb2ZpbGUgaWNvbiBpbiBDb2xvciBzdHlsZTwvcGhvdG9zaG9wOkhlYWRsaW5lPgogIDxwaG90b3Nob3A6SW5zdHJ1Y3Rpb25zPkltYWdlIGNyZWF0ZWQgYnkgaWNvbnM4LmNvbS4gVXNlIGFuZCBjb3B5aW5nIGFyZSBwZXJtaXR0ZWQgd2l0aCBhdHRyaWJ1dGlvbiwgaW5jbHVkaW5nIGEgdmlzaWJsZSBsaW5rIHRvIGh0dHBzOi8vaWNvbnM4LmNvbS48L3Bob3Rvc2hvcDpJbnN0cnVjdGlvbnM+CiAgPHBob3Rvc2hvcDpTb3VyY2U+aHR0cHM6Ly9pY29uczguY29tPC9waG90b3Nob3A6U291cmNlPgogPC9yZGY6RGVzY3JpcHRpb24+CgogPHJkZjpEZXNjcmlwdGlvbiByZGY6YWJvdXQ9JycKICB4bWxuczpwbHVzPSdodHRwOi8vbnMudXNlcGx1cy5vcmcvbGRmL3htcC8xLjAvJz4KICA8cGx1czpDb3B5cmlnaHRPd25lcj4KICAgPHJkZjpTZXE+CiAgICA8cmRmOmxpIHJkZjpwYXJzZVR5cGU9J1Jlc291cmNlJz4KICAgICA8cGx1czpDb3B5cmlnaHRPd25lcklEPmh0dHBzOi8vaWNvbnM4LmNvbTwvcGx1czpDb3B5cmlnaHRPd25lcklEPgogICAgIDxwbHVzOkNvcHlyaWdodE93bmVyTmFtZT5JY29uczg8L3BsdXM6Q29weXJpZ2h0T3duZXJOYW1lPgogICAgPC9yZGY6bGk+CiAgIDwvcmRmOlNlcT4KICA8L3BsdXM6Q29weXJpZ2h0T3duZXI+CiAgPHBsdXM6SW1hZ2VDcmVhdG9yPgogICA8cmRmOlNlcT4KICAgIDxyZGY6bGkgcmRmOnBhcnNlVHlwZT0nUmVzb3VyY2UnPgogICAgIDxwbHVzOkltYWdlQ3JlYXRvcklEPmh0dHBzOi8vaWNvbnM4LmNvbSA8L3BsdXM6SW1hZ2VDcmVhdG9ySUQ+CiAgICAgPHBsdXM6SW1hZ2VDcmVhdG9yTmFtZT5JY29uczg8L3BsdXM6SW1hZ2VDcmVhdG9yTmFtZT4KICAgIDwvcmRmOmxpPgogICA8L3JkZjpTZXE+CiAgPC9wbHVzOkltYWdlQ3JlYXRvcj4KICA8cGx1czpMaWNlbnNvcj4KICAgPHJkZjpTZXE+CiAgICA8cmRmOmxpIHJkZjpwYXJzZVR5cGU9J1Jlc291cmNlJz4KICAgICA8cGx1czpMaWNlbnNvcklEPmh0dHBzOi8vaWNvbnM4LmNvbTwvcGx1czpMaWNlbnNvcklEPgogICAgIDxwbHVzOkxpY2Vuc29yTmFtZT5JY29uczg8L3BsdXM6TGljZW5zb3JOYW1lPgogICAgIDxwbHVzOkxpY2Vuc29yVVJMPmh0dHBzOi8vaWNvbnM4LmNvbS9saWNlbnNlPC9wbHVzOkxpY2Vuc29yVVJMPgogICAgPC9yZGY6bGk+CiAgIDwvcmRmOlNlcT4KICA8L3BsdXM6TGljZW5zb3I+CiA8L3JkZjpEZXNjcmlwdGlvbj4KCiA8cmRmOkRlc2NyaXB0aW9uIHJkZjphYm91dD0nJwogIHhtbG5zOnhtcFJpZ2h0cz0naHR0cDovL25zLmFkb2JlLmNvbS94YXAvMS4wL3JpZ2h0cy8nPgogIDx4bXBSaWdodHM6VXNhZ2VUZXJtcz4KICAgPHJkZjpBbHQ+CiAgICA8cmRmOmxpIHhtbDpsYW5nPSd4LWRlZmF1bHQnPkFsbCByaWdodHMgcmVzZXJ2ZWQuIFVzZSBvZiB0aGlzIGltYWdlIHJlcXVpcmVzIGEgbGljZW5zZSBmcm9tIGljb25zOC5jb20uIE1vZGlmaWNhdGlvbiBhbmQgY29tbWVyY2lhbCB1c2UgYXJlIGFsbG93ZWQgb25seSB1bmRlciB0aGUgbGljZW5zZSB0ZXJtcy4gUmVkaXN0cmlidXRpb24gb3IgcmVzYWxlIG9mIHN0YW5kYWxvbmUgZmlsZXMgaXMgcHJvaGliaXRlZC4gQWxsIHJpZ2h0cyBiZWxvbmcgdG8gSWNvbnM4LjwvcmRmOmxpPgogICA8L3JkZjpBbHQ+CiAgPC94bXBSaWdodHM6VXNhZ2VUZXJtcz4KICA8eG1wUmlnaHRzOldlYlN0YXRlbWVudD5odHRwczovL2ljb25zOC5jb20vbGljZW5zZTwveG1wUmlnaHRzOldlYlN0YXRlbWVudD4KIDwvcmRmOkRlc2NyaXB0aW9uPgo8L3JkZjpSREY+CjwveDp4bXBtZXRhPgogICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgCiAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAKICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIAogICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgCiAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAKICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIAogICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgCiAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAKICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIAogICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgCiAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAKICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIAogICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgCiAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAKICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIAogICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgCiAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAKICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIAogICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgCiAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAKICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIAogICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgCiAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAKICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAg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",
					PhoneNumber: "0935096372",
					Location:    "Get on technology",
					Position:    "Network Engineer",
					AppRoleID:   userRole.ID,
				},
			}

			if err := db.Create(&users).Error; err != nil {
				log.Fatalf("❌ failed to seed AppUser: %v", err)
			}
			fmt.Println("✅ Seeded AppUser")
		}
	}

	// =========================
	// Seed AppReport
	// ถ้ามีข้อมูลแล้ว ข้ามทั้งตาราง
	// =========================
	if tableHasAnyRows(&entity.AppReport{}) {
		fmt.Println("⏭️ Skip seeding AppReport: table already has data")
	} else {
		report := entity.AppReport{
			CompanyName: "Get on Technology",
			Logo:        "data:image/jpeg;base64,/9j/4AAQSkZJRgABAQAAAQABAAD/4QAqRXhpZgAASUkqAAgAAAABADEBAgAHAAAAGgAAAAAAAABQaWNhc2EAAP/bAIQAAwICCAgICAgICAYICAgICAgICAgIBwgICAgICAgICAgICAgIBgcICAgGBQUFCgUGBwgJCQkFBQsNCggNBggJCAEDBAQGBQYKBgYKEAoKDQ0IDQ0KCgoICA0IDQgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgI/8AAEQgDhAOEAwEiAAIRAQMRAf/EAB0AAQABBAMBAAAAAAAAAAAAAAADAQIHCAUGCQT/xABQEAACAQMBBAYFCAULAQcEAwAAAQIDBBESBQYHIQgxQVFhcRMiMoGRFEJSkqGxwdEJIzNy8BUWGCRTVGJzgrLhJRdDRGOTovE0NWSDhNLi/8QAGwEBAAIDAQEAAAAAAAAAAAAAAAUGAwQHAgH/xABCEQACAQICBQoDBQcEAwADAAAAAQIDEQQhBRIxQVEGImFxgZGhscHREzLhFDNCUvAjYnKCkrLxFTRDohZTwiTS4v/aAAwDAQACEQMRAD8A9UwAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAUyNQBUHFbU3moUYuVSrTil18038FzOjbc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AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAH/2Q==",
		}

		if err := db.Create(&report).Error; err != nil {
			log.Fatalf("❌ failed to seed AppReport: %v", err)
		}
		fmt.Println("✅ Seeded AppReport")
	}

	// =========================
	// Seed StatusNotify
	// ถ้ามีข้อมูลแล้ว ข้ามทั้งตาราง
	// =========================
	if tableHasAnyRows(&entity.AppStatusNotify{}) {
		fmt.Println("⏭️ Skip seeding AppStatusNotify: table already has data")
	} else {
		statuses := []entity.AppStatusNotify{
			{Status: "Update Completed"},
			{Status: "No Update"},
			{Status: "Already Running"},
			{Status: "Update Failed"},
			{Status: "Status Notification"},
			{Status: "Unauthorized"},
			{Status: "Server Error"},
			{Status: "Timeout"},
		}

		if err := db.Create(&statuses).Error; err != nil {
			log.Fatalf("❌ failed to seed AppStatusNotify: %v", err)
		}
		fmt.Println("✅ Seeded AppStatusNotify")
	}

	// =========================
	// Seed SendEmail
	// ถ้ามีข้อมูลแล้ว ข้ามทั้งตาราง
	// =========================
	if tableHasAnyRows(&entity.SendEmail{}) {
		fmt.Println("⏭️ Skip seeding SendEmail: table already has data")
	} else {
		seedAppUser, err := getFirstAppUser()
		if err != nil {
			log.Println("⚠️ Skip seeding SendEmail: no AppUser found")
		} else {
			send := entity.SendEmail{
				Email:     "service@gmail.com",
				PassApp:   "serg rnko xxxx xxxx",
				AppUserID: seedAppUser.ID,
			}

			if err := db.Create(&send).Error; err != nil {
				log.Fatalf("❌ failed to seed SendEmail: %v", err)
			}
			fmt.Println("✅ Seeded SendEmail")
		}
	}

	// =========================
	// Seed HistoryNotify
	// ถ้ามีข้อมูลแล้ว ข้ามทั้งตาราง
	// =========================
	if tableHasAnyRows(&entity.AppHistoryNotify{}) {
		fmt.Println("⏭️ Skip seeding AppHistoryNotify: table already has data")
	} else {
		statusNotification, err1 := getStatusByName("Status Notification")
		updateCompleted, err2 := getStatusByName("Update Completed")
		alreadyRunning, err3 := getStatusByName("Already Running")
		updateFailed, err4 := getStatusByName("Update Failed")
		noUpdate, err5 := getStatusByName("No Update")

		if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil {
			log.Println("⚠️ Skip seeding AppHistoryNotify: required AppStatusNotify records not found")
		} else {
			histories := []entity.AppHistoryNotify{
				{
					Subject:         "Vulnerability Found",
					DateTime:        time.Now(),
					Description:     "A new vulnerability has been detected in the system.",
					AppStatusNotify: statusNotification,
				},
				{
					Subject:         "Scan Completed",
					DateTime:        time.Now(),
					Description:     "The vulnerability scan has been completed successfully.",
					AppStatusNotify: updateCompleted,
				},
				{
					Subject:         "Scan Already Running",
					DateTime:        time.Now(),
					Description:     "The scan process is already running in the system.",
					AppStatusNotify: alreadyRunning,
				},
				{
					Subject:         "Feed Update Failed",
					DateTime:        time.Now(),
					Description:     "Security feed data update failed.",
					AppStatusNotify: updateFailed,
				},
				{
					Subject:         "No Feed Update",
					DateTime:        time.Now(),
					Description:     "There is no new security feed update available.",
					AppStatusNotify: noUpdate,
				},
			}

			if err := db.Create(&histories).Error; err != nil {
				log.Fatalf("❌ failed to seed AppHistoryNotify: %v", err)
			}
			fmt.Println("✅ Seeded AppHistoryNotify")
		}
	}

	// =========================
	// Seed LineMasters
	// ถ้ามีข้อมูลแล้ว ข้ามทั้งตาราง
	// =========================
	if tableHasAnyRows(&entity.AppLineMaster{}) {
		fmt.Println("⏭️ Skip seeding AppLineMaster: table already has data")
	} else {
		seedAppUser, err := getFirstAppUser()
		if err != nil {
			log.Println("⚠️ Skip seeding AppLineMaster: no AppUser found")
		} else {
			lineMaster := entity.AppLineMaster{
				Name:        "GOT Bot",
				Description: "Testing Auto Bot send Line Alert about Vulnerability",
				Token:       "LINE_CHANNEL_ACCESS_TOKEN",
				AppUserID:   seedAppUser.ID,
			}

			if err := db.Create(&lineMaster).Error; err != nil {
				log.Fatalf("❌ failed to seed AppLineMaster: %v", err)
			}
			fmt.Println("✅ Seeded AppLineMaster")
		}
	}

	// =========================
	// Seed Notifications
	// ถ้ามีข้อมูลแล้ว ข้ามทั้งตาราง
	// =========================
	if tableHasAnyRows(&entity.AppNotification{}) {
		fmt.Println("⏭️ Skip seeding AppNotification: table already has data")
	} else {
		lineMaster, errLineMaster := getFirstLineMaster()
		seedAppUser, errAppUser := getFirstAppUser()

		if errLineMaster != nil {
			log.Println("⚠️ Skip seeding AppNotification: no AppLineMaster found")
		} else if errAppUser != nil {
			log.Println("⚠️ Skip seeding AppNotification: no AppUser found")
		} else {
			notifications := []entity.AppNotification{
				{
					Name:            "Get on Technology",
					SendID:          "Ccce70e6ebcd7e88dfa9b4049b4XXXXXX",
					Alert:           true,
					IsGroup:         true,
					AppLineMasterID: lineMaster.ID,
					AppUserID:       seedAppUser.ID,
				},
			}

			if err := db.Create(&notifications).Error; err != nil {
				log.Fatalf("❌ failed to seed AppNotification: %v", err)
			}
			fmt.Println("✅ Seeded AppNotification")
		}
	}

	// =========================
	// Seed SystemConfig: default timezone
	// ใช้ FirstOrCreate เพื่อไม่ทับค่าที่ user อาจตั้งไว้แล้ว
	// =========================
	var tzConfig entity.SystemConfig
	if err := db.Where("key = ?", "timezone").First(&tzConfig).Error; err != nil {
		tzConfig = entity.SystemConfig{Key: "timezone", Value: "Asia/Bangkok"}
		if err2 := db.Create(&tzConfig).Error; err2 != nil {
			log.Printf("⚠️ Failed to seed SystemConfig timezone: %v", err2)
		} else {
			fmt.Println("✅ Seeded SystemConfig timezone = Asia/Bangkok")
		}
	} else {
		fmt.Println("⏭️ Skip seeding SystemConfig timezone: already exists")
	}

	fmt.Println("✅ SeedDatabase completed")
}
