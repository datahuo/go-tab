// Package database 提供公开核心的数据库迁移命名空间契约。
package database

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Namespace 是独立的数据库迁移版本域。
type Namespace string

const (
	Core     Namespace = "core"
	Pro      Namespace = "pro"
	Customer Namespace = "customer"
)

// Set 描述一个版本域的迁移目标。Models 只放业务模型，台账模型由迁移器补充。
type Set struct {
	Namespace Namespace
	Version   int
	Models    []interface{}
}

// Migration 是 core 命名空间的版本台账。
type Migration struct {
	Version     int       `gorm:"primaryKey;autoIncrement:false;comment:schema版本号" json:"version"`
	AppliedAt   time.Time `gorm:"not null;comment:应用时间" json:"applied_at"`
	Description string    `gorm:"size:255;not null;comment:版本描述" json:"description"`
}

func (Migration) TableName() string { return "schema_migrations" }

// ProMigration 是 pro 命名空间的版本台账。
type ProMigration struct{ Migration }

func (ProMigration) TableName() string { return "schema_migrations_pro" }

// CustomerMigration 是 customer 命名空间的版本台账。
type CustomerMigration struct{ Migration }

func (CustomerMigration) TableName() string { return "schema_migrations_customer" }

// Normalize 校验命名空间、版本和模型，并返回不可变副本。
func Normalize(db *gorm.DB, set Set) (Set, error) {
	if db == nil {
		return Set{}, fmt.Errorf("数据库未初始化")
	}
	set.Namespace = normalizeNamespace(set.Namespace)
	switch set.Namespace {
	case Core, Pro, Customer:
	default:
		return Set{}, fmt.Errorf("未知 schema 命名空间 %q", set.Namespace)
	}
	if set.Version <= 0 {
		return Set{}, fmt.Errorf("schema 命名空间 %q 的版本必须大于 0", set.Namespace)
	}

	seen := make(map[string]struct{}, len(set.Models))
	for _, model := range set.Models {
		if model == nil {
			return Set{}, fmt.Errorf("schema 命名空间 %q 包含 nil 模型", set.Namespace)
		}
		statement := &gorm.Statement{DB: db}
		if err := statement.Parse(model); err != nil {
			return Set{}, fmt.Errorf("解析 schema 命名空间 %q 的模型失败: %w", set.Namespace, err)
		}
		table := statement.Schema.Table
		if table == "" {
			return Set{}, fmt.Errorf("schema 命名空间 %q 的模型缺少表名", set.Namespace)
		}
		if table == LedgerTable(set.Namespace) {
			return Set{}, fmt.Errorf("schema 命名空间 %q 的台账由迁移器自动管理", set.Namespace)
		}
		if _, exists := seen[table]; exists {
			return Set{}, fmt.Errorf("schema 命名空间 %q 重复注册表 %q", set.Namespace, table)
		}
		seen[table] = struct{}{}
	}

	set.Models = append([]interface{}(nil), set.Models...)
	return set, nil
}

// LedgerTable 返回命名空间对应的版本台账表名。
func LedgerTable(namespace Namespace) string {
	switch normalizeNamespace(namespace) {
	case Pro:
		return "schema_migrations_pro"
	case Customer:
		return "schema_migrations_customer"
	default:
		return "schema_migrations"
	}
}

func normalizeNamespace(namespace Namespace) Namespace {
	normalized := strings.ToLower(strings.TrimSpace(string(namespace)))
	if normalized == "" {
		return Core
	}
	return Namespace(normalized)
}

func ledgerModel(namespace Namespace) interface{} {
	switch normalizeNamespace(namespace) {
	case Pro:
		return &ProMigration{}
	case Customer:
		return &CustomerMigration{}
	default:
		return &Migration{}
	}
}
