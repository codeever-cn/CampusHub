// Package migration 在同一事务中升级当前 schema。
package migration

import (
	_ "embed"
	"fmt"

	"gorm.io/gorm"
)

//go:embed 002_access.sql
var accessSQL string

//go:embed 003_roster.sql
var rosterSQL string

//go:embed 004_campus.sql
var campusSQL string

//go:embed 005_favorites.sql
var favoritesSQL string

//go:embed 006_wallet.sql
var walletSQL string

//go:embed 007_holds.sql
var holdsSQL string

//go:embed 008_orders.sql
var ordersSQL string

//go:embed 009_messages.sql
var messagesSQL string

//go:embed 010_cases.sql
var casesSQL string

//go:embed 011_catalog.sql
var catalogSQL string

//go:embed 012_governance.sql
var governanceSQL string

//go:embed 013_skills.sql
var skillsSQL string

//go:embed 014_credit.sql
var creditSQL string

//go:embed 015_bookings.sql
var bookingsSQL string

//go:embed 016_skill_moderation.sql
var skillModerationSQL string

//go:embed 017_market.sql
var marketSQL string

//go:embed 018_deliveries.sql
var deliveriesSQL string

//go:embed 019_promotion.sql
var promotionSQL string

//go:embed 020_reconciliation.sql
var reconciliationSQL string

//go:embed 021_hall.sql
var hallSQL string

//go:embed 022_console.sql
var consoleSQL string

//go:embed 023_managers.sql
var managersSQL string

//go:embed 024_student_records.sql
var studentRecordsSQL string

//go:embed 025_student_documents.sql
var studentDocumentsSQL string

//go:embed 026_campus_management.sql
var campusManagementSQL string

//go:embed 027_admin_lifecycle.sql
var adminLifecycleSQL string

//go:embed 028_student_activation.sql
var activationSQL string

//go:embed 029_catalog_deletion.sql
var catalogDeletionSQL string

//go:embed 030_admin_recycle.sql
var adminRecycleSQL string

const LatestVersion = 30

// Run 兼容空库与旧版 identity.Schema。重复执行不重建业务表。
func Run(db *gorm.DB, initial string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(72408102)").Error; err != nil {
			return err
		}
		if err := tx.Exec("CREATE TABLE IF NOT EXISTS schema_migrations(version integer PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())").Error; err != nil {
			return err
		}
		var versions []int
		if err := tx.Table("schema_migrations").Order("version").Pluck("version", &versions).Error; err != nil {
			return err
		}
		steps := [LatestVersion]string{initial, accessSQL, rosterSQL, campusSQL, favoritesSQL, walletSQL, holdsSQL, ordersSQL, messagesSQL, casesSQL, catalogSQL, governanceSQL, skillsSQL, creditSQL, bookingsSQL, skillModerationSQL, marketSQL, deliveriesSQL, promotionSQL, reconciliationSQL, hallSQL, consoleSQL, managersSQL, studentRecordsSQL, studentDocumentsSQL, campusManagementSQL, adminLifecycleSQL, activationSQL, catalogDeletionSQL, adminRecycleSQL}
		for i, v := range versions {
			if v != i+1 || v > len(steps) {
				return fmt.Errorf("迁移版本不连续或超出当前程序支持范围: %d", v)
			}
		}
		for i := len(versions); i < len(steps); i++ {
			sql := steps[i]
			if i == 0 {
				var count int
				if err := tx.Raw("SELECT count(*) FROM information_schema.tables WHERE table_schema=current_schema() AND table_name IN ('schools','accounts','applications','sessions') AND table_type='BASE TABLE'").Scan(&count).Error; err != nil {
					return err
				}
				switch count {
				case 0:
				case 4:
					// 旧库只验证结构，不重放初始化数据。
					sql = "SELECT s.code,a.id,a.school,a.role,a.number,a.password_hash,t.token_hash,t.account_id,t.expires_at,p.student_id,p.status,p.reviewer_id FROM schools s,accounts a,sessions t,applications p LIMIT 0"
				default:
					return fmt.Errorf("旧身份表不完整，停止升级")
				}
			}
			if err := tx.Exec(sql).Error; err != nil {
				return fmt.Errorf("迁移 %03d: %w", i+1, err)
			}
			if err := tx.Exec("INSERT INTO schema_migrations(version) VALUES (?)", i+1).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
