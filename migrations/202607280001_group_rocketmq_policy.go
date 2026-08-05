package migrations

import (
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// migration202607280001 为 groups 表添加 rocketmq_policy 字段
func migration202607280001() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202607280001",
		Migrate: func(tx *gorm.DB) error {
			return tx.Exec(`
				ALTER TABLE groups ADD COLUMN rocketmq_policy TEXT
			`).Error
		},
		Rollback: func(tx *gorm.DB) error {
			return nil
		},
	}
}
