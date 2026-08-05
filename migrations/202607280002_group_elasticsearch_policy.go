package migrations

import (
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// migration202607280002 为 groups 表添加 elasticsearch_policy 字段
func migration202607280002() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202607280002",
		Migrate: func(tx *gorm.DB) error {
			return tx.Exec(`
				ALTER TABLE groups ADD COLUMN elasticsearch_policy TEXT
			`).Error
		},
		Rollback: func(tx *gorm.DB) error {
			return nil
		},
	}
}
