// Package migration 在同一事务中升级当前 schema。
package migration

import (
	_ "embed"
	"fmt"

	"gorm.io/gorm"
)

//go:embed 002_access.sql
var accessSQL string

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
		steps := []string{initial, accessSQL}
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
